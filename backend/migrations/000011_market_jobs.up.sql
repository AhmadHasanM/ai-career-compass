-- Lowongan yang boleh masuk statistik pasar: ekstraksi selesai, publik, dan teks lengkap.
-- Lowongan expired tetap dihitung sebagai data historis (PRD Fase 2, F-VD-3).
CREATE VIEW market_job_postings AS
SELECT * FROM job_postings
WHERE extraction_status = 'done' AND visibility = 'public' AND text_completeness = 'full';

DROP MATERIALIZED VIEW skill_demand;

CREATE MATERIALIZED VIEW skill_demand AS
WITH role_totals AS (
    SELECT role_id, COUNT(*) AS total_jobs
    FROM market_job_postings
    WHERE role_id IS NOT NULL
    GROUP BY role_id
)
SELECT
    jp.role_id,
    js.skill_id,
    COUNT(*)                                                    AS job_count,
    COUNT(*) FILTER (WHERE js.requirement_type = 'required')    AS required_count,
    rt.total_jobs,
    ROUND(100.0 * COUNT(*) / rt.total_jobs, 2)                  AS demand_pct,
    ROUND(100.0 * COUNT(*) FILTER (WHERE js.requirement_type = 'required') / rt.total_jobs, 2) AS required_pct
FROM job_skills js
JOIN market_job_postings jp ON jp.id = js.job_id
JOIN role_totals rt ON rt.role_id = jp.role_id
GROUP BY jp.role_id, js.skill_id, rt.total_jobs;

CREATE UNIQUE INDEX uq_skill_demand_role_skill ON skill_demand (role_id, skill_id);
CREATE INDEX idx_skill_demand_role_pct ON skill_demand (role_id, demand_pct DESC);
