package medical

import (
	"time"

	"github.com/google/uuid"
)

const (
	VisitStatusRegistered = "REGISTERED"
	VisitStatusTTVDone    = "TTV_DONE"
	VisitStatusExamined   = "EXAMINED"
	VisitStatusCompleted  = "COMPLETED"
)

// Visit represents an outpatient clinic visit with state-machine lifecycle.
type Visit struct {
	ID           uuid.UUID     `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID     uuid.UUID     `gorm:"type:uuid;not null;uniqueIndex:uq_visits_tenant_patient_clinic_date"`
	PatientID    uuid.UUID     `gorm:"type:uuid;not null;uniqueIndex:uq_visits_tenant_patient_clinic_date"`
	ClinicID     uuid.UUID     `gorm:"type:uuid;not null;uniqueIndex:uq_visits_tenant_patient_clinic_date;index:idx_visits_date_clinic"`
	DoctorID     uuid.UUID     `gorm:"type:uuid;not null"`
	VisitDate    time.Time     `gorm:"type:date;not null;uniqueIndex:uq_visits_tenant_patient_clinic_date;index:idx_visits_date_clinic"`
	Status       string        `gorm:"type:varchar(30);not null;default:'REGISTERED'"`
	Queue        *Queue        `gorm:"foreignKey:VisitID"`
	VitalSign    *VitalSign    `gorm:"foreignKey:VisitID"`
	Diagnosis    *Diagnosis    `gorm:"foreignKey:VisitID"`
	Prescription *Prescription `gorm:"foreignKey:VisitID"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Queue represents a concurrency-safe clinic queue number for a visit.
type Queue struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID    uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_queues_tenant_clinic_date_number"`
	VisitID     uuid.UUID `gorm:"type:uuid;uniqueIndex;not null"`
	ClinicID    uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_queues_tenant_clinic_date_number;index:idx_queues_date_clinic"`
	QueueDate   time.Time `gorm:"type:date;not null;uniqueIndex:uq_queues_tenant_clinic_date_number;index:idx_queues_date_clinic"`
	QueueNumber int       `gorm:"not null;uniqueIndex:uq_queues_tenant_clinic_date_number"`
	QueueCode   string    `gorm:"type:varchar(20);not null"`
	Status      string    `gorm:"type:varchar(20);not null;default:'WAITING'"`
	CreatedAt   time.Time
}

// VitalSign represents initial nursing triage measurements (TTV).
type VitalSign struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	VisitID        uuid.UUID `gorm:"type:uuid;uniqueIndex;not null"`
	ChiefComplaint string    `gorm:"type:text;not null"`
	SystolicBP     int       `gorm:"not null"`
	DiastolicBP    int       `gorm:"not null"`
	TemperatureC   float64   `gorm:"type:numeric(4,1);not null"`
	WeightKg       float64   `gorm:"type:numeric(5,2);not null"`
	HeightCm       float64   `gorm:"type:numeric(5,2);not null"`
	RecordedAt     time.Time `gorm:"not null;default:now()"`
}

// Diagnosis represents a doctor's clinical anamnesis and ICD-10 diagnosis.
type Diagnosis struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	VisitID        uuid.UUID `gorm:"type:uuid;uniqueIndex;not null"`
	DoctorID       uuid.UUID `gorm:"type:uuid;not null"`
	Anamnesis      string    `gorm:"type:text;not null"`
	ICD10Code      string    `gorm:"type:varchar(15);not null"`
	DiagnosisNotes string    `gorm:"type:text;not null"`
	ActionPlan     string    `gorm:"type:text"`
	CreatedAt      time.Time
}

// Prescription represents a medication prescription header for a visit.
type Prescription struct {
	ID        uuid.UUID          `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	VisitID   uuid.UUID          `gorm:"type:uuid;uniqueIndex;not null"`
	DoctorID  uuid.UUID          `gorm:"type:uuid;not null"`
	Status    string             `gorm:"type:varchar(20);not null;default:'ISSUED'"`
	Notes     string             `gorm:"type:text"`
	Items     []PrescriptionItem `gorm:"foreignKey:PrescriptionID"`
	CreatedAt time.Time
}

// PrescriptionItem represents an individual medication line item.
type PrescriptionItem struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	PrescriptionID uuid.UUID `gorm:"type:uuid;not null"`
	MedicineName   string    `gorm:"type:varchar(150);not null"`
	Dosage         string    `gorm:"type:varchar(50);not null"`
	Frequency      string    `gorm:"type:varchar(50);not null"`
	Quantity       int       `gorm:"not null"`
	Instructions   string    `gorm:"type:text"`
}
