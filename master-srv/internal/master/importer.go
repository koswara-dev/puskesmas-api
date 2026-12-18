package master

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"master-srv/pkg/validator"
)

const (
	importBatchSize   = 1000
	maxSampleErrors   = 50
	defaultWorkerSize = 4
	maxWorkerSize     = 16
)

// ImportJobStatus represents the lifecycle state of a bulk patient import job.
type ImportJobStatus string

const (
	ImportStatusPending    ImportJobStatus = "PENDING"
	ImportStatusProcessing ImportJobStatus = "PROCESSING"
	ImportStatusCompleted  ImportJobStatus = "COMPLETED"
	ImportStatusFailed     ImportJobStatus = "FAILED"
)

// ImportErrorSample records a single invalid CSV row without failing the whole batch.
type ImportErrorSample struct {
	Row    int64  `json:"row"`
	NIK    string `json:"nik,omitempty"`
	Reason string `json:"reason"`
}

// ImportJobResult describes the tenant-isolated status and metrics of a bulk import job.
type ImportJobResult struct {
	JobID         string              `json:"job_id"`
	TenantID      string              `json:"tenant_id"`
	Status        ImportJobStatus     `json:"status"`
	WorkerCount   int                 `json:"worker_count"`
	BatchSize     int                 `json:"batch_size"`
	TotalRows     int64               `json:"total_rows"`
	ProcessedRows int64               `json:"processed_rows"`
	SucceededRows int64               `json:"succeeded_rows"`
	FailedRows    int64               `json:"failed_rows"`
	DurationMs    int64               `json:"duration_ms"`
	SampleErrors  []ImportErrorSample `json:"sample_errors,omitempty"`
	ErrorMessage  string              `json:"error_message,omitempty"`
	StartedAt     time.Time           `json:"started_at"`
	CompletedAt   *time.Time          `json:"completed_at,omitempty"`
}

type csvRow struct {
	rowNum int64
	cols   []string
}

type jobEntry struct {
	mu           sync.RWMutex
	result       ImportJobResult
	sampleErrors []ImportErrorSample
}

// PatientImportManager orchestrates streaming CSV parsing, bounded worker pool batch upserts, and SSE notifications.
type PatientImportManager struct {
	repo        PatientRepository
	notify      NotificationClient
	audit       AuditClient
	log         *zap.Logger
	workerCount int

	mu   sync.RWMutex
	jobs map[string]*jobEntry
}

// NewPatientImportManager creates a new PatientImportManager with a bounded worker count.
func NewPatientImportManager(repo PatientRepository, notify NotificationClient, audit AuditClient, log *zap.Logger, workerCount int) *PatientImportManager {
	if workerCount <= 0 {
		workerCount = defaultWorkerSize
	}
	if workerCount > maxWorkerSize {
		workerCount = maxWorkerSize
	}
	return &PatientImportManager{
		repo:        repo,
		notify:      notify,
		audit:       audit,
		log:         log,
		workerCount: workerCount,
		jobs:        make(map[string]*jobEntry),
	}
}

// StartImport registers an async import job from a temporary CSV file and launches the worker pool.
func (m *PatientImportManager) StartImport(tenantID, corrID, actorID, actorRole, clientIP, filePath string) (*ImportJobResult, error) {
	tUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return nil, err
	}

	jobID := uuid.NewString()
	now := time.Now()
	entry := &jobEntry{
		result: ImportJobResult{
			JobID:       jobID,
			TenantID:    tenantID,
			Status:      ImportStatusPending,
			WorkerCount: m.workerCount,
			BatchSize:   importBatchSize,
			StartedAt:   now,
		},
	}

	m.mu.Lock()
	m.jobs[jobID] = entry
	m.mu.Unlock()

	snapshot := entry.result
	go m.runJob(entry, tUUID, corrID, actorID, actorRole, clientIP, filePath)
	return &snapshot, nil
}

// GetJob returns a tenant-isolated snapshot of an import job.
func (m *PatientImportManager) GetJob(tenantID, jobID string) (*ImportJobResult, bool) {
	m.mu.RLock()
	entry, ok := m.jobs[jobID]
	m.mu.RUnlock()
	if !ok {
		return nil, false
	}

	entry.mu.RLock()
	defer entry.mu.RUnlock()
	if entry.result.TenantID != tenantID {
		return nil, false
	}

	cp := entry.result
	if len(entry.sampleErrors) > 0 {
		cp.SampleErrors = make([]ImportErrorSample, len(entry.sampleErrors))
		copy(cp.SampleErrors, entry.sampleErrors)
	}
	return &cp, true
}

