package repository

import (
	"gorm.io/gorm"

	"wordflow/internal/model"
)

type DocumentRepository struct {
	db *gorm.DB
}

func NewDocumentRepository(db *gorm.DB) *DocumentRepository {
	return &DocumentRepository{db: db}
}

// WithTx 返回绑定到事务的副本，供 Service 在事务中使用。
func (r *DocumentRepository) WithTx(tx *gorm.DB) *DocumentRepository {
	return &DocumentRepository{db: tx}
}

// CreateWithTask 创建文档记录，并同时创建一条待处理任务。
func (r *DocumentRepository) CreateWithTask(doc *model.Document) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(doc).Error; err != nil {
			return err
		}
		return tx.Create(&model.DocumentTask{DocumentID: doc.ID, Status: model.StatusPending}).Error
	})
}

// FindByID 按主键查询未删除的文档，不校验用户，只供后台 Worker 使用。
func (r *DocumentRepository) FindByID(id uint) (*model.Document, error) {
	var doc model.Document
	if err := r.db.First(&doc, id).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

// FindForUser 按"文档 ID + 用户 ID"查询，天然阻止越权访问。
func (r *DocumentRepository) FindForUser(id, userID uint) (*model.Document, error) {
	var doc model.Document
	err := r.db.Where("id = ? AND user_id = ?", id, userID).First(&doc).Error
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

// ListForUser 返回用户的全部文档，按上传时间倒序。
func (r *DocumentRepository) ListForUser(userID uint) ([]model.Document, error) {
	var docs []model.Document
	err := r.db.Where("user_id = ?", userID).Order("created_at DESC, id DESC").Find(&docs).Error
	return docs, err
}

// FindByIDs 按主键批量查询未删除的文档。
func (r *DocumentRepository) FindByIDs(ids []uint) ([]model.Document, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var docs []model.Document
	err := r.db.Find(&docs, ids).Error
	return docs, err
}

// FindTaskForUser 查询文档的解析任务，同时校验文档归属。
func (r *DocumentRepository) FindTaskForUser(documentID, userID uint) (*model.DocumentTask, error) {
	var task model.DocumentTask
	err := r.db.
		Model(&model.DocumentTask{}).
		Joins("JOIN documents ON documents.id = document_tasks.document_id AND documents.user_id = ? AND documents.deleted_at IS NULL", userID).
		Where("document_tasks.document_id = ?", documentID).
		First(&task).Error
	if err != nil {
		return nil, err
	}
	return &task, nil
}

// ResetTask 把任务重新置为待处理，用于用户手动重试。
func (r *DocumentRepository) ResetTask(task *model.DocumentTask) error {
	task.Status = model.StatusPending
	task.ErrorMessage = ""
	return r.db.Model(task).Select("status", "error_message", "updated_at").Updates(task).Error
}

// DeleteForUser 软删除文档，并删除其解析任务，两步在同一事务中完成。
func (r *DocumentRepository) DeleteForUser(id, userID uint) (*model.Document, error) {
	var doc model.Document
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND user_id = ?", id, userID).First(&doc).Error; err != nil {
			return err
		}
		if err := tx.Delete(&doc).Error; err != nil {
			return err
		}
		for _, table := range []any{&model.ReadingAttempt{}, &model.WordOccurrence{}, &model.Sentence{}} {
			if err := tx.Where("document_id = ? AND user_id = ?", doc.ID, userID).Delete(table).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("document_id = ?", doc.ID).Delete(&model.DocumentTask{}).Error; err != nil {
			return err
		}
		if err := tx.Where("document_id = ?", doc.ID).Delete(&model.DocumentChunk{}).Error; err != nil {
			return err
		}
		return tx.Where("document_id = ?", doc.ID).Delete(&model.WordContext{}).Error
	})
	if err != nil {
		return nil, err
	}
	return &doc, nil
}
