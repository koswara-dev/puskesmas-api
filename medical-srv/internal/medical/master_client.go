package medical

import (
	"context"
	"errors"
	"fmt"
	"time"

	"medical-srv/pb/masterpb"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// MasterClient defines the contract for validating master data references via master-srv.
type MasterClient interface {
	ValidateVisitRefs(ctx context.Context, tenantID, corrID, patientID, clinicID, doctorID string) error
}

// GRPCMasterClient communicates synchronously with master-srv over gRPC.
type GRPCMasterClient struct {
	client     masterpb.MasterServiceClient
	serviceKey string
}

// NewGRPCMasterClient creates a GRPCMasterClient.
func NewGRPCMasterClient(client masterpb.MasterServiceClient, serviceKey string) *GRPCMasterClient {
	return &GRPCMasterClient{client: client, serviceKey: serviceKey}
}

// ValidateVisitRefs invokes MasterService.ValidateVisitRefs via gRPC with 5s timeout and metadata propagation.
func (g *GRPCMasterClient) ValidateVisitRefs(ctx context.Context, tenantID, corrID, patientID, clinicID, doctorID string) error {
	cCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	md := metadata.Pairs(
		"x-internal-service-key", g.serviceKey,
		"x-tenant-id", tenantID,
		"x-correlation-id", corrID,
	)
	cCtx = metadata.NewOutgoingContext(cCtx, md)

	_, err := g.client.ValidateVisitRefs(cCtx, &masterpb.ValidateVisitRefsRequest{
		PatientId: patientID,
		ClinicId:  clinicID,
		DoctorId:  doctorID,
	})
	if err == nil {
		return nil
	}

	st, ok := status.FromError(err)
	if !ok {
		return fmt.Errorf("gagal menghubungi master-srv gRPC: %w", err)
	}

	switch st.Code() {
	case codes.InvalidArgument:
		return errors.Join(ErrValidation, errors.New(st.Message()))
	case codes.NotFound:
		return errors.Join(ErrNotFound, errors.New(st.Message()))
	default:
		return fmt.Errorf("master-srv gRPC error (%s): %s", st.Code(), st.Message())
	}
}
