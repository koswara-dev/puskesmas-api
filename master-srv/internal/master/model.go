package master

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Tenant represents a Puskesmas facility in the multi-tenant architecture.
type Tenant struct {
	ID        uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	Code      string    `gorm:"type:varchar(30);uniqueIndex;not null"`
	Name      string    `gorm:"type:varchar(150);not null"`
	Address   string    `gorm:"type:text"`
	IsActive  bool      `gorm:"not null;default:true"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// User represents a Puskesmas staff account scoped to a tenant.
type User struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID     uuid.UUID `gorm:"type:uuid;index;not null"`
	Username     string    `gorm:"type:varchar(50);uniqueIndex;not null"`
	Email        string    `gorm:"type:varchar(120);uniqueIndex;not null"`
	PasswordHash string    `gorm:"type:text;not null"`
	Role         string    `gorm:"type:varchar(30);not null"`
	IsActive     bool      `gorm:"not null;default:true"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Clinic represents a polyclinic unit (Poli) scoped to a tenant.
type Clinic struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID    uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_clinics_tenant_code"`
	Code        string    `gorm:"type:varchar(20);not null;uniqueIndex:uq_clinics_tenant_code"`
	Name        string    `gorm:"type:varchar(100);not null"`
	Description string    `gorm:"type:text"`
	IsActive    bool      `gorm:"not null;default:true"`
	Doctors     []Doctor  `gorm:"foreignKey:ClinicID"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Doctor represents a practicing doctor linked to a clinic within a tenant.
type Doctor struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID       uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_doctors_tenant_sip"`
	ClinicID       uuid.UUID `gorm:"type:uuid;index;not null"`
	Clinic         *Clinic   `gorm:"foreignKey:ClinicID"`
	SIPNumber      string    `gorm:"type:varchar(50);not null;uniqueIndex:uq_doctors_tenant_sip"`
	FullName       string    `gorm:"type:varchar(150);not null"`
	Specialization string    `gorm:"type:varchar(100);not null"`
	IsActive       bool      `gorm:"not null;default:true"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Patient represents a registered patient scoped to a tenant with soft-delete support.
type Patient struct {
	ID        uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID  uuid.UUID      `gorm:"type:uuid;not null;uniqueIndex:uq_patients_tenant_nik"`
	NIK       string         `gorm:"type:char(16);not null;uniqueIndex:uq_patients_tenant_nik"`
	FullName  string         `gorm:"type:varchar(150);index;not null"`
	BirthDate time.Time      `gorm:"type:date;not null"`
	Gender    string         `gorm:"type:varchar(10);not null"`
	Phone     string         `gorm:"type:varchar(20)"`
	Address   string         `gorm:"type:text"`
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt `gorm:"index"`
}