func (m *PatientImportManager) runJob(entry *jobEntry, tenantUUID uuid.UUID, corrID, actorID, actorRole, clientIP, filePath string) {
	defer func() { _ = os.Remove(filePath) }()

	entry.mu.Lock()
	entry.result.Status = ImportStatusProcessing
	entry.mu.Unlock()

	f, err := os.Open(filePath)
	if err != nil {
		m.failJob(entry, tenantUUID.String(), corrID, actorRole, "gagal membuka file CSV: "+err.Error())
		return
	}
	defer func() { _ = f.Close() }()

	reader := csv.NewReader(f)
	reader.ReuseRecord = false
	reader.TrimLeadingSpace = true

	// Read and validate header row
	header, err := reader.Read()
	if err != nil {
		m.failJob(entry, tenantUUID.String(), corrID, actorRole, "file CSV kosong atau header tidak valid")
		return
	}
	if len(header) < 4 {
		m.failJob(entry, tenantUUID.String(), corrID, actorRole, "header CSV minimal: nik,full_name,birth_date,gender")
		return
	}

	var totalRows atomic.Int64
	var processedRows atomic.Int64
	var succeededRows atomic.Int64
	var failedRows atomic.Int64

	recordError := func(rowNum int64, nik, reason string) {
		failedRows.Add(1)
		entry.mu.Lock()
		if len(entry.sampleErrors) < maxSampleErrors {
			entry.sampleErrors = append(entry.sampleErrors, ImportErrorSample{
				Row:    rowNum,
				NIK:    validator.MaskNIK(nik),
				Reason: reason,
			})
		}
		entry.mu.Unlock()
	}

	chunkCh := make(chan []csvRow, m.workerCount*2)
	var wg sync.WaitGroup

	for w := 0; w < m.workerCount; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for chunk := range chunkCh {
				batch := make([]Patient, 0, len(chunk))
				dedupIndex := make(map[string]int, len(chunk))
				now := time.Now()

				for _, row := range chunk {
					p, reason := parsePatientCSVRow(tenantUUID, row.cols, now)
					if reason != "" {
						var rawNIK string
						if len(row.cols) > 0 {
							rawNIK = row.cols[0]
						}
						recordError(row.rowNum, rawNIK, reason)
						processedRows.Add(1)
						continue
					}
					// Deduplicate within the same batch so PostgreSQL ON CONFLICT DO UPDATE never hits the same key twice.
					if idx, exists := dedupIndex[p.NIK]; exists {
						batch[idx] = p
					} else {
						dedupIndex[p.NIK] = len(batch)
						batch = append(batch, p)
					}
				}

				if len(batch) > 0 {
					affected, upErr := m.repo.UpsertPatientsBatch(context.Background(), batch)
					if upErr != nil {
						for _, p := range batch {
							recordError(0, p.NIK, "gagal upsert batch: "+upErr.Error())
						}
					} else {
						succeededRows.Add(affected)
					}
					processedRows.Add(int64(len(batch)))
				}

				entry.mu.Lock()
				entry.result.TotalRows = totalRows.Load()
				entry.result.ProcessedRows = processedRows.Load()
				entry.result.SucceededRows = succeededRows.Load()
				entry.result.FailedRows = failedRows.Load()
				entry.mu.Unlock()
			}
		}()
	}

	chunk := make([]csvRow, 0, importBatchSize)
	var rowNum int64 = 1 // 1 = header

	for {
		rec, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		rowNum++
		if readErr != nil {
			totalRows.Add(1)
			recordError(rowNum, "", "format CSV tidak valid: "+readErr.Error())
			processedRows.Add(1)
			continue
		}

		totalRows.Add(1)
		cols := make([]string, len(rec))
		copy(cols, rec)
		chunk = append(chunk, csvRow{rowNum: rowNum, cols: cols})
		if len(chunk) >= importBatchSize {
			chunkCh <- chunk
			chunk = make([]csvRow, 0, importBatchSize)
		}
	}
	if len(chunk) > 0 {
		chunkCh <- chunk
	}
	close(chunkCh)
	wg.Wait()

	finished := time.Now()
	entry.mu.Lock()
	entry.result.Status = ImportStatusCompleted
	entry.result.TotalRows = totalRows.Load()
	entry.result.ProcessedRows = processedRows.Load()
	entry.result.SucceededRows = succeededRows.Load()
	entry.result.FailedRows = failedRows.Load()
	entry.result.CompletedAt = &finished
	entry.result.DurationMs = finished.Sub(entry.result.StartedAt).Milliseconds()
	finalRes := entry.result
	entry.mu.Unlock()

	if m.audit != nil {
		m.audit.Record(context.Background(), tenantUUID.String(), corrID, actorID, actorRole,
			"BULK_IMPORT_PATIENTS", "patients", finalRes.JobID, clientIP, map[string]string{
				"total":     fmt.Sprintf("%d", finalRes.TotalRows),
				"succeeded": fmt.Sprintf("%d", finalRes.SucceededRows),
				"failed":    fmt.Sprintf("%d", finalRes.FailedRows),
			})
	}
	if m.notify != nil {
		msg := fmt.Sprintf("Import pasien selesai: %d berhasil, %d gagal dari %d baris (%d ms)",
			finalRes.SucceededRows, finalRes.FailedRows, finalRes.TotalRows, finalRes.DurationMs)
		m.notify.Publish(context.Background(), tenantUUID.String(), corrID,
			"PATIENT_IMPORT_COMPLETED", finalRes.JobID, "", msg, actorRole)
	}
	if m.log != nil {
		m.log.Info("patient bulk import completed",
			zap.String("job_id", finalRes.JobID),
			zap.String("tenant_id", finalRes.TenantID),
			zap.Int64("total_rows", finalRes.TotalRows),
			zap.Int64("succeeded_rows", finalRes.SucceededRows),
			zap.Int64("failed_rows", finalRes.FailedRows),
			zap.Int64("duration_ms", finalRes.DurationMs),
		)
	}
}

