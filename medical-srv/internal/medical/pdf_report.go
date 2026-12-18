package medical

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

// VisitReportFilter defines optional query filters for visit summary PDF reports.
type VisitReportFilter struct {
	DateFrom string
	DateTo   string
	ClinicID string
	Status   string
}

// BuildVisitSummaryPDF generates a multi-row Puskesmas visit summary report in PDF format.
func BuildVisitSummaryPDF(tenantID string, filter VisitReportFilter, visits []Visit) ([]byte, error) {
	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(12, 12, 12)
	pdf.AddPage()

	pdf.SetFont("Arial", "B", 15)
	pdf.CellFormat(0, 8, "LAPORAN REKAP KUNJUNGAN PUSKESMAS", "", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(0, 5, fmt.Sprintf("Tenant: %s | Dicetak: %s", tenantID, time.Now().Format("2006-01-02 15:04:05")), "", 1, "C", false, 0, "")

	filterParts := []string{}
	if filter.DateFrom != "" {
		filterParts = append(filterParts, "Dari: "+filter.DateFrom)
	}
	if filter.DateTo != "" {
		filterParts = append(filterParts, "Sampai: "+filter.DateTo)
	}
	if filter.ClinicID != "" {
		filterParts = append(filterParts, "Poli: "+filter.ClinicID)
	}
	if filter.Status != "" {
		filterParts = append(filterParts, "Status: "+filter.Status)
	}
	if len(filterParts) == 0 {
		filterParts = append(filterParts, "Semua Data")
	}
	pdf.CellFormat(0, 5, "Filter: "+strings.Join(filterParts, " | "), "", 1, "C", false, 0, "")
	pdf.Ln(4)

	// Summary counts by status
	counts := map[string]int{}
	for _, v := range visits {
		counts[v.Status]++
	}
	pdf.SetFont("Arial", "B", 9)
	pdf.SetFillColor(240, 244, 248)
	summaryLine := fmt.Sprintf("Total Kunjungan: %d   |   REGISTERED: %d   |   TTV_DONE: %d   |   EXAMINED: %d   |   COMPLETED: %d",
		len(visits), counts[VisitStatusRegistered], counts[VisitStatusTTVDone], counts[VisitStatusExamined], counts[VisitStatusCompleted])
	pdf.CellFormat(0, 7, summaryLine, "1", 1, "L", true, 0, "")
	pdf.Ln(3)

	// Table header
	colWidths := []float64{10, 24, 22, 58, 58, 28, 30, 43}
	headers := []string{"No", "Tanggal", "Antrean", "Visit ID", "Patient ID", "Status", "ICD-10", "Catatan Diagnosis"}

	pdf.SetFont("Arial", "B", 8)
	pdf.SetFillColor(30, 64, 175)
	pdf.SetTextColor(255, 255, 255)
	for i, h := range headers {
		pdf.CellFormat(colWidths[i], 7, h, "1", 0, "C", true, 0, "")
	}
	pdf.Ln(-1)

	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(0, 0, 0)
	for idx, v := range visits {
		queueCode := "-"
		if v.Queue != nil && v.Queue.QueueCode != "" {
			queueCode = v.Queue.QueueCode
		}
		icd := "-"
		diagNote := "-"
		if v.Diagnosis != nil {
			if v.Diagnosis.ICD10Code != "" {
				icd = v.Diagnosis.ICD10Code
			}
			if v.Diagnosis.DiagnosisNotes != "" {
				diagNote = truncateText(v.Diagnosis.DiagnosisNotes, 26)
			}
		}

		row := []string{
			fmt.Sprintf("%d", idx+1),
			v.VisitDate.Format("2006-01-02"),
			queueCode,
			v.ID.String(),
			v.PatientID.String(),
			v.Status,
			icd,
			diagNote,
		}
		for i, val := range row {
			align := "L"
			if i == 0 || i == 1 || i == 2 || i == 5 || i == 6 {
				align = "C"
			}
			pdf.CellFormat(colWidths[i], 6, val, "1", 0, align, false, 0, "")
		}
		pdf.Ln(-1)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// BuildVisitDetailPDF generates a single-visit clinical resume PDF (visit, queue, TTV, diagnosis, prescription).
func BuildVisitDetailPDF(v *Visit) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 14, 15)
	pdf.AddPage()

	pdf.SetFont("Arial", "B", 14)
	pdf.CellFormat(0, 8, "RESUME MEDIS KUNJUNGAN PASIEN", "", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(0, 5, fmt.Sprintf("Dicetak: %s", time.Now().Format("2006-01-02 15:04:05")), "", 1, "C", false, 0, "")
	pdf.Ln(4)

	writeKV := func(label, value string) {
		pdf.SetFont("Arial", "B", 9)
		pdf.CellFormat(45, 6, label, "0", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 9)
		pdf.CellFormat(0, 6, ": "+value, "0", 1, "L", false, 0, "")
	}

	sectionHeader := func(title string) {
		pdf.Ln(2)
		pdf.SetFont("Arial", "B", 10)
		pdf.SetFillColor(232, 238, 245)
		pdf.CellFormat(0, 7, title, "1", 1, "L", true, 0, "")
		pdf.Ln(1)
	}

	sectionHeader("1. Informasi Kunjungan")
	writeKV("Visit ID", v.ID.String())
	writeKV("Tenant ID", v.TenantID.String())
	writeKV("Patient ID", v.PatientID.String())
	writeKV("Clinic ID", v.ClinicID.String())
	writeKV("Doctor ID", v.DoctorID.String())
	writeKV("Tanggal Kunjungan", v.VisitDate.Format("2006-01-02"))
	writeKV("Status Kunjungan", v.Status)
	if v.Queue != nil {
		writeKV("Nomor Antrean", fmt.Sprintf("%s (%s)", v.Queue.QueueCode, v.Queue.Status))
	}

	if v.VitalSign != nil {
		sectionHeader("2. Pemeriksaan Awal (Tanda-Tanda Vital)")
		writeKV("Keluhan Utama", v.VitalSign.ChiefComplaint)
		writeKV("Tekanan Darah", fmt.Sprintf("%d / %d mmHg", v.VitalSign.SystolicBP, v.VitalSign.DiastolicBP))
		writeKV("Suhu Tubuh", fmt.Sprintf("%.1f C", v.VitalSign.TemperatureC))
		writeKV("Berat / Tinggi", fmt.Sprintf("%.1f kg / %.1f cm", v.VitalSign.WeightKg, v.VitalSign.HeightCm))
	}

	if v.Diagnosis != nil {
		sectionHeader("3. Diagnosis Dokter")
		writeKV("Kode ICD-10", v.Diagnosis.ICD10Code)
		writeKV("Anamnesis", v.Diagnosis.Anamnesis)
		writeKV("Catatan Diagnosis", v.Diagnosis.DiagnosisNotes)
		if v.Diagnosis.ActionPlan != "" {
			writeKV("Rencana Tindakan", v.Diagnosis.ActionPlan)
		}
	}

	if v.Prescription != nil {
		sectionHeader(fmt.Sprintf("4. Resep Obat (Status: %s)", v.Prescription.Status))
		if v.Prescription.Notes != "" {
			writeKV("Catatan Resep", v.Prescription.Notes)
		}
		pdf.Ln(2)
		cols := []float64{10, 58, 25, 25, 18, 44}
		hdrs := []string{"No", "Nama Obat", "Dosis", "Frekuensi", "Qty", "Instruksi"}
		pdf.SetFont("Arial", "B", 8)
		pdf.SetFillColor(30, 64, 175)
		pdf.SetTextColor(255, 255, 255)
		for i, h := range hdrs {
			pdf.CellFormat(cols[i], 6, h, "1", 0, "C", true, 0, "")
		}
		pdf.Ln(-1)

		pdf.SetFont("Arial", "", 8)
		pdf.SetTextColor(0, 0, 0)
		for idx, it := range v.Prescription.Items {
			row := []string{
				fmt.Sprintf("%d", idx+1),
				truncateText(it.MedicineName, 34),
				it.Dosage,
				it.Frequency,
				fmt.Sprintf("%d", it.Quantity),
				truncateText(it.Instructions, 26),
			}
			for i, val := range row {
				align := "L"
				if i == 0 || i == 4 {
					align = "C"
				}
				pdf.CellFormat(cols[i], 6, val, "1", 0, align, false, 0, "")
			}
			pdf.Ln(-1)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func truncateText(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}
