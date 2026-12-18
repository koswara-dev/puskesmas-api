# `puskesmas-api` — Sistem Informasi Pelayanan Puskesmas (Multi-Tenant Microservices)

Backend REST API terpadu untuk layanan rawat jalan Puskesmas berbasis **Golang**, **Gin**, **GORM (PostgreSQL)**, **gRPC + Protocol Buffers**, **Server-Sent Events (SSE)**, **Swagger UI**, dan **Zap Structured Logging**, dirancang dengan arsitektur **Multi-Tenant (`X-Tenant-ID`)**, **RBAC 5 Role**, dan **4 Microservices** independen:

1. **`auth-srv`** *(HTTP `8083`, gRPC `9083`)* — Autentikasi JWT (`bcrypt`, `tenant_id` claim), upload/download foto profil user ke **MinIO**, validasi token lintas service via gRPC (`AuthService`), serta *append-only* `audit_logs`.
2. **`master-srv`** *(HTTP `8081`, gRPC `9081`)* — Mengelola Master Data (`patients`, `clinics`, `doctors`), **Bulk Import 100rb Pasien CSV** (streaming + bounded worker pool + batch UPSERT + notifikasi SSE), RBAC, serta gRPC `MasterService.ValidateVisitRefs`.
3. **`medical-srv`** *(HTTP `8082`)* — Mengelola alur pelayanan klinis (`visits`, `queues`, `vital_signs`, `diagnoses`, `prescriptions`, `prescription_items`), **Laporan Rekap & Resume Medis PDF** (`fpdf`), transaksi atomik + `FOR UPDATE`, *state machine*, komunikasi gRPC ke `auth-srv` & `master-srv`, serta publish event real-time ke `notification-srv`.
4. **`notification-srv`** *(HTTP `8084`, gRPC `9084`)* — Mengelola notifikasi real-time lintas modul klinis berbasis **SSE (`text/event-stream`)** terisolasi per tenant (`tenant_id`) serta gRPC `NotificationService.PublishEvent`.

---

## Arsitektur Komunikasi Antar-Service

```text
Client (REST/JSON + Authorization: Bearer <JWT> + X-Tenant-ID)
  ├──▶ auth-srv         (:8083 HTTP) ── POST /api/v1/auth/login, GET /api/v1/audit-logs
  ├──▶ master-srv       (:8081 HTTP) ── gRPC AuthService.ValidateToken (:9083)
  │                                  ── gRPC AuthService.RecordAuditLog (:9083)
  ├──▶ medical-srv      (:8082 HTTP) ── gRPC AuthService.ValidateToken (:9083)
  │                                  ── gRPC MasterService.ValidateVisitRefs (:9081)
  │                                  ── gRPC AuthService.RecordAuditLog (:9083)
  │                                  ── gRPC NotificationService.PublishEvent (:9084)
  └──▶ notification-srv (:8084 HTTP) ── GET /api/v1/notifications/stream (SSE)
                                     ── gRPC AuthService.ValidateToken (:9083)
```

---

## Struktur Proyek

```text
puskesmas-api/
├── .env                         # Konfigurasi lokal ke PostgreSQL port 5434
├── .env.example                 # Template environment variables
├── API_DOCS.md                  # Dokumentasi lengkap endpoint, RBAC, gRPC, & request body
├── docker-compose.yml           # Orkestrasi postgres (5432), minio, auth-srv, master-srv, medical-srv, notification-srv
├── proto/
│   ├── auth/auth.proto          # Kontrak gRPC AuthService (ValidateToken, RecordAuditLog)
│   ├── master/master.proto      # Kontrak gRPC MasterService (ValidateVisitRefs)
│   └── notification/notification.proto # Kontrak gRPC NotificationService (PublishEvent)
├── migrations/
│   ├── 001_init_master.sql      # DDL tabel tenants, users, patients, clinics, doctors
│   ├── 002_seed_master.sql      # Sample seed data multi-tenant & 5 role user (Password123!)
│   ├── 003_init_visit_medical.sql # DDL tabel visits, queues, vital_signs, diagnoses, prescriptions
│   └── 004_init_audit_logs.sql  # DDL tabel audit_logs (append-only)
├── auth-srv/                    # Go module independen: auth-srv (HTTP 8083 / gRPC 9083)
│   ├── Dockerfile
│   ├── go.mod
│   ├── cmd/api/main.go
│   ├── pb/authpb/
│   ├── internal/                # auth, audit, route
│   └── pkg/                     # database, middleware (JWTAuth, RequireRoles, ZapLogger), response, validator
├── master-srv/                  # Go module independen: master-srv (HTTP 8081 / gRPC 9081)
│   ├── Dockerfile
│   ├── go.mod
│   ├── cmd/api/main.go
│   ├── pb/{authpb,masterpb}/
│   ├── internal/                # master (HTTP + gRPC server + AuditClient), route
│   └── pkg/                     # database, middleware (AuthGRPCMiddleware, RequireRoles, ZapLogger), response, validator
├── medical-srv/                 # Go module independen: medical-srv (HTTP 8082)
│   ├── Dockerfile
│   ├── go.mod
│   ├── cmd/api/main.go
│   ├── pb/{authpb,masterpb,notificationpb}/
│   ├── internal/                # medical (gRPC MasterClient, AuditClient & NotificationClient), route
│   └── pkg/                     # database, middleware (AuthGRPCMiddleware, RequireRoles, ZapLogger), response, validator
└── notification-srv/            # Go module independen: notification-srv (HTTP 8084 / gRPC 9084)
    ├── Dockerfile
    ├── go.mod
    ├── cmd/api/main.go
    ├── docs/                    # Generated Swagger (OpenAPI 2.0)
    ├── pb/{authpb,notificationpb}/
    ├── internal/                # notification (SSE Broker, HTTP Handler, gRPC Server), route
    └── pkg/                     # database, middleware (AuthGRPCMiddleware, RequireRoles, ZapLogger), response, validator
```

