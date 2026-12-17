package model

import (
	"time"

	"github.com/google/uuid"
)

// Status skill user terhadap satu lowongan (PRD 6.5).
const (
	SkillMatch   = "match"   // punya skill dengan level minimal sesuai harapan
	SkillUpgrade = "upgrade" // punya skill, levelnya di bawah harapan
	SkillMissing = "missing" // belum punya skill
)

// JobSkillRef: satu skill yang diminta lowongan.
type JobSkillRef struct {
	SkillID         int     `json:"skill_id"`
	Name            string  `json:"name"`
	Slug            string  `json:"slug"`
	Category        string  `json:"category"`
	RequirementType string  `json:"requirement_type"`
	Evidence        *string `json:"evidence,omitempty"`
}

// JobCardSkill: chip skill di kartu lowongan. Status kosong jika pengguna belum punya profil.
type JobCardSkill struct {
	SkillID         int    `json:"skill_id"`
	Name            string `json:"name"`
	RequirementType string `json:"requirement_type"`
	Status          string `json:"status,omitempty"`
}

// JobSummary: field lowongan yang tampil di daftar dan detail.
type JobSummary struct {
	ID               uuid.UUID  `json:"id"`
	Title            string     `json:"title"`
	Company          *string    `json:"company"`
	Location         *string    `json:"location"`
	Level            *string    `json:"level"`
	WorkType         *string    `json:"work_type"`
	SourceName       string     `json:"source_name"`
	SourceURL        *string    `json:"source_url"`
	PostedDate       *time.Time `json:"posted_date"`
	CollectedAt      time.Time  `json:"collected_at"`
	Origin           string     `json:"origin"`
	Visibility       string     `json:"visibility"`
	TextCompleteness string     `json:"text_completeness"`
	ListingStatus    string     `json:"listing_status"`
	ExtractionStatus string     `json:"extraction_status"`
	Role             *Role      `json:"role"`
	LastVerifiedAt   *time.Time `json:"last_verified_at"`
}

type JobListItem struct {
	JobSummary
	SkillCount int `json:"skill_count"`
	// MatchScore 0–100; nil jika pengguna belum punya profil atau lowongan belum punya skill.
	MatchScore *float64 `json:"match_score"`
	// MissingRequired: skill wajib yang belum dikuasai; nil tanpa profil.
	MissingRequired *int           `json:"missing_required"`
	TopSkills       []JobCardSkill `json:"top_skills"`
}

type JobList struct {
	Items      []JobListItem `json:"items"`
	Total      int           `json:"total"`
	Limit      int           `json:"limit"`
	Offset     int           `json:"offset"`
	Sort       string        `json:"sort"`
	HasProfile bool          `json:"has_profile"`
}

// JobFilter: parameter GET /api/jobs setelah divalidasi.
type JobFilter struct {
	Q          string
	Location   string
	WorkType   *string
	Level      *string
	SkillSlug  string
	SourceName string
}

// JobDetailSkill: skill lowongan beserta kutipan bukti dan permintaannya di pasar.
type JobDetailSkill struct {
	JobSkillRef
	DemandPct *float64 `json:"demand_pct"`
}

type JobDetail struct {
	JobSummary
	RawText         string           `json:"raw_text"`
	ExtractionError *string          `json:"extraction_error"`
	Skills          []JobDetailSkill `json:"skills"`
	// IsMine: lowongan ditambahkan oleh sesi ini (lewat tempel link).
	IsMine bool         `json:"is_mine"`
	Market MarketSample `json:"market"`
}

type SimilarJob struct {
	ID           uuid.UUID `json:"id"`
	Title        string    `json:"title"`
	Company      *string   `json:"company"`
	Location     *string   `json:"location"`
	Level        *string   `json:"level"`
	SharedSkills int       `json:"shared_skills"`
	Similarity   float64   `json:"similarity"`
}

// JobGapSkill: status satu skill lowongan terhadap profil pengguna.
type JobGapSkill struct {
	JobDetailSkill
	Status        string  `json:"status"`
	ExpectedLevel *string `json:"expected_level"` // nil untuk skill opsional (level apa pun cukup)
	UserLevel     *string `json:"user_level"`
}

type JobGap struct {
	JobID         uuid.UUID `json:"job_id"`
	JobLevel      *string   `json:"job_level"`
	ExpectedLevel string    `json:"expected_level"`
	MatchScore    float64   `json:"match_score"`
	// NotAIRole: ekstraksi menilai lowongan ini bukan role AI/ML (F-UL-4); gap tetap dihitung.
	NotAIRole bool          `json:"not_ai_role"`
	Market    MarketSample  `json:"market"`
	Skills    []JobGapSkill `json:"skills"`
	Counts    struct {
		Match   int `json:"match"`
		Upgrade int `json:"upgrade"`
		Missing int `json:"missing"`
	} `json:"counts"`
}

// --- tempel link (PRD 6.6) ---

// LinkPreview: hasil POST /api/jobs/from-link/preview.
type LinkPreview struct {
	URL          string `json:"url"`
	CanonicalURL string `json:"canonical_url"`
	SourceName   string `json:"source_name"`
	// Mode: "existing" (lowongan sudah ada), "fetched" (teks diambil server), "paste" (user menempel teks).
	Mode          string     `json:"mode"`
	ExistingJobID *uuid.UUID `json:"existing_job_id,omitempty"`
	// Reason untuk mode paste: "blocked" (domain tidak dibuka server) atau "fetch_failed".
	Reason   string  `json:"reason,omitempty"`
	Message  string  `json:"message,omitempty"`
	Title    *string `json:"title,omitempty"`
	Company  *string `json:"company,omitempty"`
	Location *string `json:"location,omitempty"`
	RawText  *string `json:"raw_text,omitempty"`
}

// FetchedPage: teks lowongan dari halaman yang diambil ai-service.
type FetchedPage struct {
	FinalURL string  `json:"final_url"`
	Title    *string `json:"title"`
	Company  *string `json:"company"`
	Location *string `json:"location"`
	Text     string  `json:"text"`
}

type LinkJobResult struct {
	JobID            uuid.UUID `json:"job_id"`
	Existing         bool      `json:"existing"`
	ProcessingQueued bool      `json:"processing_queued"`
}

type JobStatus struct {
	JobID            uuid.UUID `json:"job_id"`
	ExtractionStatus string    `json:"extraction_status"`
	ExtractionError  *string   `json:"extraction_error"`
	Role             *Role     `json:"role"`
	SkillCount       int       `json:"skill_count"`
}

// RoadmapRef: satu roadmap di pemilih halaman roadmap.
type RoadmapRef struct {
	ID          uuid.UUID  `json:"id"`
	JobID       *uuid.UUID `json:"job_id"`
	JobTitle    *string    `json:"job_title"`
	JobCompany  *string    `json:"job_company"`
	Role        Role       `json:"role"`
	Version     int        `json:"version"`
	GeneratedAt time.Time  `json:"generated_at"`
}

// NodeStatusUpdate: hasil PATCH status node roadmap.
type NodeStatusUpdate struct {
	NodeID     uuid.UUID `json:"node_id"`
	Status     string    `json:"status"`
	SkillID    int       `json:"skill_id"`
	SkillAdded bool      `json:"skill_added"` // skill baru masuk profil (level beginner)
}
