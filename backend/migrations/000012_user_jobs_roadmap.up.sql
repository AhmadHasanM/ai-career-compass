-- Fase 2 Sprint 10: lowongan dari link user, roadmap per lowongan.

-- Domain yang halamannya tidak dibuka server (ketentuan layanan melarang pengambilan otomatis).
-- Subdomain ikut tercakup: "jobstreet.com" juga berlaku untuk "id.jobstreet.com".
CREATE TABLE blocked_fetch_domains (
    domain     TEXT PRIMARY KEY CHECK (domain = lower(domain) AND domain NOT LIKE 'www.%'),
    reason     TEXT NOT NULL DEFAULT 'tos',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO blocked_fetch_domains (domain) VALUES
    ('linkedin.com'), ('jobstreet.com'), ('jobstreet.co.id'), ('glints.com'), ('glints.id'),
    ('kalibrr.com'), ('kalibrr.id'), ('indeed.com'), ('jooble.org');

-- Batas lowongan baru per sesi per hari dihitung dari indeks ini.
CREATE INDEX idx_job_postings_submitted ON job_postings (submitted_by_session_id, created_at)
    WHERE submitted_by_session_id IS NOT NULL;

-- Roadmap bisa untuk pasar (job_id NULL) atau untuk satu lowongan. Versi dihitung per (profil, role, lowongan).
ALTER TABLE roadmaps ADD COLUMN job_id UUID REFERENCES job_postings (id) ON DELETE CASCADE;
ALTER TABLE roadmaps DROP CONSTRAINT roadmaps_profile_id_role_id_version_key;
ALTER TABLE roadmaps ADD CONSTRAINT uq_roadmaps_version
    UNIQUE NULLS NOT DISTINCT (profile_id, role_id, job_id, version);
CREATE INDEX idx_roadmaps_job ON roadmaps (profile_id, job_id) WHERE job_id IS NOT NULL;
