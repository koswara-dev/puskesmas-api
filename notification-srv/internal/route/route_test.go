package route

import (
	"bufio"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"notification-srv/internal/notification"
	"notification-srv/pkg/middleware"
)

type mockAuthClient struct{ tenantID string }

func (m *mockAuthClient) ValidateToken(_ context.Context, _, token, requestedTenant string) (*middleware.TokenInfo, error) {
	if requestedTenant != "" && requestedTenant != m.tenantID {
		return nil, status.Error(codes.PermissionDenied, "akses ditolak: tenant tidak sesuai")
	}
	switch token {
	case "token-admin":
		return &middleware.TokenInfo{UserID: uuid.NewString(), Role: "ADMIN", TenantID: m.tenantID}, nil
	case "token-nurse":
		return &middleware.TokenInfo{UserID: uuid.NewString(), Role: "NURSE", TenantID: m.tenantID}, nil
	default:
		return nil, status.Error(codes.Unauthenticated, "token tidak valid")
	}
}

func TestNotificationRBACAndSSEStream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantA := "11111111-1111-1111-1111-111111111101"
	broker := notification.NewBroker()
	router := NewRouter(notification.NewHandler(broker), &mockAuthClient{tenantID: tenantA}, zap.NewNop())

	// Health -> 200
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	assert.Equal(t, http.StatusOK, rec.Code)

	// Unauthenticated stream -> 401
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/notifications/stream", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// NURSE cannot publish -> 403
	req := httptest.NewRequest(http.MethodPost, "/api/v1/notifications/publish", bytes.NewReader([]byte(`{"event_type":"TEST","message":"hi"}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer token-nurse")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Real SSE stream over httptest.NewServer
	srv := httptest.NewServer(router)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	sseReq, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/notifications/stream", nil)
	require.NoError(t, err)
	sseReq.Header.Set("Authorization", "Bearer token-nurse")

	sseResp, err := http.DefaultClient.Do(sseReq)
	require.NoError(t, err)
	defer func() { _ = sseResp.Body.Close() }()
	assert.Equal(t, http.StatusOK, sseResp.StatusCode)
	assert.Contains(t, sseResp.Header.Get("Content-Type"), "text/event-stream")

	reader := bufio.NewReader(sseResp.Body)
	firstLine, err := reader.ReadString('\n')
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(firstLine, ": connected"))

	// Publish event as ADMIN via HTTP
	pubReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/notifications/publish", bytes.NewReader([]byte(`{"event_type":"QUEUE_CREATED","queue_code":"A-001","message":"Antrean A-001"}`)))
	pubReq.Header.Set("Content-Type", "application/json")
	pubReq.Header.Set("Authorization", "Bearer token-admin")
	pubResp, err := http.DefaultClient.Do(pubReq)
	require.NoError(t, err)
	_ = pubResp.Body.Close()
	assert.Equal(t, http.StatusOK, pubResp.StatusCode)

	var foundEvent bool
	for i := 0; i < 6; i++ {
		line, err := reader.ReadString('\n')
		if err != nil {
			break
		}
		if strings.Contains(line, "event: QUEUE_CREATED") {
			foundEvent = true
			break
		}
	}
	assert.True(t, foundEvent, "expected SSE stream to receive QUEUE_CREATED event")
}
