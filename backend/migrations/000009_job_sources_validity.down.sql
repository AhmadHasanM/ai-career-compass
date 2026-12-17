DROP INDEX IF EXISTS idx_job_postings_listing;
DROP INDEX IF EXISTS uq_job_postings_external;
DROP INDEX IF EXISTS uq_job_postings_canonical_private;
DROP INDEX IF EXISTS uq_job_postings_canonical_public;

-- Lowongan pribadi tidak punya tempat di skema lama.
DELETE FROM job_postings WHERE visibility = 'private';

ALTER TABLE job_postings
    DROP CONSTRAINT IF EXISTS chk_job_postings_private_owner,
    DROP COLUMN IF EXISTS expires_at,
    DROP COLUMN IF EXISTS verify_fail_count,
    DROP COLUMN IF EXISTS last_verified_at,
    DROP COLUMN IF EXISTS listing_status,
    DROP COLUMN IF EXISTS text_completeness,
    DROP COLUMN IF EXISTS external_id,
    DROP COLUMN IF EXISTS canonical_url,
    DROP COLUMN IF EXISTS submitted_by_session_id,
    DROP COLUMN IF EXISTS visibility,
    DROP COLUMN IF EXISTS origin;

CREATE UNIQUE INDEX uq_job_postings_source_url ON job_postings (source_url) WHERE source_url IS NOT NULL;
