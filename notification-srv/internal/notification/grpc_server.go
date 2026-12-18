package notification

import (
	"context"
	"crypto/subtle"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"notification-srv/pb/notificationpb"
)

type metaCtxKey struct{}

type grpcMeta struct {
	tenantID string
	corrID   string
}

// GRPCServer implements notificationpb.NotificationServiceServer.
type GRPCServer struct {
	notificationpb.UnimplementedNotificationServiceServer
	broker *Broker
}

// NewGRPCServer creates a new NotificationService gRPC server.
func NewGRPCServer(broker *Broker) *GRPCServer {
	return &GRPCServer{broker: broker}
}

// PublishEvent receives an event via gRPC and pushes it to the tenant's SSE subscribers.
func (g *GRPCServer) PublishEvent(ctx context.Context, req *notificationpb.PublishEventRequest) (*notificationpb.PublishEventResponse, error) {
	meta, _ := ctx.Value(metaCtxKey{}).(grpcMeta)
	if _, err := uuid.Parse(meta.tenantID); err != nil {
		return nil, status.Error(codes.InvalidArgument, "metadata x-tenant-id harus UUID valid")
	}
	if req.GetEventType() == "" {
		return nil, status.Error(codes.InvalidArgument, "event_type wajib diisi")
	}

	g.broker.Publish(Event{
		EventType:     req.GetEventType(),
		TenantID:      meta.tenantID,
		VisitID:       req.GetVisitId(),
		QueueCode:     req.GetQueueCode(),
		Message:       req.GetMessage(),
		ActorRole:     req.GetActorRole(),
		CorrelationID: meta.corrID,
		Timestamp:     time.Now(),
	})

	return &notificationpb.PublishEventResponse{Delivered: true}, nil
}

// UnaryAuthAndLogInterceptor validates x-internal-service-key and logs gRPC calls via Zap.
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

		ctx = context.WithValue(ctx, metaCtxKey{}, grpcMeta{tenantID: tenantID, corrID: corrID})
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
