// Package worker 实现进程内的后台任务处理：轮询数据库中的待处理任务并有限并发地执行。
package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"wordflow/internal/model"
	"wordflow/internal/repository"
)

// Processor 执行单条任务。DocumentProcessor 是它的实现，测试中可以替换。
type Processor interface {
	Process(ctx context.Context, taskID uint) error
}

type Worker struct {
	tasks        *repository.TaskRepository
	processor    Processor
	notify       <-chan uint
	concurrency  int
	maxAttempts  int
	pollInterval time.Duration
	taskTimeout  time.Duration
	sem          chan struct{}
	wg           sync.WaitGroup
}

func New(tasks *repository.TaskRepository, processor Processor, notify <-chan uint) *Worker {
	const concurrency = 2
	return &Worker{
		tasks:        tasks,
		processor:    processor,
		notify:       notify,
		concurrency:  concurrency,
		maxAttempts:  3,
		pollInterval: 5 * time.Second,
		taskTimeout:  5 * time.Minute,
		sem:          make(chan struct{}, concurrency),
	}
}

// Run 阻塞运行，直到 ctx 被取消。服务重启后会把卡在 processing 的任务重新排队。
func (w *Worker) Run(ctx context.Context) {
	if err := w.tasks.RequeueStuck(); err != nil {
		slog.Error("requeue stuck tasks failed", "err", err)
	}
	slog.Info("document worker started", "concurrency", w.concurrency)

	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			w.wg.Wait()
			return
		case <-w.notify:
		case <-ticker.C:
		}
		w.Poll(ctx)
	}
}

// WaitIdle 阻塞直到当前所有处理协程结束。
func (w *Worker) WaitIdle() { w.wg.Wait() }

// Poll 查找待处理任务并分发给处理协程。
func (w *Worker) Poll(ctx context.Context) {
	pending, err := w.tasks.FindPending(w.concurrency * 2)
	if err != nil {
		slog.Error("find pending tasks failed", "err", err)
		return
	}
	for _, task := range pending {
		claimed, err := w.tasks.Claim(task.ID)
		if err != nil {
			slog.Error("claim task failed", "task_id", task.ID, "err", err)
			continue
		}
		if !claimed {
			continue
		}
		task.Attempts++
		w.dispatch(ctx, task)
	}
}

func (w *Worker) dispatch(ctx context.Context, task model.DocumentTask) {
	w.sem <- struct{}{}
	w.wg.Add(1)
	go func() {
		defer func() { <-w.sem; w.wg.Done() }()
		w.runTask(ctx, task)
	}()
}

func (w *Worker) runTask(ctx context.Context, task model.DocumentTask) {
	runCtx, cancel := context.WithTimeout(ctx, w.taskTimeout)
	defer cancel()

	slog.Info("task started", "task_id", task.ID, "document_id", task.DocumentID, "attempt", task.Attempts)
	err := w.processor.Process(runCtx, task.ID)
	if err == nil {
		slog.Info("task completed", "task_id", task.ID, "document_id", task.DocumentID)
		return
	}

	var permanent *PermanentError
	retry := task.Attempts < w.maxAttempts && !errors.As(err, &permanent)
	if retry {
		slog.Warn("task failed, will retry", "task_id", task.ID, "attempt", task.Attempts, "err", err)
	} else {
		slog.Error("task failed", "task_id", task.ID, "document_id", task.DocumentID, "err", err)
	}
	if failErr := w.tasks.Fail(&task, TruncateMessage(err.Error()), retry); failErr != nil {
		slog.Error("update task failure state failed", "task_id", task.ID, "err", failErr)
	}
}
