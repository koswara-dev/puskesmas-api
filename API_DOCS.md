# Dokumentasi REST API & gRPC — `puskesmas-api` (4 Microservices)

Dokumentasi lengkap seluruh endpoint untuk **`auth-srv`** (`8081`/`9081`), **`master-srv`** (`8082`/`9082`), **`medical-srv`** (`8083`), dan **`notification-srv`** (`8084`/`9084`).

---

## 1. Base URL, Port gRPC & Sample Seed Data

| Service | HTTP Base URL | gRPC Address | Swagger UI | Tanggung Jawab |
| :--- | :--- | :--- | :--- | :--- |
| **`auth-srv`** | `http://localhost:8081` | `localhost:9081` | `http://localhost:8081/swagger/index.html` | Login JWT, gRPC `ValidateToken` & `RecordAuditLog`, `GET /audit-logs` |
| **`master-srv`** | `http://localhost:8082` | `localhost:9082` | `http://localhost:8082/swagger/index.html` | Master Data (`patients`, `clinics`, `doctors`, foto pasien) & gRPC `ValidateVisitRefs` |
| **`medical-srv`** | `http://localhost:8083` | — | `http://localhost:8083/swagger/index.html` | Alur klinis (`visits`, `queues`, `vital_signs`, `diagnoses`, `prescriptions`) & publish event ke `notification-srv` |
| **`notification-srv`** | `http://localhost:8084` | `localhost:9084` | `http://localhost:8084/swagger/index.html` | Notifikasi real-time SSE (`text/event-stream`) per tenant & gRPC `PublishEvent` |

### Sample Akun Login (`POST http://localhost:8081/api/v1/auth/login`)
Seluruh akun seed di `migrations/002_seed_master.sql` menggunakan password **`Password123!`**:

| Username | Role | Tenant |
| :--- | :--- | :--- |
| `admin_bgr` | `ADMIN` | `PKM-BGR-01` (`11111111-1111-1111-1111-111111111101`) |
| `reg_bgr` | `REGISTRATION` | `PKM-BGR-01` (`11111111-1111-1111-1111-111111111101`) |
| `nurse_bgr` | `NURSE` | `PKM-BGR-01` (`11111111-1111-1111-1111-111111111101`) |
| `doc_bgr` | `DOCTOR` | `PKM-BGR-01` (`11111111-1111-1111-1111-111111111101`) |
| `pharm_bgr` | `PHARMACIST` | `PKM-BGR-01` (`11111111-1111-1111-1111-111111111101`) |
| `doc_dpk` | `DOCTOR` | `PKM-DPK-01` (`11111111-1111-1111-1111-111111111102`) |

### Sample Seed UUID
| Entitas | Tenant `PKM-BGR-01` | Tenant `PKM-DPK-01` |
| :--- | :--- | :--- |
| **Tenant (`X-Tenant-ID`)** | `11111111-1111-1111-1111-111111111101` | `11111111-1111-1111-1111-111111111102` |
| **Patient ID** | `55555555-5555-5555-5555-555555555501` (`Budi Santoso`) | `55555555-5555-5555-5555-555555555504` (`Andi Wijaya`) |
| **Clinic ID** | `33333333-3333-3333-3333-333333333301` (`POLI-UMUM`) | `33333333-3333-3333-3333-333333333304` (`POLI-UMUM`) |
| **Doctor ID** | `44444444-4444-4444-4444-444444444401` (`dr. Ahmad Fauzi`) | `44444444-4444-4444-4444-444444444403` (`dr. Hendra Wijaya`) |

---

## 2. Standar Header & Format Response

### Headers
- `Authorization: Bearer <access_token>` — wajib untuk seluruh endpoint selain `/api/v1/health` dan `POST /api/v1/auth/login`.
- `X-Tenant-ID: <UUID>` — opsional jika sama dengan `tenant_id` di JWT; jika dikirim dan **berbeda** dengan `tenant_id` di JWT, server menolak dengan **`403 Forbidden`** (anti cross-tenant BOLA).
- `X-Correlation-ID: <string>` — opsional (dibuat otomatis jika kosong dan dikembalikan di response header).
- `Content-Type: application/json` — wajib untuk request `POST` / `PUT`.

### Format JSON Response (`APIResponse`)
```json
{
  "success": true,
  "message": "pesan ringkas",
  "data": {},
  "meta": {
    "page": 1,
    "limit": 10,
    "total": 3
  },
  "errors": null
}
```

---

## 3. Endpoints `auth-srv` (`http://localhost:8081`)

### 3.1 Health Check
- **Method & URL**: `GET http://localhost:8081/api/v1/health`
- **Akses**: Publik

