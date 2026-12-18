package medical

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"medical-srv/pb/masterpb"
)

type mockMedicalRepo struct {
	mu     sync.RWMutex
	visits map[string]Visit
	queues map[string]int
}

func newMockMedicalRepo() *mockMedicalRepo {
	return &mockMedicalRepo{
		visits: make(map[string]Visit),
		queues: make(map[string]int),
	}
}

func (m *mockMedicalRepo) RegisterVisitWithQueue(_ context.Context, v *Visit) (*Queue, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.visits {
		if existing.TenantID == v.TenantID &&
			existing.PatientID == v.PatientID &&
			existing.ClinicID == v.ClinicID &&
			existing.VisitDate.Equal(v.VisitDate) {
			return nil, errors.Join(ErrConflict, errors.New("pasien sudah terdaftar di poli ini hari ini"))
		}
	}

	key := fmt.Sprintf("%s:%s:%s", v.TenantID, v.ClinicID, v.VisitDate.Format("2006-01-02"))
	m.queues[key]++
	num := m.queues[key]

	q := &Queue{
		ID:          uuid.New(),
		TenantID:    v.TenantID,
		VisitID:     v.ID,
		ClinicID:    v.ClinicID,
		QueueDate:   v.VisitDate,
		QueueNumber: num,
		QueueCode:   fmt.Sprintf("A-%03d", num),
		Status:      "WAITING",
	}
	copyV := *v
	copyV.Queue = q
	m.visits[v.ID.String()] = copyV
	return q, nil
}

func (m *mockMedicalRepo) FindVisitByID(_ context.Context, tenantID, visitID string) (*Visit, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.visits[visitID]
	if !ok || v.TenantID.String() != tenantID {
		return nil, ErrNotFound
	}
	copyV := v
	return &copyV, nil
}

func (m *mockMedicalRepo) FindVisitDetail(ctx context.Context, tenantID, visitID string) (*Visit, error) {
	return m.FindVisitByID(ctx, tenantID, visitID)
}

func (m *mockMedicalRepo) ListVisitsForReport(_ context.Context, tenantID string, _ VisitReportFilter) ([]Visit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Visit, 0)
	for _, v := range m.visits {
		if v.TenantID.String() == tenantID {
			out = append(out, v)
		}
	}
	return out, nil
}

func (m *mockMedicalRepo) RecordVitalSign(_ context.Context, visit *Visit, vs *VitalSign) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.visits[visit.ID.String()]
	v.VitalSign = vs
	v.Status = VisitStatusTTVDone
	m.visits[visit.ID.String()] = v
	return nil
}

func (m *mockMedicalRepo) CreateDiagnosis(_ context.Context, visit *Visit, d *Diagnosis) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.visits[visit.ID.String()]
	v.Diagnosis = d
	v.Status = VisitStatusExamined
	m.visits[visit.ID.String()] = v
	return nil
}

func (m *mockMedicalRepo) CreatePrescription(_ context.Context, p *Prescription) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.visits[p.VisitID.String()]
	v.Prescription = p
	m.visits[p.VisitID.String()] = v
	return nil
}

func (m *mockMedicalRepo) DispensePrescription(_ context.Context, visit *Visit) (*Prescription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.visits[visit.ID.String()]
	if v.Prescription == nil {
		return nil, ErrNotFound
	}
	v.Prescription.Status = "DISPENSED"
	v.Status = VisitStatusCompleted
	m.visits[visit.ID.String()] = v
	return v.Prescription, nil
}

type mockMasterClient struct {
	err error
}

func (m *mockMasterClient) ValidateVisitRefs(_ context.Context, _, _, _, _, _ string) error {
	return m.err
}

