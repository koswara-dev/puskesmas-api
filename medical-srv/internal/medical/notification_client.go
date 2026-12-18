package medical

import (
	"context"
	"time"

	"google.golang.org/grpc/metadata"
	"medical-srv/pb/notificationpb"
)

// NotificationClient emits real-time clinical events to notification-srv via gRPC.
type NotificationClient interface {
	Publish(ctx context.Context, tenantID, corrID, eventType, visitID, queueCode, message, actorRole string)
}

// GRPCNotificationClient implements NotificationClient using notificationpb.NotificationServiceClient.
type GRPCNotificationClient struct {
	client     notificationpb.NotificationServiceClient
	serviceKey string
}

// NewGRPCNotificationClient creates a gRPC NotificationClient.
func NewGRPCNotificationClient(client notificationpb.NotificationServiceClient, serviceKey string) *GRPCNotificationClient {
	return &GRPCNotificationClient{client: client, serviceKey: serviceKey}
}

func (g *GRPCNotificationClient) Publish(ctx context.Context, tenantID, corrID, eventType, visitID, queueCode, message, actorRole string) {
	if g == nil || g.client == nil {
		return
	}
	cCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	md := metadata.Pairs(
		"x-internal-service-key", g.serviceKey,
		"x-tenant-id", tenantID,
		"x-correlation-id", corrID,
	)
	cCtx = metadata.NewOutgoingContext(cCtx, md)

	_, _ = g.client.PublishEvent(cCtx, &notificationpb.PublishEventRequest{
		EventType: eventType,
		VisitId:   visitID,
		QueueCode: queueCode,
		Message:   message,
		ActorRole: actorRole,
	})
}
