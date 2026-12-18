package medical

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository defines tenant-isolated persistence operations for clinical visits and medical records.
type Repository interface {
	RegisterVisitWithQueue(ctx context.Context, v *Visit) (*Queue, error)
	FindVisitByID(ctx context.Context, tenantID, visitID string) (*Visit, error)
	FindVisitDetail(ctx context.Context, tenantID, visitID string) (*Visit, error)
	ListVisitsForReport(ctx context.Context, tenantID string, filter VisitReportFilter) ([]Visit, error)
	RecordVitalSign(ctx context.Context, visit *Visit, vs *VitalSign) error
	CreateDiagnosis(ctx context.Context, visit *Visit, d *Diagnosis) error
	CreatePrescription(ctx context.Context, p *Prescription) error
	DispensePrescription(ctx context.Context, visit *Visit) (*Prescription, error)
}

type gormMedicalRepo struct {
	db *gorm.DB
}

// NewRepository creates a GORM-backed clinical Repository.
func NewRepository(db *gorm.DB) Repository {
	return &gormMedicalRepo{db: db}
}

// RegisterVisitWithQueue atomically creates a Visit and a concurrency-safe Queue number using FOR UPDATE.
func (r *gormMedicalRepo) RegisterVisitWithQueue(ctx context.Context, v *Visit) (*Queue, error) {
	var createdQueue *Queue

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var lastQueue Queue
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND clinic_id = ? AND queue_date = ?", v.TenantID, v.ClinicID, v.VisitDate).
			Order("queue_number DESC").
			Limit(1).
			Find(&lastQueue).Error
		if err != nil {
			return err
		}

		nextNumber := lastQueue.QueueNumber + 1

		if err := tx.Create(v).Error; err != nil {
			if isUniqueViolation(err) {
				return errors.Join(ErrConflict, errors.New("pasien sudah terdaftar di poli ini hari ini"))
			}
			return err
		}

		q := &Queue{
			ID:          uuid.New(),
			TenantID:    v.TenantID,
			VisitID:     v.ID,
			ClinicID:    v.ClinicID,
			QueueDate:   v.VisitDate,
			QueueNumber: nextNumber,
			QueueCode:   fmt.Sprintf("A-%03d", nextNumber),
			Status:      "WAITING",
			CreatedAt:   time.Now(),
		}
		if err := tx.Create(q).Error; err != nil {
			if isUniqueViolation(err) {
				return errors.Join(ErrConflict, errors.New("nomor antrean bentrok, silakan coba lagi"))
			}
			return err
		}

		createdQueue = q
		return nil
	})

	return createdQueue, err
}

func (r *gormMedicalRepo) FindVisitByID(ctx context.Context, tenantID, visitID string) (*Visit, error) {
	var v Visit
	err := r.db.WithContext(ctx).First(&v, "tenant_id = ? AND id = ?", tenantID, visitID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &v, err
}

func (r *gormMedicalRepo) FindVisitDetail(ctx context.Context, tenantID, visitID string) (*Visit, error) {
	var v Visit
	err := r.db.WithContext(ctx).
		Preload("Queue").
		Preload("VitalSign").
		Preload("Diagnosis").
		Preload("Prescription.Items").
		First(&v, "tenant_id = ? AND id = ?", tenantID, visitID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &v, err
}

func (r *gormMedicalRepo) RecordVitalSign(ctx context.Context, visit *Visit, vs *VitalSign) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(vs).Error; err != nil {
			if isUniqueViolation(err) {
				return errors.Join(ErrConflict, errors.New("TTV untuk kunjungan ini sudah dicatat"))
			}
			return err
		}
		return tx.Model(&Visit{}).
			Where("tenant_id = ? AND id = ?", visit.TenantID, visit.ID).
			Updates(map[string]interface{}{
				"status":     VisitStatusTTVDone,
				"updated_at": time.Now(),
			}).Error
	})
}

func (r *gormMedicalRepo) CreateDiagnosis(ctx context.Context, visit *Visit, d *Diagnosis) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(d).Error; err != nil {
			if isUniqueViolation(err) {
				return errors.Join(ErrConflict, errors.New("diagnosis untuk kunjungan ini sudah dicatat"))
			}
			return err
		}
		return tx.Model(&Visit{}).
			Where("tenant_id = ? AND id = ?", visit.TenantID, visit.ID).
			Updates(map[string]interface{}{
				"status":     VisitStatusExamined,
				"updated_at": time.Now(),
			}).Error
	})
}

func (r *gormMedicalRepo) CreatePrescription(ctx context.Context, p *Prescription) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(p).Error; err != nil {
			if isUniqueViolation(err) {
				return errors.Join(ErrConflict, errors.New("resep untuk kunjungan ini sudah dibuat"))
			}
			return err
		}
		return nil
	})
}

func (r *gormMedicalRepo) DispensePrescription(ctx context.Context, visit *Visit) (*Prescription, error) {
	var presc Prescription
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Preload("Items").First(&presc, "visit_id = ?", visit.ID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.Join(ErrNotFound, errors.New("resep untuk kunjungan ini tidak ditemukan"))
			}
			return err
		}
		if presc.Status == "DISPENSED" {
			return errors.Join(ErrConflict, errors.New("resep sudah diserahkan ke pasien"))
		}
		if err := tx.Model(&Prescription{}).Where("id = ?", presc.ID).Update("status", "DISPENSED").Error; err != nil {
			return err
		}
		presc.Status = "DISPENSED"
		return tx.Model(&Visit{}).
			Where("tenant_id = ? AND id = ?", visit.TenantID, visit.ID).
			Updates(map[string]interface{}{
				"status":     VisitStatusCompleted,
				"updated_at": time.Now(),
			}).Error
	})
	if err != nil {
		return nil, err
	}
	return &presc, nil
}

func (r *gormMedicalRepo) ListVisitsForReport(ctx context.Context, tenantID string, filter VisitReportFilter) ([]Visit, error) {
	q := r.db.WithContext(ctx).
		Preload("Queue").
		Preload("Diagnosis").
		Where("tenant_id = ?", tenantID)

	if filter.DateFrom != "" {
		q = q.Where("visit_date >= ?", filter.DateFrom)
	}
	if filter.DateTo != "" {
		q = q.Where("visit_date <= ?", filter.DateTo)
	}
	if filter.ClinicID != "" {
		q = q.Where("clinic_id = ?", filter.ClinicID)
	}
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}

	var visits []Visit
	if err := q.Order("visit_date DESC, created_at DESC").Limit(1000).Find(&visits).Error; err != nil {
		return nil, err
	}
	return visits, nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "23505") || strings.Contains(msg, "duplicate key")
}