func TestClinicalWorkflowAndStateMachine(t *testing.T) {
	repo := newMockMedicalRepo()
	svc := NewService(repo, &mockMasterClient{})
	ctx := context.Background()
	tenantID := uuid.NewString()
	otherTenantID := uuid.NewString()
	doctorID := uuid.NewString()

	visit, err := svc.RegisterVisit(ctx, tenantID, "corr-123", CreateVisitRequest{
		PatientID: uuid.NewString(),
		ClinicID:  uuid.NewString(),
		DoctorID:  doctorID,
		VisitDate: "2026-12-16",
	})
	if err != nil {
		t.Fatalf("RegisterVisit() error = %v", err)
	}
	if visit.Queue == nil || visit.Queue.QueueCode != "A-001" {
		t.Fatalf("unexpected queue: %+v", visit.Queue)
	}

	// Negative: Diagnosis before TTV must fail with ErrInvalidState
	if _, err := svc.CreateDiagnosis(ctx, tenantID, visit.ID, CreateDiagnosisRequest{
		DoctorID:       doctorID,
		Anamnesis:      "Demam 3 hari",
		ICD10Code:      "R50",
		DiagnosisNotes: "Febris",
	}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("CreateDiagnosis before TTV err = %v, want ErrInvalidState", err)
	}

	// Negative: Out-of-range temperature
	if _, err := svc.RecordVitalSign(ctx, tenantID, visit.ID, RecordVitalSignRequest{
		ChiefComplaint: "Demam",
		SystolicBP:     120,
		DiastolicBP:    80,
		TemperatureC:   65.0,
		WeightKg:       60,
		HeightCm:       170,
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("RecordVitalSign invalid temp err = %v, want ErrValidation", err)
	}

	// Positive: Record TTV -> TTV_DONE
	if _, err := svc.RecordVitalSign(ctx, tenantID, visit.ID, RecordVitalSignRequest{
		ChiefComplaint: "Demam tinggi",
		SystolicBP:     120,
		DiastolicBP:    80,
		TemperatureC:   38.5,
		WeightKg:       60,
		HeightCm:       170,
	}); err != nil {
		t.Fatalf("RecordVitalSign() error = %v", err)
	}

	// Positive: Diagnosis -> EXAMINED
	if _, err := svc.CreateDiagnosis(ctx, tenantID, visit.ID, CreateDiagnosisRequest{
		DoctorID:       doctorID,
		Anamnesis:      "Demam 3 hari",
		ICD10Code:      "R50.9",
		DiagnosisNotes: "Febris",
	}); err != nil {
		t.Fatalf("CreateDiagnosis() error = %v", err)
	}

	// Positive: Prescription
	presc, err := svc.CreatePrescription(ctx, tenantID, visit.ID, CreatePrescriptionRequest{
		DoctorID: doctorID,
		Items: []PrescriptionItemRequest{
			{MedicineName: "Paracetamol", Dosage: "500mg", Frequency: "3x1", Quantity: 10},
		},
	})
	if err != nil {
		t.Fatalf("CreatePrescription() error = %v", err)
	}
	if len(presc.Items) != 1 {
		t.Fatalf("prescription items = %d, want 1", len(presc.Items))
	}

	// Cross-tenant isolation check
	if _, err := svc.GetVisitDetail(ctx, otherTenantID, visit.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant GetVisitDetail err = %v, want ErrNotFound", err)
	}
}

type stubMasterGRPCServer struct {
	masterpb.UnimplementedMasterServiceServer
	gotKey, gotTenant, gotCorr string
}

func (s *stubMasterGRPCServer) ValidateVisitRefs(ctx context.Context, _ *masterpb.ValidateVisitRefsRequest) (*masterpb.ValidateVisitRefsResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	if v := md.Get("x-internal-service-key"); len(v) > 0 {
		s.gotKey = v[0]
	}
	if v := md.Get("x-tenant-id"); len(v) > 0 {
		s.gotTenant = v[0]
	}
	if v := md.Get("x-correlation-id"); len(v) > 0 {
		s.gotCorr = v[0]
	}
	return &masterpb.ValidateVisitRefsResponse{Valid: true}, nil
}

func TestGRPCMasterClientPropagation(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen error: %v", err)
	}
	srv := grpc.NewServer()
	stub := &stubMasterGRPCServer{}
	masterpb.RegisterMasterServiceServer(srv, stub)
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc client error: %v", err)
	}
	defer func() { _ = conn.Close() }()

	client := NewGRPCMasterClient(masterpb.NewMasterServiceClient(conn), "secret-key")
	err = client.ValidateVisitRefs(context.Background(), "11111111-1111-1111-1111-111111111101", "corr-xyz", uuid.NewString(), uuid.NewString(), uuid.NewString())
	if err != nil {
		t.Fatalf("ValidateVisitRefs() error = %v", err)
	}
	if stub.gotKey != "secret-key" || stub.gotTenant != "11111111-1111-1111-1111-111111111101" || stub.gotCorr != "corr-xyz" {
		t.Fatalf("gRPC metadata mismatch: key=%q tenant=%q corr=%q", stub.gotKey, stub.gotTenant, stub.gotCorr)
	}
}
