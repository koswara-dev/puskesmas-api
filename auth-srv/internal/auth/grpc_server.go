package auth

import (
	"context"
	"crypto/subtle"
	"time"

	"auth-srv/internal/audit"
	"auth-srv/pb/authpb"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// GRPCServer implements authpb.AuthServiceServer for inter-service token validation and audit logging.
type GRPCServer struct {
	authpb.UnimplementedAuthServiceServer
	svc    *Service
	audits audit.Repository
}

// NewGRPCServer creates a new AuthService gRPC server.
func NewGRPCServer(svc *Service, audits audit.Repository) *GRPCServer {
	return &GRPCServer{svc: svc, audits: audits}
}

// ValidateToken verifies the JWT and checks cross-tenant isolation against requested tenant_id.
func (g *GRPCServer) ValidateToken(_ context.Context, req *authpb.ValidateTokenRequest) (*authpb.ValidateTokenResponse, error) {
	claims, err := g.svc.ValidateToken(req.GetToken())
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "token tidak valid atau sudah kedaluwarsa")
	}

	if req.GetTenantId() != "" && req.GetTenantId() != claims.TenantID {
		return nil, status.Error(codes.PermissionDenied, "akses ditolak: tenant tidak sesuai dengan token")
	}

	return &authpb.ValidateTokenResponse{
		Valid:    true,
		UserId:   claims.UserID,
		Role:     claims.Role,
		TenantId: claims.TenantID,
	}, nil
}

// RecordAuditLog appends an immutable compliance entry into audit_logs.
func (g *GRPCServer) RecordAuditLog(ctx context.Context, req *authpb.RecordAuditLogRequest) (*authpb.RecordAuditLogResponse, error) {
	tID, err := uuid.Parse(req.GetTenantId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "tenant_id harus UUID valid")
	}

	var actorPtr *uuid.UUID
	if req.GetActorId() != "" {
		if aID, err := uuid.Parse(req.GetActorId()); err == nil {
			actorPtr = &aID
		}
	}

	err = g.audits.Append(ctx, &audit.AuditLog{
		ID:            uuid.New(),
		TenantID:      tID,
		CorrelationID: req.GetCorrelationId(),
		ActorID:       actorPtr,
		ActorRole:     req.GetActorRole(),
		Action:        req.GetAction(),
		EntityType:    req.GetEntityType(),
		EntityID:      req.GetEntityId(),
		IPAddress:     req.GetIpAddress(),
		Metadata:      req.GetMetadataJson(),
		CreatedAt:     time.Now(),
	})
	if err != nil {
		return nil, status.Error(codes.Internal, "gagal menyimpan audit log")
	}

	return &authpb.RecordAuditLogResponse{Recorded: true}, nil
}

// UnaryAuthAndLogInterceptor validates x-internal-service-key metadata and emits Zap structured logs.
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
