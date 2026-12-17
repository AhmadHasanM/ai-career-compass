-- Asal, visibilitas, dan validitas lowongan (PRD Fase 2, bagian 6.1 dan 6.9).
--   origin            : admin (import manual/CLI), user (link yang ditempel user), jooble (connector)
--   visibility        : private = lowongan milik satu sesi; tidak tampil publik dan tidak masuk statistik
--   canonical_url     : source_url tanpa parameter tracking, dipakai untuk deduplikasi
--   text_completeness : snippet = hanya cuplikan (misal dari Jooble); tidak diproses sampai dilengkapi
--   listing_status    : expired = link mati atau melewati expires_at; disembunyikan dari menu lowongan
ALTER TABLE job_postings
    ADD COLUMN origin TEXT NOT NULL DEFAULT 'admin'
        CHECK (origin IN ('admin', 'user', 'jooble')),
    ADD COLUMN visibility TEXT NOT NULL DEFAULT 'public'
        CHECK (visibility IN ('public', 'private')),
    ADD COLUMN submitted_by_session_id UUID REFERENCES user_sessions (id) ON DELETE CASCADE,
    ADD COLUMN canonical_url TEXT,
    ADD COLUMN external_id TEXT,
    ADD COLUMN text_completeness TEXT NOT NULL DEFAULT 'full'
        CHECK (text_completeness IN ('full', 'snippet')),
    ADD COLUMN listing_status TEXT NOT NULL DEFAULT 'active'
        CHECK (listing_status IN ('active', 'expired')),
    ADD COLUMN last_verified_at TIMESTAMPTZ,
    ADD COLUMN verify_fail_count SMALLINT NOT NULL DEFAULT 0,
    ADD COLUMN expires_at DATE,
    ADD CONSTRAINT chk_job_postings_private_owner
        CHECK (visibility = 'public' OR submitted_by_session_id IS NOT NULL);

UPDATE job_postings SET canonical_url = split_part(source_url, '#', 1) WHERE source_url IS NOT NULL;

-- Lowongan pribadi dua user bisa berasal dari URL yang sama, jadi keunikan URL dipisah per visibilitas.
DROP INDEX uq_job_postings_source_url;
CREATE UNIQUE INDEX uq_job_postings_canonical_public ON job_postings (canonical_url)
    WHERE visibility = 'public' AND canonical_url IS NOT NULL;
CREATE UNIQUE INDEX uq_job_postings_canonical_private ON job_postings (submitted_by_session_id, canonical_url)
    WHERE visibility = 'private' AND canonical_url IS NOT NULL;
CREATE UNIQUE INDEX uq_job_postings_external ON job_postings (origin, external_id)
    WHERE external_id IS NOT NULL;
CREATE INDEX idx_job_postings_listing ON job_postings (visibility, listing_status, extraction_status);
