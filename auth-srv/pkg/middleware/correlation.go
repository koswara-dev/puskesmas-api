package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	// CorrelationIDHeader is the HTTP header name for request tracing across services.
	CorrelationIDHeader = "X-Correlation-ID"
	// CorrelationIDContextKey is the gin.Context key storing the correlation ID.
	CorrelationIDContextKey = "correlation_id"
)

// CorrelationID ensures every request has an X-Correlation-ID and echoes it in the response header.
func CorrelationID() gin.HandlerFunc {
	return func(c *gin.Context) {
		corrID := strings.TrimSpace(c.GetHeader(CorrelationIDHeader))
		if corrID == "" {
			corrID = uuid.NewString()
		}

		c.Set(CorrelationIDContextKey, corrID)
		c.Writer.Header().Set(CorrelationIDHeader, corrID)
		c.Next()
	}
}
