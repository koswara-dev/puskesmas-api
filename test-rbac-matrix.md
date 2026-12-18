# Matriks RBAC, Pengujian & Audit Trail — `puskesmas-api` (Hari ke-4)

**Program:** Bootcamp Golang Backend Developer – Sistem Informasi Pelayanan Puskesmas (SATUSEHAT)  
**Penyelenggara:** DIKA × JuaraCoding  
**Fokus:** Sprint 3 — Quality Assurance, JWT & RBAC, Testing, Race Detection, Logging & Audit Trail

---

## 1. Matriks RBAC 5 Role Pengguna (Mitigasi OWASP `API5:2023` BFLA)

| Fitur / Endpoint | `ADMIN` | `REGISTRATION` | `NURSE` | `DOCTOR` | `PHARMACIST` |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `POST /api/v1/auth/login` | ✅ | ✅ | ✅ | ✅ | ✅ |
| Kelola Master Poli & Dokter (`clinics`, `doctors`) | ✅ | ❌ | ❌ | ❌ | ❌ |
| Master Pasien (Create, Update, `POST /patients/search`) | ✅ | ✅ | 👁️ Read | 👁️ Read | ❌ |
| Pendaftaran Kunjungan & Antrean (`POST /visits`) | ✅ | ✅ | ❌ | ❌ | ❌ |
| Pemeriksaan Awal / TTV (`POST /visits/:id/vital-signs`) | ❌ | ❌ | ✅ | 👁️ Read | ❌ |
| Pemeriksaan Dokter & Diagnosis (`POST /visits/:id/diagnoses`) | ❌ | ❌ | ❌ | ✅ | ❌ |
| Pembuatan Resep (`POST /visits/:id/prescriptions`) | ❌ | ❌ | ❌ | ✅ | 👁️ Read |
| Penyerahan Obat / Update Status Resep | ❌ | ❌ | ❌ | ❌ | ✅ |
| Lihat Audit Log (`GET /api/v1/audit-logs`) | ✅ | ❌ | ❌ | ❌ | ❌ |

> **Catatan:** Request dengan role yang tidak berhak wajib ditolak dengan **`403 Forbidden`**, sedangkan request tanpa token / token invalid/expired wajib ditolak dengan **`401 Unauthorized`**.

---

## 2. Matriks 8 Skenario Pengujian (Positive & Negative Cases)

| No | Modul / Test Case | Skenario Positive | Skenario Negative (Wajib Diuji) |
| :---: | :--- | :--- | :--- |
| 1 | **Login** | Username & password valid → `200 OK` + JWT | Password salah / user tidak aktif → `401 Unauthorized` (pesan generik, tidak bocorkan mana yang salah) |
| 2 | **Patient** | Create & `POST /patients/search` NIK 16 digit → `200/201` | NIK 15 digit / huruf → `400`; NIK duplikat → `409`; `limit > 100` → `400` |
| 3 | **Registration** | Daftar kunjungan & generate antrean → `201 Created` | Pasien daftar 2x di poli & hari sama → `409`; dokter beda poli → `400` |
| 4 | **Examination (TTV)** | Input TTV valid pada visit `REGISTERED` → `201` | Suhu `65°C` / sistolik `-10` → `400`; visit sudah `EXAMINED` → `409` |
| 5 | **Diagnosis** | Input diagnosis pada visit `TTV_DONE` → `201` | Diagnosis saat visit masih `REGISTERED` → `409/422`; `icd10_code` kosong → `400` |
| 6 | **Prescription** | Input resep dengan ≥ 1 item (`quantity > 0`) → `201` | `items: []` kosong atau `quantity <= 0` → `400` |
| 7 | **Authorization (RBAC)** | Perawat akses TTV → `201`; Dokter akses Diagnosis → `201` | Perawat akses Diagnosis / Registration akses Audit Log → `403 Forbidden`; tanpa JWT → `401` |
| 8 | **Concurrency** | 10 goroutine mendaftar paralel ke poli sama → 10 nomor unik | Uji dengan `go test -race ./...` → **0 data race** |
| 9 | **Multi-Tenant Isolation** | User Tenant A akses data Tenant A sesuai JWT `tenant_id` → `200` | User Tenant A kirim header `X-Tenant-ID` milik Tenant B → `403 Forbidden` (anti cross-tenant `API1:2023` BOLA) |

---

## 3. Skema Tabel `audit_logs` & Aturan Sensitive Data Masking

```sql
CREATE TABLE IF NOT EXISTS audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    correlation_id VARCHAR(64) NOT NULL,
    actor_id UUID,
    actor_role VARCHAR(30),
    action VARCHAR(50) NOT NULL,       -- LOGIN, CREATE_PATIENT, UPDATE_PATIENT, CREATE_VISIT, CREATE_DIAGNOSIS, CREATE_PRESCRIPTION
    entity_type VARCHAR(50) NOT NULL,  -- users, patients, visits, diagnoses, prescriptions
    entity_id VARCHAR(64),
    ip_address VARCHAR(45),
    metadata JSONB,                    -- Hanya ringkasan non-sensitif (NIK dimasking: 3201********0001)
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_actor ON audit_logs (actor_id, created_at DESC);
CREATE INDEX idx_audit_logs_corr ON audit_logs (correlation_id);
```

**Aturan Masking Data Sensitif (Log & Audit Trail):**
- **Password & JWT Token:** **Dilarang keras** dicatat di log maupun `audit_logs` (termasuk di header log).
- **NIK:** Wajib di-masking, misal `3201010101900001` → `3201********0001`.
- **Data Medis Sensitif:** Catat ID entitas & status aksi (`diagnosis_id`, `action: CREATE_DIAGNOSIS`), hindari menyalin teks anamnesis/catatan klinis lengkap ke log aplikasi.
