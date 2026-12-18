# ---------------- STAGE 1: Build ----------------
FROM golang:alpine AS builder
WORKDIR /app

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/medical-srv ./cmd/api

# ---------------- STAGE 2: Minimal Runtime ----------------
FROM alpine:3.21 AS runner
WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup

USER appuser

COPY --chown=appuser:appgroup --from=builder /app/medical-srv ./medical-srv

ENV APP_ENV=production
ENV PORT=8083
ENV TZ=Asia/Jakarta
EXPOSE 8083

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8083/api/v1/health || exit 1

CMD ["./medical-srv"]
