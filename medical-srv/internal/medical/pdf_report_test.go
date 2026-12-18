package medical

import (
	"bytes"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBuildVisitPDFReports(t *testing.T) {
	tID := uuid.New()
	vID := uuid.New()
	pID := uuid.New()
	cID := uuid.New()
	dID := uuid.New()

	visit := Visit{
		ID:        vID,
		TenantID:  tID,
		PatientID: pID,
		ClinicID:  cID,
		DoctorID:  dID,
		VisitDate: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC),
		Status:    VisitStatusCompleted,
		CreatedAt: time.Now(),
		Queue: &Queue{
			QueueCode: "A-001",
			Status:    "WAITING",
		},
		VitalSign: &VitalSign{
			ChiefComplaint: "Demam tinggi",
			SystolicBP:     120,
			DiastolicBP:    80,
			TemperatureC:   38.5,
			WeightKg:       65,
			HeightCm:       170,
		},
		Diagnosis: &Diagnosis{
			ICD10Code:      "J06.9",
			Anamnesis:      "Demam 2 hari",
			DiagnosisNotes: "ISPA akut",
			ActionPlan:     "Istirahat",
		},
		Prescription: &Prescription{
			Status: "DISPENSED",
			Notes:  "Sesudah makan",
			Items: []PrescriptionItem{
				{
					MedicineName: "Paracetamol 500mg",
					Dosage:       "500mg",
					Frequency:    "3x1",
					Quantity:     10,
					Instructions: "Bila demam",
				},
			},
		},
	}

	summaryPDF, err := BuildVisitSummaryPDF(tID.String(), VisitReportFilter{DateFrom: "2026-12-01", DateTo: "2026-12-31"}, []Visit{visit})
	if err != nil {
		t.Fatalf("BuildVisitSummaryPDF error: %v", err)
	}
	if !bytes.HasPrefix(summaryPDF, []byte("%PDF-")) {
		t.Fatalf("expected %%PDF- header in summary PDF")
	}

	detailPDF, err := BuildVisitDetailPDF(&visit)
	if err != nil {
		t.Fatalf("BuildVisitDetailPDF error: %v", err)
	}
	if !bytes.HasPrefix(detailPDF, []byte("%PDF-")) {
		t.Fatalf("expected %%PDF- header in detail PDF")
	}
}
