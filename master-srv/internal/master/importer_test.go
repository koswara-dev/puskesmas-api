package master

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type spyNotify struct {
	mu     sync.Mutex
	events []string
}

func (s *spyNotify) Publish(_ context.Context, _, _, eventType, _, _, _, _ string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, eventType)
}

func TestPatientImportManagerWorkerPoolAndIsolation(t *testing.T) {
	repo := &mockPatientRepo{patients: make(map[string]Patient)}
	notify := &spyNotify{}
	mgr := NewPatientImportManager(repo, notify, nil, zap.NewNop(), 4)

	tmp, err := os.CreateTemp("", "test-import-*.csv")
	if err != nil {
		t.Fatalf("CreateTemp: %v", err)
	}
	_, _ = tmp.WriteString("nik,full_name,birth_date,gender,bpjs_number,phone,address\n")
	for i := 1; i <= 2500; i++ {
		nik := fmt.Sprintf("3201010101%06d", i)
		_, _ = tmp.WriteString(fmt.Sprintf("%s,Pasien %d,1990-01-01,L,0001234567890,08123456789,Bogor\n", nik, i))
	}
	// Invalid row (bad NIK) -> partial success should still commit the 2500 valid rows
	_, _ = tmp.WriteString("123,Invalid NIK,1990-01-01,L,,,\n")
	_ = tmp.Close()

	tenantA := uuid.NewString()
	tenantB := uuid.NewString()

	job, err := mgr.StartImport(tenantA, "corr-1", uuid.NewString(), "ADMIN", "127.0.0.1", tmp.Name())
	if err != nil {
		t.Fatalf("StartImport: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	var final *ImportJobResult
	for time.Now().Before(deadline) {
		j, ok := mgr.GetJob(tenantA, job.JobID)
		if ok && j.Status == ImportStatusCompleted {
			final = j
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if final == nil {
		t.Fatalf("import job did not complete in time")
	}
	if final.TotalRows != 2501 || final.SucceededRows != 2500 || final.FailedRows != 1 {
		t.Fatalf("unexpected counts: total=%d ok=%d fail=%d", final.TotalRows, final.SucceededRows, final.FailedRows)
	}
	if len(final.SampleErrors) != 1 {
		t.Fatalf("expected 1 sample error, got %d", len(final.SampleErrors))
	}

	// Tenant isolation check
	if _, ok := mgr.GetJob(tenantB, job.JobID); ok {
		t.Fatalf("expected tenantB not to see tenantA import job")
	}

	notify.mu.Lock()
	defer notify.mu.Unlock()
	if len(notify.events) != 1 || notify.events[0] != "PATIENT_IMPORT_COMPLETED" {
		t.Fatalf("expected PATIENT_IMPORT_COMPLETED notification, got %v", notify.events)
	}
}
