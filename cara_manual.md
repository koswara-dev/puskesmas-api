Berikut perintah migrasi database (port `5434`, user `user_kemenkes`, database `puskesmas`) dan `go run` untuk ketiga service:

---

### 1. Perintah Migrasi SQL (`migrations/`)

Jika menggunakan `psql` lokal:

```powershell
$env:PGPASSWORD="p4ssw0rd"
psql -h localhost -p 5434 -U user_kemenkes -d puskesmas -f migrations/001_init_master.sql
psql -h localhost -p 5434 -U user_kemenkes -d puskesmas -f migrations/002_seed_master.sql
psql -h localhost -p 5434 -U user_kemenkes -d puskesmas -f migrations/003_init_visit_medical.sql
psql -h localhost -p 5434 -U user_kemenkes -d puskesmas -f migrations/004_init_audit_logs.sql
```

Atau jika PostgreSQL `5434` berjalan di container Docker (ganti `<nama_container>` dengan nama container Anda):

```powershell
Get-Content migrations/001_init_master.sql | docker exec -i <nama_container> psql -U user_kemenkes -d puskesmas
Get-Content migrations/002_seed_master.sql | docker exec -i <nama_container> psql -U user_kemenkes -d puskesmas
Get-Content migrations/003_init_visit_medical.sql | docker exec -i <nama_container> psql -U user_kemenkes -d puskesmas
Get-Content migrations/004_init_audit_logs.sql | docker exec -i <nama_container> psql -U user_kemenkes -d puskesmas
```

> **Catatan**: Jika tabel `users` sebelumnya sudah berisi hash placeholder lama, `ON CONFLICT DO NOTHING` pada `002_seed_master.sql` tidak akan menimpa baris lama. Untuk memperbarui password user lama menjadi `Password123!`, jalankan:
>
> ```sql
> UPDATE users SET password_hash = '$2a$10$q2kj7YCeTtV2wmHUDLp5Q.ryDhactY6UGsCMVrWMVcPWo0gBjWgS6';
> ```

---

### 2. Command `go run` Setiap Service (3 Terminal PowerShell Terpisah)

Jalankan dari root `d:\JuaraCoding\bootcamp\golang-practice\puskesmas-api` (ketiganya otomatis membaca [.env](file:///d:/JuaraCoding/bootcamp/golang-practice/puskesmas-api/.env) dengan `DB_PORT=5434`):

**Terminal 1 — `auth-srv` (HTTP `8081`, gRPC `9081`):**

```powershell
cd auth-srv; go run ./cmd/api
```

**Terminal 2 — `master-srv` (HTTP `8082`, gRPC `9082`):**

```powershell
cd master-srv; go run ./cmd/api
```

**Terminal 3 — `medical-srv` (HTTP `8083`):**

```powershell
cd medical-srv; go run ./cmd/api
```
