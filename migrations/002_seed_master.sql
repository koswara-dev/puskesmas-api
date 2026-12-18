-- Seed 2 sample Puskesmas tenants
INSERT INTO tenants (id, code, name, address, is_active)
VALUES
    ('11111111-1111-1111-1111-111111111101', 'PKM-BGR-01', 'Puskesmas Bogor Tengah', 'Jl. Merdeka No. 10, Bogor', TRUE),
    ('11111111-1111-1111-1111-111111111102', 'PKM-DPK-01', 'Puskesmas Depok Jaya', 'Jl. Margonda Raya No. 25, Depok', TRUE)
ON CONFLICT DO NOTHING;

-- Seed 6 sample staff users (password: Password123!) covering all 5 RBAC roles
INSERT INTO users (id, tenant_id, username, email, password_hash, role, is_active)
VALUES
    ('22222222-2222-2222-2222-222222222201', '11111111-1111-1111-1111-111111111101', 'admin_bgr', 'admin@pkm-bogor.id', '$2a$10$q2kj7YCeTtV2wmHUDLp5Q.ryDhactY6UGsCMVrWMVcPWo0gBjWgS6', 'ADMIN', TRUE),
    ('22222222-2222-2222-2222-222222222202', '11111111-1111-1111-1111-111111111101', 'reg_bgr', 'registrasi@pkm-bogor.id', '$2a$10$q2kj7YCeTtV2wmHUDLp5Q.ryDhactY6UGsCMVrWMVcPWo0gBjWgS6', 'REGISTRATION', TRUE),
    ('22222222-2222-2222-2222-222222222203', '11111111-1111-1111-1111-111111111102', 'doc_dpk', 'dokter@pkm-depok.id', '$2a$10$q2kj7YCeTtV2wmHUDLp5Q.ryDhactY6UGsCMVrWMVcPWo0gBjWgS6', 'DOCTOR', TRUE),
    ('22222222-2222-2222-2222-222222222204', '11111111-1111-1111-1111-111111111101', 'nurse_bgr', 'perawat@pkm-bogor.id', '$2a$10$q2kj7YCeTtV2wmHUDLp5Q.ryDhactY6UGsCMVrWMVcPWo0gBjWgS6', 'NURSE', TRUE),
    ('22222222-2222-2222-2222-222222222205', '11111111-1111-1111-1111-111111111101', 'doc_bgr', 'dokter@pkm-bogor.id', '$2a$10$q2kj7YCeTtV2wmHUDLp5Q.ryDhactY6UGsCMVrWMVcPWo0gBjWgS6', 'DOCTOR', TRUE),
    ('22222222-2222-2222-2222-222222222206', '11111111-1111-1111-1111-111111111101', 'pharm_bgr', 'farmasi@pkm-bogor.id', '$2a$10$q2kj7YCeTtV2wmHUDLp5Q.ryDhactY6UGsCMVrWMVcPWo0gBjWgS6', 'PHARMACIST', TRUE)
ON CONFLICT DO NOTHING;

-- Seed 4 sample clinics
INSERT INTO clinics (id, tenant_id, code, name, description, is_active)
VALUES
    ('33333333-3333-3333-3333-333333333301', '11111111-1111-1111-1111-111111111101', 'POLI-UMUM', 'Poli Umum', 'Pelayanan pemeriksaan kesehatan umum rawat jalan', TRUE),
    ('33333333-3333-3333-3333-333333333302', '11111111-1111-1111-1111-111111111101', 'POLI-GIGI', 'Poli Gigi', 'Pelayanan kesehatan gigi dan mulut', TRUE),
    ('33333333-3333-3333-3333-333333333303', '11111111-1111-1111-1111-111111111101', 'POLI-KIA', 'Poli KIA', 'Pelayanan Kesehatan Ibu dan Anak', TRUE),
    ('33333333-3333-3333-3333-333333333304', '11111111-1111-1111-1111-111111111102', 'POLI-UMUM', 'Poli Umum', 'Pelayanan pemeriksaan kesehatan umum Depok Jaya', TRUE)
ON CONFLICT DO NOTHING;

-- Seed 3 sample doctors
INSERT INTO doctors (id, tenant_id, clinic_id, sip_number, full_name, specialization, is_active)
VALUES
    ('44444444-4444-4444-4444-444444444401', '11111111-1111-1111-1111-111111111101', '33333333-3333-3333-3333-333333333301', 'SIP-BGR-001', 'dr. Ahmad Fauzi', 'Dokter Umum', TRUE),
    ('44444444-4444-4444-4444-444444444402', '11111111-1111-1111-1111-111111111101', '33333333-3333-3333-3333-333333333302', 'SIP-BGR-002', 'drg. Ratna Sari', 'Dokter Gigi', TRUE),
    ('44444444-4444-4444-4444-444444444403', '11111111-1111-1111-1111-111111111102', '33333333-3333-3333-3333-333333333304', 'SIP-DPK-001', 'dr. Hendra Wijaya', 'Dokter Umum', TRUE)
ON CONFLICT DO NOTHING;

-- Seed 5 sample patients
INSERT INTO patients (id, tenant_id, nik, full_name, birth_date, gender, phone, address)
VALUES
    ('55555555-5555-5555-5555-555555555501', '11111111-1111-1111-1111-111111111101', '3201010101900001', 'Budi Santoso', '1990-01-01', 'L', '081234567801', 'Jl. Merdeka No. 10, Bogor'),
    ('55555555-5555-5555-5555-555555555502', '11111111-1111-1111-1111-111111111101', '3201010202950002', 'Siti Aminah', '1995-02-02', 'P', '081234567802', 'Jl. Sudirman No. 25, Bogor'),
    ('55555555-5555-5555-5555-555555555503', '11111111-1111-1111-1111-111111111101', '3201010404910004', 'Dewi Lestari', '1991-04-04', 'P', '081234567803', 'Jl. Pajajaran No. 12, Bogor'),
    ('55555555-5555-5555-5555-555555555504', '11111111-1111-1111-1111-111111111102', '3201010303880003', 'Andi Wijaya', '1988-03-03', 'L', '081234567804', 'Jl. Diponegoro No. 5, Depok'),
    ('55555555-5555-5555-5555-555555555505', '11111111-1111-1111-1111-111111111102', '3201011402920014', 'Rina Marlina', '1992-02-14', 'P', '081234567805', 'Jl. Margonda No. 18, Depok')
ON CONFLICT DO NOTHING;
