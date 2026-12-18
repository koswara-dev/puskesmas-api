package master

import (
	"time"

	"master-srv/pkg/validator"
)

// CreatePatientRequest restricts client-supplied fields during patient registration (OWASP API3:2023 BOPLA).
type CreatePatientRequest struct {
	NIK       string `json:"nik" binding:"required"`
	FullName  string `json:"full_name" binding:"required,min=3,max=150"`
	BirthDate string `json:"birth_date" binding:"required"`
	Gender    string `json:"gender" binding:"required,oneof=L P"`
	Phone     string `json:"phone" binding:"omitempty,max=20"`
	Address   string `json:"address" binding:"omitempty,max=500"`
}

// UpdatePatientRequest restricts client-supplied fields when updating a patient.
type UpdatePatientRequest struct {
	NIK       string `json:"nik" binding:"omitempty"`
	FullName  string `json:"full_name" binding:"required,min=3,max=150"`
	BirthDate string `json:"birth_date" binding:"required"`
	Gender    string `json:"gender" binding:"required,oneof=L P"`
	Phone     string `json:"phone" binding:"omitempty,max=20"`
	Address   string `json:"address" binding:"omitempty,max=500"`
}

// SearchPatientByNIKRequest carries NIK in the JSON body (No Sensitive Data in URL).
type SearchPatientByNIKRequest struct {
	NIK string `json:"nik" binding:"required"`
}

// ValidateBPJSRequest carries NIK, BPJS number, and gender for validation.
type ValidateBPJSRequest struct {
	NIK    string `json:"nik" binding:"required"`
	NoBPJS string `json:"no_bpjs" binding:"required"`
	Gender string `json:"gender" binding:"required"`
}

// ValidateBPJSResponse returns the masked BPJS number after validation.
type ValidateBPJSResponse struct {
	Valid        bool   `json:"valid"`
	NoBPJSMasked string `json:"no_bpjs_masked"`
	Gender       string `json:"gender"`
}

// PatientResponse exposes only safe patient fields with masked NIK.
type PatientResponse struct {
	ID        string    `json:"id"`
	NIKMasked string    `json:"nik_masked"`
	FullName  string    `json:"full_name"`
	BirthDate string    `json:"birth_date"`
	Gender    string    `json:"gender"`
	Phone     string    `json:"phone,omitempty"`
	Address   string    `json:"address,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// ToPatientResponse converts a Patient GORM model into a safe PatientResponse DTO.
func ToPatientResponse(p *Patient) PatientResponse {
	return PatientResponse{
		ID:        p.ID.String(),
		NIKMasked: validator.MaskNIK(p.NIK),
		FullName:  p.FullName,
		BirthDate: p.BirthDate.Format("2006-01-02"),
		Gender:    p.Gender,
		Phone:     p.Phone,
		Address:   p.Address,
		CreatedAt: p.CreatedAt,
	}
}

// CreateClinicRequest restricts client-supplied fields when creating a clinic.
type CreateClinicRequest struct {
	Code        string `json:"code" binding:"required,min=2,max=20"`
	Name        string `json:"name" binding:"required,min=3,max=100"`
	Description string `json:"description" binding:"omitempty,max=500"`
}

// ClinicResponse is the output DTO for clinic records.
type ClinicResponse struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	IsActive    bool   `json:"is_active"`
}

// CreateDoctorRequest restricts client-supplied fields when creating a doctor.
type CreateDoctorRequest struct {
	ClinicID       string `json:"clinic_id" binding:"required,uuid"`
	SIPNumber      string `json:"sip_number" binding:"required,min=5,max=50"`
	FullName       string `json:"full_name" binding:"required,min=3,max=150"`
	Specialization string `json:"specialization" binding:"required,min=3,max=100"`
}

// DoctorResponse is the output DTO for doctor records.
type DoctorResponse struct {
	ID             string `json:"id"`
	ClinicID       string `json:"clinic_id"`
	SIPNumber      string `json:"sip_number"`
	FullName       string `json:"full_name"`
	Specialization string `json:"specialization"`
	IsActive       bool   `json:"is_active"`
}

// ValidateVisitRefsRequest is used by medical-svc to verify patient, clinic, and doctor belong to the tenant.
type ValidateVisitRefsRequest struct {
	PatientID string `json:"patient_id" binding:"required,uuid"`
	ClinicID  string `json:"clinic_id" binding:"required,uuid"`
	DoctorID  string `json:"doctor_id" binding:"required,uuid"`
}

// ValidateVisitRefsResponse confirms the validity of visit master references.
type ValidateVisitRefsResponse struct {
	Valid bool `json:"valid"`
}
