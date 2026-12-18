package medical

import "time"

// CreateVisitRequest restricts client-supplied fields when registering an outpatient visit (OWASP API3:2023 BOPLA).
type CreateVisitRequest struct {
	PatientID string `json:"patient_id" binding:"required,uuid"`
	ClinicID  string `json:"clinic_id" binding:"required,uuid"`
	DoctorID  string `json:"doctor_id" binding:"required,uuid"`
	VisitDate string `json:"visit_date" binding:"required"`
}

// RecordVitalSignRequest restricts TTV input fields from nurses.
type RecordVitalSignRequest struct {
	ChiefComplaint string  `json:"chief_complaint" binding:"required,min=3,max=500"`
	SystolicBP     int     `json:"systolic_bp" binding:"required"`
	DiastolicBP    int     `json:"diastolic_bp" binding:"required"`
	TemperatureC   float64 `json:"temperature_c" binding:"required"`
	WeightKg       float64 `json:"weight_kg" binding:"required"`
	HeightCm       float64 `json:"height_cm" binding:"required"`
}

// CreateDiagnosisRequest restricts doctor diagnosis input fields.
type CreateDiagnosisRequest struct {
	DoctorID       string `json:"doctor_id" binding:"required,uuid"`
	Anamnesis      string `json:"anamnesis" binding:"required,min=3,max=2000"`
	ICD10Code      string `json:"icd10_code" binding:"required,min=2,max=15"`
	DiagnosisNotes string `json:"diagnosis_notes" binding:"required,min=3,max=2000"`
	ActionPlan     string `json:"action_plan" binding:"omitempty,max=1000"`
}

// PrescriptionItemRequest represents a single medication item in a prescription.
type PrescriptionItemRequest struct {
	MedicineName string `json:"medicine_name" binding:"required,min=2,max=150"`
	Dosage       string `json:"dosage" binding:"required,min=1,max=50"`
	Frequency    string `json:"frequency" binding:"required,min=1,max=50"`
	Quantity     int    `json:"quantity" binding:"required"`
	Instructions string `json:"instructions" binding:"omitempty,max=300"`
}

// CreatePrescriptionRequest restricts doctor prescription input fields.
type CreatePrescriptionRequest struct {
	DoctorID string                    `json:"doctor_id" binding:"required,uuid"`
	Notes    string                    `json:"notes" binding:"omitempty,max=500"`
	Items    []PrescriptionItemRequest `json:"items" binding:"required,min=1,dive"`
}

// QueueResponse is the output DTO for visit queue information.
type QueueResponse struct {
	ID          string `json:"id"`
	QueueNumber int    `json:"queue_number"`
	QueueCode   string `json:"queue_code"`
	Status      string `json:"status"`
}

// VitalSignResponse is the output DTO for TTV records.
type VitalSignResponse struct {
	ID             string    `json:"id"`
	ChiefComplaint string    `json:"chief_complaint"`
	SystolicBP     int       `json:"systolic_bp"`
	DiastolicBP    int       `json:"diastolic_bp"`
	TemperatureC   float64   `json:"temperature_c"`
	WeightKg       float64   `json:"weight_kg"`
	HeightCm       float64   `json:"height_cm"`
	RecordedAt     time.Time `json:"recorded_at"`
}

