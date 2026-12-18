package master

import (
	"context"
	"crypto/subtle"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"master-srv/pb/masterpb"
)

type tenantCtxKey struct{}

// GRPCServer implements masterpb.MasterServiceServer for inter-service validation via gRPC.
type GRPCServer struct {
	masterpb.UnimplementedMasterServiceServer
	svc *Service
}

// NewGRPCServer creates a new MasterService gRPC server.
func NewGRPCServer(svc *Service) *GRPCServer {
	return &GRPCServer{svc: svc}
}

// ValidateVisitRefs verifies that patient, clinic, and doctor exist within the tenant and doctor belongs to clinic.
func (g *GRPCServer) ValidateVisitRefs(ctx context.Context, req *masterpb.ValidateVisitRefsRequest) (*masterpb.ValidateVisitRefsResponse, error) {
	tenantID, _ := ctx.Value(tenantCtxKey{}).(string)
	if _, err := uuid.Parse(tenantID); err != nil {
		return nil, status.Error(codes.InvalidArgument, "metadata x-tenant-id harus UUID valid")
	}

	_, err := g.svc.ValidateVisitRefs(ctx, tenantID, ValidateVisitRefsRequest{
		PatientID: req.GetPatientId(),
		ClinicID:  req.GetClinicId(),
		DoctorID:  req.GetDoctorId(),
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			return nil, status.Error(codes.InvalidArgument, err.Error())
		case errors.Is(err, ErrNotFound):
			return nil, status.Error(codes.NotFound, err.Error())
		default:
			return nil, status.Error(codes.Internal, "gagal memvalidasi referensi master")
		}
	}

	return &masterpb.ValidateVisitRefsResponse{Valid: true}, nil
}

// UnaryAuthAndLogInterceptor checks x-internal-service-key, extracts x-tenant-id, and logs via Zap.
func UnaryAuthAndLogInterceptor(expectedKey string, log *zap.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		start := time.Now()
		md, _ := metadata.FromIncomingContext(ctx)

		var providedKey, corrID, tenantID string
		if vals := md.Get("x-internal-service-key"); len(vals) > 0 {
			providedKey = vals[0]
		}
		if vals := md.Get("x-correlation-id"); len(vals) > 0 {
			corrID = vals[0]
		}
		if vals := md.Get("x-tenant-id"); len(vals) > 0 {
			tenantID = vals[0]
		}

		if expectedKey == "" || subtle.ConstantTimeCompare([]byte(providedKey), []byte(expectedKey)) != 1 {
			log.Warn("grpc_unauthorized", zap.String("method", info.FullMethod), zap.String("correlation_id", corrID))
			return nil, status.Error(codes.Unauthenticated, "internal service key tidak valid")
		}

		ctx = context.WithValue(ctx, tenantCtxKey{}, tenantID)
		resp, err := handler(ctx, req)
		log.Info("grpc_request",
			zap.String("method", info.FullMethod),
			zap.Duration("latency", time.Since(start)),
			zap.String("correlation_id", corrID),
			zap.String("tenant_id", tenantID),
			zap.Error(err),
		)
		return resp, err
	}
}