---

## Cara Menjalankan

### Opsi 1: Menjalankan via Docker Compose (PostgreSQL Port `5432`)

```powershell
docker compose up -d --build
```

Stack Docker menjalankan:
- `puskesmas-postgres` (`postgres:18-alpine`, port `5432`, otomatis menjalankan `001` s.d. `004` SQL migrations)
- `puskesmas-auth-srv` (HTTP `8083`, gRPC `9083`)
- `puskesmas-master-srv` (HTTP `8081`, gRPC `9081`)
- `puskesmas-medical-srv` (HTTP `8082`)
- `puskesmas-notification-srv` (HTTP `8084`, gRPC `9084`)

Untuk menghentikan seluruh container:
```powershell
docker compose down
```

### Opsi 2: Menjalankan Lokal via `go run` / `.exe` (PostgreSQL Port `5434`)

Pastikan PostgreSQL aktif pada `DB_PORT=5434` sesuai `.env`:

```powershell
# Terminal 1 — auth-srv (HTTP 8083, gRPC 9083)
Push-Location auth-srv; go run ./cmd/api; Pop-Location

# Terminal 2 — master-srv (HTTP 8081, gRPC 9081)
Push-Location master-srv; go run ./cmd/api; Pop-Location

# Terminal 3 — medical-srv (HTTP 8082)
Push-Location medical-srv; go run ./cmd/api; Pop-Location

# Terminal 4 — notification-srv (HTTP 8084, gRPC 9084)
Push-Location notification-srv; go run ./cmd/api; Pop-Location
```

Untuk build `.exe` lokal:
```powershell
Push-Location auth-srv; go build -trimpath -ldflags="-s -w" -o ..\auth-srv.exe ./cmd/api; Pop-Location
Push-Location master-srv; go build -trimpath -ldflags="-s -w" -o ..\master-srv.exe ./cmd/api; Pop-Location
Push-Location medical-srv; go build -trimpath -ldflags="-s -w" -o ..\medical-srv.exe ./cmd/api; Pop-Location
Push-Location notification-srv; go build -trimpath -ldflags="-s -w" -o ..\notification-srv.exe ./cmd/api; Pop-Location
```

Swagger UI masing-masing service:
- `auth-srv`: `http://localhost:8083/swagger/index.html`
- `master-srv`: `http://localhost:8081/swagger/index.html`
- `medical-srv`: `http://localhost:8082/swagger/index.html`
- `notification-srv`: `http://localhost:8084/swagger/index.html`

---

## Menjalankan Unit & Integration Tests (`-race`)

```powershell
Push-Location auth-srv; go test -race -v ./...; Pop-Location
Push-Location master-srv; go test -race -v ./...; Pop-Location
Push-Location medical-srv; go test -race -v ./...; Pop-Location
Push-Location notification-srv; go test -race -v ./...; Pop-Location
```

