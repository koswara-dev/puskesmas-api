package master

import (
	"context"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc/metadata"
	"master-srv/pb/notificationpb"
)

// NotificationClient emits real-time events to notification-srv.
type NotificationClient interface {
	Publish(ctx context.Context, tenantID, corrID, eventType, visitID, queueCode, message, actorRole string)
}

type grpcNotificationClient struct {
	client      notificationpb.NotificationServiceClient
	internalKey string
	log         *zap.Logger
}

// NewGRPCNotificationClient creates a best-effort gRPC NotificationClient.
func NewGRPCNotificationClient(client notificationpb.NotificationServiceClient, internalKey string, log *zap.Logger) NotificationClient {
	return &grpcNotificationClient{
		client:      client,
		internalKey: internalKey,
		log:         log,
	}
}

func (n *grpcNotificationClient) Publish(ctx context.Context, tenantID, corrID, eventType, visitID, queueCode, message, actorRole string) {
	if n == nil || n.client == nil {
		return
	}
	md := metadata.Pairs(
		"x-internal-service-key", n.internalKey,
		"x-tenant-id", tenantID,
		"x-correlation-id", corrID,
	)
	outCtx, cancel := context.WithTimeout(metadata.NewOutgoingContext(ctx, md), 2*time.Second)
	defer cancel()

	_, err := n.client.PublishEvent(outCtx, &notificationpb.PublishEventRequest{
		EventType: eventType,
		VisitId:   visitID,
		QueueCode: queueCode,
		Message:   message,
		ActorRole: actorRole,
	})
	if err != nil && n.log != nil {
		n.log.Warn("gagal mengirim notifikasi ke notification-srv",
			zap.String("event_type", eventType),
			zap.String("tenant_id", tenantID),
			zap.Error(err),
		)
	}
}