### 3.2 Login Pengguna
- **Method & URL**: `POST http://localhost:8081/api/v1/auth/login`
- **Akses**: Publik
- **Request Body**:
```json
{
  "username": "reg_bgr",
  "password": "Password123!"
}
```
- **Response (`200 OK`)**: Mengembalikan `access_token`, `token_type` (`"Bearer"`), `expires_in`, `user_id`, `role`, `tenant_id`.
- **Negative Case**: Username tidak ditemukan, akun non-aktif, atau password salah mengembalikan `401 Unauthorized` dengan pesan generik `"username atau password salah"`.

### 3.3 Lihat Audit Trail *(Append-Only)*
- **Method & URL**: `GET http://localhost:8081/api/v1/audit-logs?page=1&limit=10`
- **RBAC**: **`ADMIN`**
- **Status Code**: `200 OK`, `401 Unauthorized`, `403 Forbidden`.

---

## 4. Endpoints `master-srv` (`http://localhost:8082`)

### 4.1 Health Check
- **Method & URL**: `GET http://localhost:8082/api/v1/health` *(Publik)*

### 4.2 Registrasi Pasien Baru
- **Method & URL**: `POST http://localhost:8082/api/v1/patients`
- **RBAC**: **`ADMIN`**, **`REGISTRATION`**
- **Request Body**:
```json
{
  "nik": "3201010505990001",
  "full_name": "Bagus Pratama",
  "birth_date": "1999-05-05",
  "gender": "L",
  "phone": "081234567890",
  "address": "Jl. Pajajaran No. 15, Bogor"
}
```
- **Aturan Validasi**: `nik` tepat 16 digit angka, `full_name` 3–150 karakter, `birth_date` `YYYY-MM-DD`, `gender` `"L"` / `"P"`.
- **Status Code**: `201 Created`, `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `409 Conflict`.

### 4.3 Cari Pasien Berdasarkan NIK (No PII in URL)
- **Method & URL**: `POST http://localhost:8082/api/v1/patients/search`
- **RBAC**: **`ADMIN`**, **`REGISTRATION`**
- **Request Body**:
```json
{
  "nik": "3201010101900001"
}
```
- **Status Code**: `200 OK`, `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`.

### 4.4 Validasi Nomor BPJS & Gender
- **Method & URL**: `POST http://localhost:8082/api/v1/patients/validate-bpjs`
- **RBAC**: **`ADMIN`**, **`REGISTRATION`**
- **Request Body**:
```json
{
  "nik": "3201010101900001",
  "no_bpjs": "0001234567890",
  "gender": "L"
}
```
- **Status Code**: `200 OK` (mengembalikan `no_bpjs_masked`), `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`.

### 4.5 Daftar Pasien Terpaginasi & Detail Pasien
- **List**: `GET http://localhost:8082/api/v1/patients?page=1&limit=10&q=`
- **Detail**: `GET http://localhost:8082/api/v1/patients/:id`
- **RBAC**: **`ADMIN`**, **`REGISTRATION`**, **`NURSE`**, **`DOCTOR`**
- **Query Params**: `page >= 1`, `1 <= limit <= 100`.
- **Status Code**: `200 OK`, `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`.

### 4.6 Update Pasien
- **Method & URL**: `PUT http://localhost:8082/api/v1/patients/:id`
- **RBAC**: **`ADMIN`**, **`REGISTRATION`**
- **Request Body**:
```json
{
  "nik": "3201010101900001",
  "full_name": "Budi Santoso Updated",
  "birth_date": "1990-01-01",
  "gender": "L",
  "phone": "081234567801",
  "address": "Jl. Merdeka No. 99, Bogor"
}
```

### 4.7 Master Poli (`clinics`) & Dokter (`doctors`)
- **Buat Poli**: `POST http://localhost:8082/api/v1/clinics` — **RBAC: `ADMIN`**
```json
{
  "code": "POLI-MATA",
  "name": "Poli Mata",
  "description": "Pelayanan kesehatan mata"
}
```
- **List Poli**: `GET http://localhost:8082/api/v1/clinics?page=1&limit=10` — **RBAC: `ADMIN`**
- **Buat Dokter**: `POST http://localhost:8082/api/v1/doctors` — **RBAC: `ADMIN`**
```json
{
  "clinic_id": "33333333-3333-3333-3333-333333333301",
  "sip_number": "SIP-BGR-099",
  "full_name": "dr. Rina Wijaya",
  "specialization": "Dokter Umum"
}
```
- **List Dokter**: `GET http://localhost:8082/api/v1/doctors?page=1&limit=10&clinic_id=` — **RBAC: `ADMIN`**