### Pengujian E2E Siklus Klinis & SSE Real-Time
Pastikan ke-4 service dan PostgreSQL aktif, lalu jalankan:
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\test_workflow_sse.ps1
```

---

## Backup & Restore Database (Container `psql`)

```powershell
# Backup UTF-8 murni dari container kemenkes-db-container
docker exec kemenkes-db-container pg_dump -U user_kemenkes -d puskesmas --clean --if-exists --no-owner --no-privileges -f /tmp/puskesmas_backup.sql
docker cp kemenkes-db-container:/tmp/puskesmas_backup.sql .\backups\puskesmas_backup.sql

# Restore via container psql ephemeral ke port 5434
docker run --rm -i -e PGPASSWORD=p4ssw0rd -v "${PWD}\backups:/backups:ro" postgres:18-alpine `
  psql -h host.docker.internal -p 5434 -U user_kemenkes -d puskesmas -v ON_ERROR_STOP=1 -f /backups/puskesmas_backup.sql
```

---

## CI/CD GitHub Actions (Docker & Native Non-Docker)

Repositori ini menyediakan dua pipeline otomatis di `.github/workflows/`:

1. **Docker CI/CD** ([`.github/workflows/docker-cicd.yml`](.github/workflows/docker-cicd.yml)):
   - Menjalankan `go test -race -v ./...` untuk seluruh 4 service.
   - Multi-stage Docker build + pemindaian kerentanan **Trivy** (gagal otomatis pada CVE `CRITICAL`).
   - Push image ke **GHCR** (`ghcr.io/<owner>/<repo>-<service>`) pada branch `main`, serta opsi deploy SSH `docker compose pull && docker compose up -d` (aktifkan Repository Variable `ENABLE_DOCKER_DEPLOY=true`).
2. **Native / Bare-Metal CI/CD (Tanpa Docker)** ([`.github/workflows/native-cicd.yml`](.github/workflows/native-cicd.yml)):
   - Menjalankan `go test -race -v ./...` + SAST `gosec`.
   - Mengompilasi 4 static Linux x64 binaries (`CGO_ENABLED=0 GOOS=linux GOARCH=amd64`), mengarsipkan ke `puskesmas-native-release.tar.gz`, dan mengunggah artifact.
   - Mendukung *zero-downtime symlink deployment* (`/opt/puskesmas/releases/<timestamp>` → `/opt/puskesmas/current`) dengan template systemd [`deploy/systemd/puskesmas@.service`](deploy/systemd/puskesmas@.service), verifikasi `/api/v1/health`, dan *auto-rollback* (aktifkan `ENABLE_NATIVE_DEPLOY=true`).

**GitHub Secrets yang diperlukan untuk tahap SSH Deploy:** `SERVER_HOST`, `SERVER_USER`, `SSH_PRIVATE_KEY` (opsional `SERVER_PORT`).

---

## Arsitektur Keamanan, RBAC & Observabilitas

- **JWT Authentication (`OWASP API2:2023`)**: Login menggunakan `bcrypt`, menandatangani JWT (`user_id`, `role`, `tenant_id`, `exp`), dan mengembalikan pesan generik `"username atau password salah"` saat gagal (`401`).
- **Multi-Tenant Isolation (`OWASP API1:2023`)**: Header `X-Tenant-ID` wajib cocok dengan klaim `tenant_id` di JWT (ketidakcocokan ditolak dengan `403 Forbidden`), dan seluruh query repository memfilter `tenant_id = ?`.
- **RBAC 5 Role (`OWASP API5:2023`)**: `RequireRoles` membatasi akses berdasarkan role `ADMIN`, `REGISTRATION`, `NURSE`, `DOCTOR`, dan `PHARMACIST` (`403 Forbidden` jika tidak berhak).
- **gRPC Security & Timeout**: Komunikasi antar-service menggunakan gRPC dengan `context.WithTimeout(5s)` serta metadata `x-internal-service-key`, `x-tenant-id`, dan `x-correlation-id`.
- **Concurrency-Safe Queue**: Pendaftaran kunjungan menggunakan `db.Transaction` + `SELECT ... FOR UPDATE` (`clause.Locking{Strength: "UPDATE"}`) dan *state machine* (`REGISTERED` → `TTV_DONE` → `EXAMINED`).
- **Zap Logging & Audit Trail (`audit_logs`)**: Log terstruktur JSON membawa `correlation_id` tanpa mencatat password/token/PII mentah (`MaskNIK`, `MaskBPJSNumber`).

---

## Dokumentasi Endpoint

Lihat **[API_DOCS.md](./API_DOCS.md)** untuk daftar lengkap URL, akun login RBAC, header, contoh JSON request body, kontrak gRPC, dan sample seed UUID.
