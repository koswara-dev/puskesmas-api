# ---------------- STAGE 1: Build ----------------
FROM golang:alpine AS builder
WORKDIR /app

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/master-srv ./cmd/api

# ---------------- STAGE 2: Minimal Runtime ----------------
FROM alpine:3.21 AS runner
WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup

USER appuser

COPY --chown=appuser:appgroup --from=builder /app/master-srv ./master-srv

ENV APP_ENV=production
ENV PORT=8081
ENV MASTER_GRPC_PORT=9081
ENV TZ=Asia/Jakarta
EXPOSE 8081 9081

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8081/api/v1/health || exit 1

CMD ["./master-srv"]
