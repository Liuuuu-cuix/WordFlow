package repository

import (
	"time"

	"gorm.io/gorm"

	"wordflow/internal/model"
)

type TaskRepository struct {
	db *gorm.DB
}

func NewTaskRepository(db *gorm.DB) *TaskRepository {
	return &TaskRepository{db: db}
}

func (r *TaskRepository) ByID(id uint, task *model.DocumentTask) error {
	return r.db.First(task, id).Error
}

// RequeueStuck 把上次服务退出时卡在 processing 的任务重新置为 pending，在 Worker 启动时调用一次。
func (r *TaskRepository) RequeueStuck() error {
	return r.db.Model(&model.DocumentTask{}).
		Where("status = ?", model.StatusProcessing).
		Updates(map[string]any{"status": model.StatusPending, "updated_at": time.Now()}).Error
}

// FindPending 返回待处理任务，已删除文档的任务不参与。
func (r *TaskRepository) FindPending(limit int) ([]model.DocumentTask, error) {
	var tasks []model.DocumentTask
	err := r.db.
		Joins("JOIN documents ON documents.id = document_tasks.document_id AND documents.deleted_at IS NULL").
		Where("document_tasks.status = ?", model.StatusPending).
		Order("document_tasks.id").
		Limit(limit).
		Find(&tasks).Error
	return tasks, err
}

// Claim 用"状态仍为 pending 才更新"的方式抢占任务，成功时返回 true，保证同一任务不会被两个 goroutine 同时处理。
func (r *TaskRepository) Claim(taskID uint) (bool, error) {
	result := r.db.Model(&model.DocumentTask{}).
		Where("id = ? AND status = ?", taskID, model.StatusPending).
		Updates(map[string]any{
			"status":     model.StatusProcessing,
			"attempts":   gorm.Expr("attempts + 1"),
			"updated_at": time.Now(),
		})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected != 1 {
		return false, nil
	}
	return true, r.setDocumentStatus(taskID, model.StatusProcessing)
}

// Complete 把任务和文档都标记为完成。
func (r *TaskRepository) Complete(task *model.DocumentTask) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(task).Updates(map[string]any{"status": model.StatusCompleted, "error_message": "", "updated_at": time.Now()}).Error; err != nil {
			return err
		}
		return tx.Model(&model.Document{}).Where("id = ?", task.DocumentID).
			Updates(map[string]any{"status": model.StatusCompleted, "error_message": "", "updated_at": time.Now()}).Error
	})
}

// Fail 记录失败原因。retry 为 true 时任务回到 pending 等待下一次处理，否则任务和文档都标记为 failed。
func (r *TaskRepository) Fail(task *model.DocumentTask, message string, retry bool) error {
	status := model.StatusFailed
	if retry {
		status = model.StatusPending
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(task).Updates(map[string]any{"status": status, "error_message": message, "updated_at": time.Now()}).Error; err != nil {
			return err
		}
		if retry {
			return nil
		}
		return tx.Model(&model.Document{}).Where("id = ?", task.DocumentID).
			Updates(map[string]any{"status": model.StatusFailed, "error_message": message, "updated_at": time.Now()}).Error
	})
}

func (r *TaskRepository) setDocumentStatus(taskID uint, status string) error {
	return r.db.Model(&model.Document{}).
		Where("id = (SELECT document_id FROM document_tasks WHERE id = ?)", taskID).
		Updates(map[string]any{"status": status, "updated_at": time.Now()}).Error
}
