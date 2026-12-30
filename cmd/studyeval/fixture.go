package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"wordflow/config"
	"wordflow/internal/model"
	"wordflow/internal/repository"
)

// All workers read one rollback-only transaction. The driver cannot multiplex
// active result sets on that connection. Model requests can still overlap.
type serialReader struct {
	mu   sync.Mutex
	repo *repository.StudyRepository
}

func (s *serialReader) ReviewWords(ctx context.Context, id uint, from, to time.Time, feedback []string, limit int) ([]repository.StudyWord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repo.ReviewWords(ctx, id, from, to, feedback, limit)
}
func (s *serialReader) NotebookWords(ctx context.Context, id uint, due *time.Time, limit int) ([]repository.StudyWord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repo.NotebookWords(ctx, id, due, limit)
}
func (s *serialReader) Sources(ctx context.Context, id uint, ids []uint) ([]repository.StudySource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repo.Sources(ctx, id, ids)
}

// A fixed clock keeps calendar and due-date queries stable across runs.
var now = time.Date(2026, 12, 30, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))

type entry struct {
	word, meaning, form, sentence string
	dueHours                      int
}

var book = []entry{
	{"plant", "种植", "planted", "They planted trees near the school.", -4},
	{"bridge", "桥梁", "", "", 4},
	{"adapt", "适应", "adapting", "The team is adapting to the weather.", -1},
	{"supply", "供应", "supplies", "This well supplies clean water.", -5},
	{"harvest", "收获", "", "", -6},
	{"reduce", "减少", "reduced", "They reduced waste by half.", 2},
	{"value", "重视", "valued", "We valued her advice.", -7}, // mastered
	{"balance", "平衡", "", "", -3},
	{"measure", "测量", "measured", "The class measured the distance.", 1},
	{"improve", "改善", "improve", "Daily walks improve sleep.", 5},
	{"journey", "旅程", "", "", 3},
	{"collect", "收集", "collected", "We collected rainwater in May.", -2},
}

const sourceFile = "reading.txt"

type fixture struct {
	users   map[string]uint
	entries map[string]entry
	docID   uint
}

func openEvalDB() (*gorm.DB, error) {
	port, err := strconv.Atoi(os.Getenv("WF_EVAL_MYSQL_PORT"))
	pw := os.Getenv("WF_EVAL_MYSQL_PASSWORD")
	if err != nil || port < 1 || port > 65535 || pw == "" {
		return nil, errors.New("请配置测试实例的 WF_EVAL_MYSQL_PORT 和 WF_EVAL_MYSQL_PASSWORD")
	}
	user := os.Getenv("WF_EVAL_MYSQL_USER")
	if user == "" {
		user = "root"
	}
	// Never use WordFlow's application DSN. Only the dedicated, local, empty schema is allowed.
	d := config.Database{Host: "127.0.0.1", Port: strconv.Itoa(port), User: user, Password: pw, Name: "wordflow_eval"}
	db, err := gorm.Open(mysql.Open(d.DSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, errors.New("无法连接本机 wordflow_eval 专用评测库")
	}
	var name string
	if db.Raw("SELECT DATABASE()").Scan(&name).Error != nil || name != "wordflow_eval" {
		return nil, errors.New("评测库名称错误")
	}
	for _, table := range model.All() {
		if db.Migrator().HasTable(table) {
			var n int64
			if db.Model(table).Unscoped().Count(&n).Error != nil || n != 0 {
				return nil, errors.New("评测库必须为空，已停止，未清表")
			}
		}
	}
	if db.AutoMigrate(model.All()...) != nil {
		return nil, errors.New("评测库建表失败")
	}
	return db, nil
}

func seed(db *gorm.DB) (*fixture, error) {
	f := &fixture{users: make(map[string]uint), entries: make(map[string]entry)}
	for _, name := range []string{"main", "blank", "other"} {
		u := model.User{Username: "eval_" + name, PasswordHash: "disabled"}
		if err := db.Create(&u).Error; err != nil {
			return nil, err
		}
		f.users[name] = u.ID
	}
	uid := f.users["main"]
	doc := model.Document{UserID: uid, Filename: sourceFile, FileType: "txt", Status: model.StatusCompleted}
	if err := db.Create(&doc).Error; err != nil {
		return nil, err
	}
	f.docID = doc.ID
	var records []model.UserWord
	for i, e := range book {
		f.entries[e.word] = e
		w := model.Word{Word: e.word, Meaning: e.meaning, Level: model.LevelCET4}
		if err := db.Create(&w).Error; err != nil {
			return nil, err
		}
		item := model.UserWord{UserID: uid, WordID: w.ID, Status: model.UserWordReviewing,
			CreatedAt: now.AddDate(0, 0, -40).Add(-time.Duration(i) * time.Hour), NextReviewAt: now.Add(time.Duration(e.dueHours) * time.Hour)}
		if e.word == "value" {
			item.Status = model.UserWordMastered
		}
		if err := db.Create(&item).Error; err != nil {
			return nil, err
		}
		records = append(records, item)
		if e.form != "" {
			row := model.WordContext{UserID: uid, WordID: w.ID, DocumentID: doc.ID, Sentence: e.sentence, Form: e.form}
			if err := db.Create(&row).Error; err != nil {
				return nil, err
			}
		}
	}
	// Neither other users' sentences nor unfinished documents qualify as sources.
	for _, bad := range []model.Document{
		{UserID: f.users["other"], Status: model.StatusCompleted, Filename: "other.txt"},
		{UserID: uid, Status: model.StatusProcessing, Filename: "pending.txt"},
	} {
		if err := db.Create(&bad).Error; err != nil {
			return nil, err
		}
		for _, i := range []int{0, 4} {
			row := model.WordContext{UserID: bad.UserID, WordID: records[i].WordID, DocumentID: bad.ID, Form: book[i].word, Sentence: "Out of scope " + book[i].word + "."}
			if err := db.Create(&row).Error; err != nil {
				return nil, err
			}
		}
	}
	const F, V, R = model.FeedbackForgot, model.FeedbackVague, model.FeedbackRemembered
	reviews := []struct {
		idx, days int
		feedback  string
	}{
		{0, 0, F}, {1, 0, V}, {2, 0, F}, {3, 0, V}, {0, 0, F}, {4, 0, R},
		{4, 1, F}, {5, 1, V}, {6, 1, F}, {7, 1, V}, {8, 6, F}, {9, 6, V},
		{10, 7, F}, {11, 29, V}, {1, 30, F},
	}
	for i, r := range reviews {
		at := now.AddDate(0, 0, -r.days).Add(-time.Duration(i+1) * time.Minute)
		row := model.ReviewRecord{UserID: uid, UserWordID: records[r.idx].ID, Feedback: r.feedback,
			ReviewedAt: at, NextReviewAt: at.AddDate(0, 0, 1), RequestID: fmt.Sprintf("fixture-%d", i)}
		if err := db.Create(&row).Error; err != nil {
			return nil, err
		}
	}
	return f, nil
}