func (m *PatientImportManager) failJob(entry *jobEntry, tenantID, corrID, actorRole, msg string) {
	finished := time.Now()
	entry.mu.Lock()
	entry.result.Status = ImportStatusFailed
	entry.result.ErrorMessage = msg
	entry.result.CompletedAt = &finished
	entry.result.DurationMs = finished.Sub(entry.result.StartedAt).Milliseconds()
	jobID := entry.result.JobID
	entry.mu.Unlock()

	if m.notify != nil {
		m.notify.Publish(context.Background(), tenantID, corrID,
			"PATIENT_IMPORT_FAILED", jobID, "", "Import pasien gagal: "+msg, actorRole)
	}
}

// parsePatientCSVRow expects columns: nik,full_name,birth_date,gender[,bpjs_number,phone,address]
func parsePatientCSVRow(tenantUUID uuid.UUID, cols []string, now time.Time) (Patient, string) {
	if len(cols) < 4 {
		return Patient{}, "jumlah kolom kurang dari 4"
	}
	nik := strings.TrimSpace(cols[0])
	fullName := strings.TrimSpace(cols[1])
	birthDateStr := strings.TrimSpace(cols[2])
	gender := strings.ToUpper(strings.TrimSpace(cols[3]))

	if err := validator.ValidateNIK(nik); err != nil {
		return Patient{}, "NIK harus 16 digit angka"
	}
	if len(fullName) < 2 || len(fullName) > 150 {
		return Patient{}, "full_name harus 2..150 karakter"
	}
	parsedBirthDate, err := time.Parse("2006-01-02", birthDateStr)
	if err != nil {
		return Patient{}, "birth_date harus YYYY-MM-DD"
	}
	if err := validator.ValidateGender(gender); err != nil {
		return Patient{}, "gender harus L atau P"
	}

	var phone, address string
	if len(cols) > 4 {
		bpjs := strings.TrimSpace(cols[4])
		if bpjs != "" {
			if err := validator.ValidateBPJSNumber(bpjs); err != nil {
				return Patient{}, "bpjs_number harus 13 digit angka"
			}
		}
	}
	if len(cols) > 5 {
		phone = strings.TrimSpace(cols[5])
	}
	if len(cols) > 6 {
		address = strings.TrimSpace(cols[6])
	}

	return Patient{
		ID:        uuid.New(),
		TenantID:  tenantUUID,
		NIK:       nik,
		FullName:  fullName,
		BirthDate: parsedBirthDate,
		Gender:    gender,
		Phone:     phone,
		Address:   address,
		CreatedAt: now,
		UpdatedAt: now,
	}, ""
}
