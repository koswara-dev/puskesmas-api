package audit

import (
	"context"

	"gorm.io/gorm"
)

// Repository defines append-only persistence operations for audit logs.
type Repository interface {
	Append(ctx context.Context, entry *AuditLog) error
	List(ctx context.Context, tenantID string, page, limit int) ([]AuditLog, int64, error)
}

type gormAuditRepo struct {
	db *gorm.DB
}

// NewRepository creates a GORM-backed append-only audit Repository.
func NewRepository(db *gorm.DB) Repository {
	return &gormAuditRepo{db: db}
}

func (r *gormAuditRepo) Append(ctx context.Context, entry *AuditLog) error {
	if entry.Metadata == "" {
		entry.Metadata = "{}"
	}
	return r.db.WithContext(ctx).Create(entry).Error
}

func (r *gormAuditRepo) List(ctx context.Context, tenantID string, page, limit int) ([]AuditLog, int64, error) {
	var logs []AuditLog
	var total int64

	q := r.db.WithContext(ctx).Model(&AuditLog{}).Where("tenant_id = ?", tenantID)
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * limit
	if err := q.Order("created_at DESC").Limit(limit).Offset(offset).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}
