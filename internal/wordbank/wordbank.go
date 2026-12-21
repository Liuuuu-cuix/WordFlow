// Package wordbank 负责从 ECDICT 词典数据中筛选四六级词汇，以及把筛选结果导入数据库。
package wordbank

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"

	"wordflow/internal/model"
)

// Entry 是 data/words.csv 中的一行。
type Entry struct {
	Word    string
	Meaning string
	Level   string
}

var csvHeader = []string{"word", "meaning", "level"}

// ECDICT 的列顺序：word, phonetic, definition, translation, pos, collins, oxford, tag, bnc, frq, exchange, detail, audio
const (
	ecdWord = iota
	ecdPhonetic
	ecdDefinition
	ecdTranslation
	ecdPOS
	ecdCollins
	ecdOxford
	ecdTag
	ecdBnc
	ecdFrq
	ecdExchange
)

var (
	plainWord    = regexp.MustCompile(`^[A-Za-z]+$`)
	tagSeparator = regexp.MustCompile(`[ ,]+`)
)

// Build 读取 ECDICT 的 ecdict.csv，筛选出四六级词汇并写入 out（CSV），返回词条数量。
// 同时出现在四级和六级标签中的词按六级记录。
func Build(src io.Reader, out io.Writer) (int, error) {
	reader := csv.NewReader(src)
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	writer := csv.NewWriter(out)
	if err := writer.Write(csvHeader); err != nil {
		return 0, err
	}

	count := 0
	for line := 0; ; line++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, fmt.Errorf("读取第 %d 行失败: %w", line+1, err)
		}
		if len(record) <= ecdTranslation {
			continue
		}

		word := strings.ToLower(strings.TrimSpace(record[ecdWord]))
		if !plainWord.MatchString(word) {
			continue
		}
		level, ok := cetLevel(record[ecdTag])
		if !ok {
			continue
		}

		if err := writer.Write([]string{word, meaning(record[ecdTranslation]), level}); err != nil {
			return 0, err
		}
		count++
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return 0, err
	}
	return count, nil
}

// cetLevel 根据 tag 列（如 "zk gk cet4 cet6"）判断词汇等级。
// 同时带有四级和六级标签的词按六级记录。
func cetLevel(tags string) (string, bool) {
	level := ""
	for _, tag := range tagSeparator.Split(tags, -1) {
		switch tag {
		case "cet6":
			return model.LevelCET6, true
		case "cet4":
			level = model.LevelCET4
		}
	}
	return level, level != ""
}

// meaning 把多行释义合并成一行。
func meaning(translation string) string {
	lines := strings.Split(strings.ReplaceAll(translation, "\r", ""), "\n")
	var kept []string
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "；")
}

// ReadCSV 读取 Build 生成的 words.csv。
func ReadCSV(r io.Reader) ([]Entry, error) {
	reader := csv.NewReader(r)
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		return nil, err
	}
	if strings.Join(header, ",") != strings.Join(csvHeader, ",") {
		return nil, fmt.Errorf("文件头应为 %s，实际 %s", strings.Join(csvHeader, ","), strings.Join(header, ","))
	}

	var entries []Entry
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(record) != len(csvHeader) {
			return nil, fmt.Errorf("列数不符: %v", record)
		}
		entries = append(entries, Entry{
			Word: record[0], Meaning: record[1], Level: record[2],
		})
	}
	return entries, nil
}

// Import 把词条批量写入 words 表；已存在的单词按新数据更新。整个导入在一个事务中完成。
func Import(ctx context.Context, db *gorm.DB, entries []Entry) error {
	const batchSize = 500
	now := time.Now()
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for start := 0; start < len(entries); start += batchSize {
			end := min(start+batchSize, len(entries))
			batch := entries[start:end]

			var values strings.Builder
			var args []any
			values.WriteString("INSERT INTO words (word, meaning, level, created_at, updated_at) VALUES ")
			for i, e := range batch {
				if i > 0 {
					values.WriteString(",")
				}
				values.WriteString("(?, ?, ?, ?, ?)")
				args = append(args, e.Word, e.Meaning, e.Level, now, now)
			}
			values.WriteString(" ON DUPLICATE KEY UPDATE " +
				"meaning = VALUES(meaning), level = VALUES(level), updated_at = VALUES(updated_at)")
			if err := tx.Exec(values.String(), args...).Error; err != nil {
				return fmt.Errorf("导入第 %d-%d 条失败: %w", start+1, end, err)
			}
		}
		return nil
	})
}
