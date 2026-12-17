DELETE FROM roadmaps WHERE job_id IS NOT NULL;
DROP INDEX IF EXISTS idx_roadmaps_job;
ALTER TABLE roadmaps DROP CONSTRAINT uq_roadmaps_version;
ALTER TABLE roadmaps DROP COLUMN job_id;
ALTER TABLE roadmaps ADD CONSTRAINT roadmaps_profile_id_role_id_version_key UNIQUE (profile_id, role_id, version);

DROP INDEX IF EXISTS idx_job_postings_submitted;
DROP TABLE blocked_fetch_domains;
