package master

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PatientRepository defines tenant-isolated persistence operations for patients.
type PatientRepository interface {
	Create(ctx context.Context, patient *Patient) error
	FindByID(ctx context.Context, tenantID, id string) (*Patient, error)
	FindByNIK(ctx context.Context, tenantID, nik string) (*Patient, error)
	List(ctx context.Context, tenantID string, page, limit int, keyword string) ([]Patient, int64, error)
	Update(ctx context.Context, patient *Patient) error
	UpsertPatientsBatch(ctx context.Context, patients []Patient) (int64, error)
}

// ClinicRepository defines tenant-isolated persistence operations for clinics.
type ClinicRepository interface {
	Create(ctx context.Context, clinic *Clinic) error
	FindByID(ctx context.Context, tenantID, id string) (*Clinic, error)
	FindByCode(ctx context.Context, tenantID, code string) (*Clinic, error)
	List(ctx context.Context, tenantID string, page, limit int) ([]Clinic, int64, error)
}

// DoctorRepository defines tenant-isolated persistence operations for doctors.
type DoctorRepository interface {
	Create(ctx context.Context, doctor *Doctor) error
	FindByID(ctx context.Context, tenantID, id string) (*Doctor, error)
	FindBySIP(ctx context.Context, tenantID, sip string) (*Doctor, error)
	List(ctx context.Context, tenantID string, page, limit int, clinicID string) ([]Doctor, int64, error)
}

type gormPatientRepo struct{ db *gorm.DB }

// NewPatientRepository creates a GORM-backed PatientRepository.
func NewPatientRepository(db *gorm.DB) PatientRepository {
	return &gormPatientRepo{db: db}
}

func (r *gormPatientRepo) Create(ctx context.Context, patient *Patient) error {
	return r.db.WithContext(ctx).Create(patient).Error
}

func (r *gormPatientRepo) FindByID(ctx context.Context, tenantID, id string) (*Patient, error) {
	var p Patient
	err := r.db.WithContext(ctx).First(&p, "tenant_id = ? AND id = ?", tenantID, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &p, err
}

func (r *gormPatientRepo) FindByNIK(ctx context.Context, tenantID, nik string) (*Patient, error) {
	var p Patient
	err := r.db.WithContext(ctx).First(&p, "tenant_id = ? AND nik = ?", tenantID, nik).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &p, err
}

func (r *gormPatientRepo) List(ctx context.Context, tenantID string, page, limit int, keyword string) ([]Patient, int64, error) {
	var patients []Patient
	var total int64

	q := r.db.WithContext(ctx).Model(&Patient{}).Where("tenant_id = ?", tenantID)
	if keyword != "" {
		q = q.Where("full_name ILIKE ?", "%"+keyword+"%")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * limit
	if err := q.Order("created_at DESC").Limit(limit).Offset(offset).Find(&patients).Error; err != nil {
		return nil, 0, err
	}
	return patients, total, nil
}

func (r *gormPatientRepo) Update(ctx context.Context, patient *Patient) error {
	return r.db.WithContext(ctx).Save(patient).Error
}

func (r *gormPatientRepo) UpsertPatientsBatch(ctx context.Context, patients []Patient) (int64, error) {
	if len(patients) == 0 {
		return 0, nil
	}
	res := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "tenant_id"}, {Name: "nik"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"full_name", "birth_date", "gender", "phone", "address", "updated_at",
			}),
		}).
		Create(&patients)
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

type gormClinicRepo struct{ db *gorm.DB }

// NewClinicRepository creates a GORM-backed ClinicRepository.
func NewClinicRepository(db *gorm.DB) ClinicRepository {
	return &gormClinicRepo{db: db}
}

func (r *gormClinicRepo) Create(ctx context.Context, clinic *Clinic) error {
	return r.db.WithContext(ctx).Create(clinic).Error
}

func (r *gormClinicRepo) FindByID(ctx context.Context, tenantID, id string) (*Clinic, error) {
	var c Clinic
	err := r.db.WithContext(ctx).First(&c, "tenant_id = ? AND id = ?", tenantID, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &c, err
}

func (r *gormClinicRepo) FindByCode(ctx context.Context, tenantID, code string) (*Clinic, error) {
	var c Clinic
	err := r.db.WithContext(ctx).First(&c, "tenant_id = ? AND code = ?", tenantID, code).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &c, err
}

func (r *gormClinicRepo) List(ctx context.Context, tenantID string, page, limit int) ([]Clinic, int64, error) {
	var clinics []Clinic
	var total int64

	q := r.db.WithContext(ctx).Model(&Clinic{}).Where("tenant_id = ?", tenantID)
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * limit
	if err := q.Order("name ASC").Limit(limit).Offset(offset).Find(&clinics).Error; err != nil {
		return nil, 0, err
	}
	return clinics, total, nil
}

type gormDoctorRepo struct{ db *gorm.DB }

// NewDoctorRepository creates a GORM-backed DoctorRepository.
func NewDoctorRepository(db *gorm.DB) DoctorRepository {
	return &gormDoctorRepo{db: db}
}

func (r *gormDoctorRepo) Create(ctx context.Context, doctor *Doctor) error {
	return r.db.WithContext(ctx).Create(doctor).Error
}

func (r *gormDoctorRepo) FindByID(ctx context.Context, tenantID, id string) (*Doctor, error) {
	var d Doctor
	err := r.db.WithContext(ctx).First(&d, "tenant_id = ? AND id = ?", tenantID, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &d, err
}

func (r *gormDoctorRepo) FindBySIP(ctx context.Context, tenantID, sip string) (*Doctor, error) {
	var d Doctor
	err := r.db.WithContext(ctx).First(&d, "tenant_id = ? AND sip_number = ?", tenantID, sip).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &d, err
}

func (r *gormDoctorRepo) List(ctx context.Context, tenantID string, page, limit int, clinicID string) ([]Doctor, int64, error) {
	var doctors []Doctor
	var total int64

	q := r.db.WithContext(ctx).Model(&Doctor{}).Where("tenant_id = ?", tenantID)
	if clinicID != "" {
		q = q.Where("clinic_id = ?", clinicID)
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * limit
	if err := q.Order("full_name ASC").Limit(limit).Offset(offset).Find(&doctors).Error; err != nil {
		return nil, 0, err
	}
	return doctors, total, nil
}
