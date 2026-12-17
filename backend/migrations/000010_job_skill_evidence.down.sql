ALTER TABLE unmapped_skills DROP COLUMN IF EXISTS evidence, DROP COLUMN IF EXISTS requirement_type;
ALTER TABLE job_skills DROP COLUMN IF EXISTS evidence;
