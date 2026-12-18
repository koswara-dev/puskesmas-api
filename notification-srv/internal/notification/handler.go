package notification

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"notification-srv/pkg/middleware"
	"notification-srv/pkg/response"
)

// PublishRequest is the payload for POST /api/v1/notifications/publish.
type PublishRequest struct {
	EventType string `json:"event_type" binding:"required"`
	VisitID   string `json:"visit_id" binding:"omitempty"`
	QueueCode string `json:"queue_code" binding:"omitempty"`
	Message   string `json:"message" binding:"required"`
}

// PublishResult summarizes SSE delivery for manual publish requests.
type PublishResult struct {
	DeliveredSubscribers int   `json:"delivered_subscribers"`
	Event                Event `json:"event"`
}

// Handler exposes HTTP SSE streaming and manual publish endpoints.
type Handler struct {
	broker *Broker
}

// NewHandler creates a new notification Handler.
func NewHandler(broker *Broker) *Handler {
	return &Handler{broker: broker}
}

// Stream godoc
// @Summary Stream notifikasi real-time (SSE)
// @Description Membuka koneksi Server-Sent Events (text/event-stream) yang terisolasi per tenant_id sesuai JWT
// @Tags Notifications
// @Produce text/event-stream
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Success 200 {string} string "Event stream (SSE)"
// @Failure 401,403 {object} response.APIResponse
// @Router /notifications/stream [get]
func (h *Handler) Stream(c *gin.Context) {
	tenantID := c.GetString(middleware.TenantIDContextKey)
	ch := h.broker.Subscribe(tenantID)
	defer h.broker.Unsubscribe(tenantID, ch)

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	// Send initial connected comment so clients know the stream is active immediately.
	_, _ = fmt.Fprintf(c.Writer, ": connected tenant=%s\n\n", tenantID)
	c.Writer.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = fmt.Fprint(c.Writer, ": keepalive\n\n")
			c.Writer.Flush()
		case ev, ok := <-ch:
			if !ok {
				return
			}
			payload, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", ev.EventType, payload)
			c.Writer.Flush()
		}
	}
}

// Publish godoc
// @Summary Publish notifikasi manual ke stream SSE tenant (ADMIN)
// @Description Mengirim event notifikasi ke seluruh subscriber SSE pada tenant yang sama
// @Tags Notifications
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Tenant-ID header string false "Tenant UUID"
// @Param body body PublishRequest true "Payload notifikasi"
// @Success 200 {object} response.APIResponse{data=PublishResult}
// @Failure 400,401,403 {object} response.APIResponse
// @Router /notifications/publish [post]
func (h *Handler) Publish(c *gin.Context) {
	var req PublishRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "payload notifikasi tidak valid", err.Error())
		return
	}

	ev := Event{
		EventType:     req.EventType,
		TenantID:      c.GetString(middleware.TenantIDContextKey),
		VisitID:       req.VisitID,
		QueueCode:     req.QueueCode,
		Message:       req.Message,
		ActorRole:     c.GetString(middleware.UserRoleContextKey),
		CorrelationID: c.GetString(middleware.CorrelationIDContextKey),
		Timestamp:     time.Now(),
	}

	delivered := h.broker.Publish(ev)
	response.OK(c, "notifikasi dipublikasikan", PublishResult{
		DeliveredSubscribers: delivered,
		Event:                ev,
	}, nil)
}
