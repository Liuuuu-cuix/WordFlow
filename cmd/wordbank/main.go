// Command wordbank 用于生成和导入四六级词库。
//
// go run ./cmd/wordbank build -src <ecdict.csv> -file data/words.csv
// go run ./cmd/wordbank import -file data/words.csv
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"wordflow/config"
	"wordflow/internal/model"
	"wordflow/internal/repository"
	"wordflow/internal/wordbank"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	sub := os.Args[1]
	fs := flag.NewFlagSet(sub, flag.ExitOnError)
	src := fs.String("src", "", "ECDICT 的 ecdict.csv 路径")
	file := fs.String("file", "data/words.csv", "words.csv 路径")
	_ = fs.Parse(os.Args[2:])

	var err error
	switch sub {
	case "build":
		if *src == "" {
			usage()
			os.Exit(2)
		}
		err = build(*src, *file)
	case "import":
		err = importWords(*file)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "失败:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `用法:
  go run ./cmd/wordbank build -src <ecdict.csv> -file data/words.csv
  go run ./cmd/wordbank import -file data/words.csv`)
}

func build(src, out string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	outFile, err := os.Create(out)
	if err != nil {
		return err
	}
	defer outFile.Close()

	count, err := wordbank.Build(in, outFile)
	if err != nil {
		return err
	}
	fmt.Printf("已生成 %s，共 %d 个四六级词汇\n", out, count)
	return nil
}

func importWords(file string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := repository.Open(cfg.Database, false)
	if err != nil {
		return err
	}
	if err := db.AutoMigrate(&model.Word{}); err != nil {
		return fmt.Errorf("建表失败: %w", err)
	}

	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()

	entries, err := wordbank.ReadCSV(f)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := wordbank.Import(ctx, db, entries); err != nil {
		return err
	}
	fmt.Printf("已导入 %d 个词汇\n", len(entries))
	return nil
}
