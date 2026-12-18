package medical

import (
	"context"
	"encoding/json"
	"time"

	"google.golang.org/grpc/metadata"
	"medical-srv/pb/authpb"
)

// AuditClient records compliance audit events to auth-srv via gRPC.
type AuditClient interface {
	Record(ctx context.Context, tenantID, corrID, actorID, actorRole, action, entityType, entityID, ip string, meta map[string]string)
}

// GRPCAuditClient implements AuditClient using authpb.AuthServiceClient.
type GRPCAuditClient struct {
	client     authpb.AuthServiceClient
	serviceKey string
}

// NewGRPCAuditClient creates a gRPC AuditClient.
func NewGRPCAuditClient(client authpb.AuthServiceClient, serviceKey string) *GRPCAuditClient {
	return &GRPCAuditClient{client: client, serviceKey: serviceKey}
}

func (g *GRPCAuditClient) Record(ctx context.Context, tenantID, corrID, actorID, actorRole, action, entityType, entityID, ip string, meta map[string]string) {
	if g == nil || g.client == nil {
		return
	}
	cCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	md := metadata.Pairs(
		"x-internal-service-key", g.serviceKey,
		"x-correlation-id", corrID,
		"x-tenant-id", tenantID,
	)
	cCtx = metadata.NewOutgoingContext(cCtx, md)

	metaBytes, _ := json.Marshal(meta)
	_, _ = g.client.RecordAuditLog(cCtx, &authpb.RecordAuditLogRequest{
		TenantId:      tenantID,
		CorrelationId: corrID,
		ActorId:       actorID,
		ActorRole:     actorRole,
		Action:        action,
		EntityType:    entityType,
		EntityId:      entityID,
		IpAddress:     ip,
		MetadataJson:  string(metaBytes),
	})
}