// DiagnosisResponse is the output DTO for diagnosis records.
type DiagnosisResponse struct {
	ID             string    `json:"id"`
	DoctorID       string    `json:"doctor_id"`
	Anamnesis      string    `json:"anamnesis"`
	ICD10Code      string    `json:"icd10_code"`
	DiagnosisNotes string    `json:"diagnosis_notes"`
	ActionPlan     string    `json:"action_plan,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// PrescriptionItemResponse is the output DTO for a prescription line item.
type PrescriptionItemResponse struct {
	ID           string `json:"id"`
	MedicineName string `json:"medicine_name"`
	Dosage       string `json:"dosage"`
	Frequency    string `json:"frequency"`
	Quantity     int    `json:"quantity"`
	Instructions string `json:"instructions,omitempty"`
}

// PrescriptionResponse is the output DTO for a prescription.
type PrescriptionResponse struct {
	ID        string                     `json:"id"`
	DoctorID  string                     `json:"doctor_id"`
	Status    string                     `json:"status"`
	Notes     string                     `json:"notes,omitempty"`
	Items     []PrescriptionItemResponse `json:"items"`
	CreatedAt time.Time                  `json:"created_at"`
}

// VisitDetailResponse aggregates the full visit clinical workflow.
type VisitDetailResponse struct {
	ID           string                `json:"id"`
	TenantID     string                `json:"tenant_id"`
	PatientID    string                `json:"patient_id"`
	ClinicID     string                `json:"clinic_id"`
	DoctorID     string                `json:"doctor_id"`
	VisitDate    string                `json:"visit_date"`
	Status       string                `json:"status"`
	Queue        *QueueResponse        `json:"queue,omitempty"`
	VitalSign    *VitalSignResponse    `json:"vital_sign,omitempty"`
	Diagnosis    *DiagnosisResponse    `json:"diagnosis,omitempty"`
	Prescription *PrescriptionResponse `json:"prescription,omitempty"`
	CreatedAt    time.Time             `json:"created_at"`
}

// ToVisitDetailResponse maps a Visit GORM entity to VisitDetailResponse.
func ToVisitDetailResponse(v *Visit) VisitDetailResponse {
	res := VisitDetailResponse{
		ID:        v.ID.String(),
		TenantID:  v.TenantID.String(),
		PatientID: v.PatientID.String(),
		ClinicID:  v.ClinicID.String(),
		DoctorID:  v.DoctorID.String(),
		VisitDate: v.VisitDate.Format("2006-01-02"),
		Status:    v.Status,
		CreatedAt: v.CreatedAt,
	}
	if v.Queue != nil {
		res.Queue = &QueueResponse{
			ID:          v.Queue.ID.String(),
			QueueNumber: v.Queue.QueueNumber,
			QueueCode:   v.Queue.QueueCode,
			Status:      v.Queue.Status,
		}
	}
	if v.VitalSign != nil {
		res.VitalSign = &VitalSignResponse{
			ID:             v.VitalSign.ID.String(),
			ChiefComplaint: v.VitalSign.ChiefComplaint,
			SystolicBP:     v.VitalSign.SystolicBP,
			DiastolicBP:    v.VitalSign.DiastolicBP,
			TemperatureC:   v.VitalSign.TemperatureC,
			WeightKg:       v.VitalSign.WeightKg,
			HeightCm:       v.VitalSign.HeightCm,
			RecordedAt:     v.VitalSign.RecordedAt,
		}
	}
	if v.Diagnosis != nil {
		res.Diagnosis = &DiagnosisResponse{
			ID:             v.Diagnosis.ID.String(),
			DoctorID:       v.Diagnosis.DoctorID.String(),
			Anamnesis:      v.Diagnosis.Anamnesis,
			ICD10Code:      v.Diagnosis.ICD10Code,
			DiagnosisNotes: v.Diagnosis.DiagnosisNotes,
			ActionPlan:     v.Diagnosis.ActionPlan,
			CreatedAt:      v.Diagnosis.CreatedAt,
		}
	}
	if v.Prescription != nil {
		items := make([]PrescriptionItemResponse, 0, len(v.Prescription.Items))
		for _, it := range v.Prescription.Items {
			items = append(items, PrescriptionItemResponse{
				ID:           it.ID.String(),
				MedicineName: it.MedicineName,
				Dosage:       it.Dosage,
				Frequency:    it.Frequency,
				Quantity:     it.Quantity,
				Instructions: it.Instructions,
			})
		}
		res.Prescription = &PrescriptionResponse{
			ID:        v.Prescription.ID.String(),
			DoctorID:  v.Prescription.DoctorID.String(),
			Status:    v.Prescription.Status,
			Notes:     v.Prescription.Notes,
			Items:     items,
			CreatedAt: v.Prescription.CreatedAt,
		}
	}
	return res
}