### 4.8 Bulk Import Pasien CSV (Worker Pool Async)
- **Upload CSV**: `POST http://localhost:8082/api/v1/patients/import` (`multipart/form-data`, field `file` `.csv` maks 25 MB; kolom `nik,full_name,birth_date,gender,bpjs_number,phone,address`) — **RBAC: `ADMIN`, `REGISTRATION`** → `202 Accepted` (`job_id`).
- **Cek Status Job**: `GET http://localhost:8082/api/v1/patients/import/:job_id` — **RBAC: `ADMIN`, `REGISTRATION`** → `200 OK` (`total_rows`, `processed_rows`, `succeeded_rows`, `failed_rows`, `duration_ms`, `sample_errors`).
- **Notifikasi SSE**: Mengirim event `PATIENT_IMPORT_COMPLETED` / `PATIENT_IMPORT_FAILED` ke `notification-srv`.

---

## 5. Endpoints `medical-srv` (`http://localhost:8083`)

### 5.1 Health Check
- **Method & URL**: `GET http://localhost:8083/api/v1/health` *(Publik)*

### 5.2 Pendaftaran Kunjungan & Nomor Antrean Aman (`FOR UPDATE`)
- **Method & URL**: `POST http://localhost:8083/api/v1/visits`
- **RBAC**: **`ADMIN`**, **`REGISTRATION`**
- **Request Body**:
```json
{
  "patient_id": "55555555-5555-5555-5555-555555555501",
  "clinic_id": "33333333-3333-3333-3333-333333333301",
  "doctor_id": "44444444-4444-4444-4444-444444444401",
  "visit_date": "2026-12-17"
}
```
- **Status Code**: `201 Created`, `400 Bad Request` (dokter lintas poli), `401 Unauthorized`, `403 Forbidden`, `404 Not Found`, `409 Conflict` (double visit).

### 5.3 Pemeriksaan Awal / TTV (`REGISTERED` → `TTV_DONE`)
- **Method & URL**: `POST http://localhost:8083/api/v1/visits/:id/vital-signs`
- **RBAC**: **`NURSE`**
- **Request Body**:
```json
{
  "chief_complaint": "Demam 3 hari dan pusing",
  "systolic_bp": 120,
  "diastolic_bp": 80,
  "temperature_c": 38.2,
  "weight_kg": 65.5,
  "height_cm": 170.0
}
```
- **Aturan Rentang Klinis**: `systolic_bp` `40..300`, `diastolic_bp` `20..200`, `temperature_c` `30.0..45.0`, `weight_kg` `>0..500`, `height_cm` `>0..300`.

### 5.4 Pencatatan Diagnosis Dokter (`TTV_DONE` → `EXAMINED`)
- **Method & URL**: `POST http://localhost:8083/api/v1/visits/:id/diagnoses`
- **RBAC**: **`DOCTOR`**
- **Request Body**:
```json
{
  "doctor_id": "44444444-4444-4444-4444-444444444401",
  "anamnesis": "Demam naik turun sejak 3 hari lalu disertai nyeri kepala",
  "icd10_code": "R50.9",
  "diagnosis_notes": "Febris observasi",
  "action_plan": "Istirahat cukup dan terapi antipiretik"
}
```
- **Status Code**: `201 Created`, `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `422 Unprocessable Entity` (TTV belum dicatat).

### 5.5 Pembuatan Resep Obat (Wajib `EXAMINED`)
- **Method & URL**: `POST http://localhost:8083/api/v1/visits/:id/prescriptions`
- **RBAC**: **`DOCTOR`**
- **Request Body**:
```json
{
  "doctor_id": "44444444-4444-4444-4444-444444444401",
  "notes": "Minum sesudah makan",
  "items": [
    {
      "medicine_name": "Paracetamol",
      "dosage": "500mg",
      "frequency": "3x1",
      "quantity": 10,
      "instructions": "Bila demam"
    }
  ]
}
```
- **Aturan Validasi**: `items` minimal 1 item dan `quantity > 0`.

### 5.6 Penyerahan Obat / Dispense Resep (`EXAMINED` → `COMPLETED`)
- **Method & URL**: `POST http://localhost:8083/api/v1/visits/:id/prescriptions/dispense`
- **RBAC**: **`PHARMACIST`**
- **Status Code**: `200 OK` (status resep menjadi `DISPENSED` & kunjungan menjadi `COMPLETED`), `401 Unauthorized`, `403 Forbidden`, `404 Not Found`, `409 Conflict` (sudah diserahkan), `422 Unprocessable Entity` (belum `EXAMINED`).

### 5.7 Riwayat & Detail Kunjungan Lengkap
- **Method & URL**: `GET http://localhost:8083/api/v1/visits/:id`
- **RBAC**: **`ADMIN`**, **`REGISTRATION`**, **`NURSE`**, **`DOCTOR`**, **`PHARMACIST`**

