// Command studyeval exercises the real learning service with an isolated MySQL fixture.
// It never submits model requests without -live and never writes to the application database.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"wordflow/config"
	"wordflow/internal/ai"
	"wordflow/internal/repository"
	"wordflow/internal/service"
)

type report struct {
	Model      string    `json:"model"`
	Split      string    `json:"split"`
	DataHash   string    `json:"tasks_sha256"`
	SourceHash string    `json:"planner_source_sha256"`
	Start      time.Time `json:"started"`
	Finish     time.Time `json:"finished"`
	Workers    int       `json:"workers"`
	Clock      time.Time `json:"fixture_now"`
	Passed     int       `json:"passed"`
	Total      int       `json:"total"`
	Records    []record  `json:"records"`
}

func hash(s string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ReplaceAll(s, "\r\n", "\n"))))
}

// When Go overlays the archived baseline, -ldflags records the matching source path.
var plannerPath = "internal/ai/study.go"

func run() error {
	live := flag.Bool("live", false, "使用项目配置的真实模型，可能消耗额度")
	check := flag.Bool("check", false, "只核对题集与 SQL 数据，不访问模型，不生成评测成绩")
	split := flag.String("split", "dev", "dev 或 test")
	output := flag.String("out", "", "新建 JSON 文件，禁止覆盖历史记录")
	workers := flag.Int("workers", 2, "同时执行的任务数，1 到 3")
	flag.Parse()
	if *live == *check || (*split != "dev" && *split != "test") || *workers < 1 || *workers > 3 || (*live && *output == "") || (*check && *output != "") {
		return errors.New("请指定 -check 或 -live -out <新文件>，以及 -split dev|test 和 -workers 1|2|3")
	}
	tasks, err := readTasks(*split)
	if err != nil {
		return err
	}
	source, err := os.ReadFile(plannerPath)
	if err != nil {
		return errors.New("请在 WordFlow 根目录运行")
	}
	rep := report{Split: *split, DataHash: hash(dataset), SourceHash: hash(string(source)), Clock: now, Workers: *workers, Total: len(tasks), Records: make([]record, len(tasks))}
	db, err := openEvalDB()
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return errors.New("评测库不可用")
	}
	defer sqlDB.Close()
	tx := db.Begin()
	if tx.Error != nil {
		return errors.New("测试事务开启失败")
	}
	defer tx.Rollback()
	f, err := seed(tx)
	if err != nil {
		return errors.New("写入合成数据失败")
	}
	repo := &serialReader{repo: repository.NewStudyRepository(tx)}
	var client *ai.Client
	var file *os.File
	if *live {
		cfg, err := config.Load()
		if err != nil {
			return errors.New("请检查项目 .env 配置")
		}
		file, err = os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return errors.New("无法新建结果文件，请检查目录和文件名")
		}
		defer file.Close()
		rep.Model = cfg.AI.Model
		client = ai.NewClient(cfg.AI.BaseURL, cfg.AI.APIKey, rep.Model, cfg.Embedding.Model, cfg.AI.Timeout)
		fmt.Printf("LIVE model=%s split=%s tasks=%d workers=%d\n", rep.Model, rep.Split, rep.Total, rep.Workers)
	} else {
		fmt.Println("CHECK ONLY — no live model or benchmark result")
	}
	rep.Start = time.Now()
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range *workers {
		wg.Go(func() {
			for i := range jobs {
				t := tasks[i]
				r := &rep.Records[i]
				r.Task = t
				var p planner
				if *live {
					p = client
				} else {
					p = reference{t}
				}
				agent := service.NewStudyAgent(repo, trace{p, r})
				start := time.Now()
				res, err := agent.Run(context.Background(), f.users[t.Account], service.StudyRequest{Goal: t.Goal, Timezone: "Asia/Shanghai"}, now)
				r.Result = res
				r.finish(start, f, err)
				if *live || !r.Passed {
					fmt.Printf("%s ok=%t %dms decisions=%d %s\n", t.ID, r.Passed, r.Milliseconds, len(r.Decisions), r.Reason)
				}
			}
		})
	}
	for i := range tasks {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	rep.Finish = time.Now()
	for _, r := range rep.Records {
		if r.Passed {
			rep.Passed++
		}
	}
	if *check {
		if rep.Total != rep.Passed {
			return errors.New("标注与实际工具执行结果不一致")
		}
		fmt.Printf("fixture verified: %d tasks (%s)\n", rep.Total, rep.Split)
		return nil
	}
	enc := json.NewEncoder(file)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		return err
	}
	fmt.Printf("LIVE passed=%d/%d (%.1f%%)\n", rep.Passed, rep.Total, 100*float64(rep.Passed)/float64(rep.Total))
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