### 5.8 Laporan Rekap & Resume Medis Kunjungan (PDF)
- **Rekap Kunjungan PDF**: `GET http://localhost:8083/api/v1/visits/report/pdf?date_from=2026-12-01&date_to=2026-12-31&clinic_id=&status=` → `200 OK` (`Content-Type: application/pdf`).
- **Resume Medis per Visit PDF**: `GET http://localhost:8083/api/v1/visits/:id/report/pdf` → `200 OK` (`Content-Type: application/pdf`).
- **RBAC**: **`ADMIN`**, **`REGISTRATION`**, **`NURSE`**, **`DOCTOR`**, **`PHARMACIST`**

---

## 6. Endpoints `notification-srv` (`http://localhost:8084`)

### 6.1 Health Check
- **Method & URL**: `GET http://localhost:8084/api/v1/health` *(Publik)*

### 6.2 Stream Notifikasi Real-Time (SSE)
- **Method & URL**: `GET http://localhost:8084/api/v1/notifications/stream`
- **Content-Type**: `text/event-stream`
- **RBAC**: **`ADMIN`**, **`REGISTRATION`**, **`NURSE`**, **`DOCTOR`**, **`PHARMACIST`**
- **Isolasi Tenant**: Hanya menerima event untuk `tenant_id` sesuai JWT / `X-Tenant-ID`.
- **Event Klinis Otomatis dari `medical-srv`**:
  - `QUEUE_CREATED` (saat `POST /api/v1/visits`)
  - `TTV_RECORDED` (saat `POST /api/v1/visits/:id/vital-signs`)
  - `DIAGNOSIS_CREATED` (saat `POST /api/v1/visits/:id/diagnoses`)
  - `PRESCRIPTION_ISSUED` (saat `POST /api/v1/visits/:id/prescriptions`)
  - `PRESCRIPTION_DISPENSED` (saat `POST /api/v1/visits/:id/prescriptions/dispense`)

### 6.3 Publish Notifikasi Manual (Testing / Admin)
- **Method & URL**: `POST http://localhost:8084/api/v1/notifications/publish`
- **RBAC**: **`ADMIN`**
- **Request Body**:
```json
{
  "event_type": "SYSTEM_ANNOUNCEMENT",
  "title": "Info Operasional",
  "message": "Loket pendaftaran tutup pukul 14:00",
  "payload": {
    "source": "swagger"
  }
}
```
- **Response (`202 Accepted`)**: Mengembalikan `event` yang di-broadcast beserta `delivered_clients`.

---

## 7. Kontrak gRPC Antar-Service

Seluruh komunikasi internal antar-service menggunakan **gRPC** dengan metadata wajib:
- `x-internal-service-key`: secret key internal (`INTERNAL_SERVICE_KEY`)
- `x-tenant-id`: UUID tenant
- `x-correlation-id`: ID pelacakan request

| Service | Port gRPC | RPC Method | Fungsi |
| :--- | :---: | :--- | :--- |
| **`auth-srv`** | `9081` | `authpb.AuthService/ValidateToken` | Validasi JWT & kecocokan `tenant_id` (`Unauthenticated` / `PermissionDenied`) |
| **`auth-srv`** | `9081` | `authpb.AuthService/RecordAuditLog` | Pencatatan audit log *append-only* ke `audit_logs` |
| **`master-srv`** | `9082` | `masterpb.MasterService/ValidateVisitRefs` | Verifikasi `patient_id`, `clinic_id`, dan relasi `doctor_id` ↔ `clinic_id` |
| **`notification-srv`** | `9084` | `notificationpb.NotificationService/PublishEvent` | Broadcast event klinis ke subscriber SSE pada tenant terkait |

---

## 8. Matriks Status Code

| HTTP Status | Kapan Dikembalikan |
| :--- | :--- |
| `200 OK` | `GET`, `POST /search`, `POST /validate-bpjs`, `PUT`, atau `POST /auth/login` berhasil |
| `201 Created` | Resource baru berhasil dibuat (`patients`, `clinics`, `doctors`, `visits`, `vital-signs`, `diagnoses`, `prescriptions`) |
| `400 Bad Request` | Validasi input gagal (NIK bukan 16 digit, `limit > 100`, dokter lintas poli, TTV di luar rentang, item resep kosong) |
| `401 Unauthorized` | Token JWT tidak ada/invalid/expired, atau login gagal (`"username atau password salah"`) |
| `403 Forbidden` | Role tidak memiliki izin (`API5:2023` BFLA), atau `X-Tenant-ID` berbeda dengan `tenant_id` di JWT (`API1:2023` BOLA) |
| `404 Not Found` | Data tidak ditemukan atau milik tenant lain |
| `409 Conflict` | Duplikasi data (`nik`, `code`, `sip_number`, double visit) |
| `422 Unprocessable Entity` | Transisi *state machine* tidak valid (misal input diagnosis sebelum TTV) |
