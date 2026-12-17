package model

import (
	"time"

	"github.com/google/uuid"
)

// ExtractionStatuses: nilai job_postings.extraction_status.
var ExtractionStatuses = []string{"pending", "done", "review", "failed"}

// AdminJobSummary: satu baris di daftar lowongan halaman admin.
type AdminJobSummary struct {
	ID               uuid.UUID `json:"id"`
	Title            string    `json:"title"`
	Company          *string   `json:"company"`
	SourceName       string    `json:"source_name"`
	SourceURL        *string   `json:"source_url"`
	Origin           string    `json:"origin"`
	Visibility       string    `json:"visibility"`
	TextCompleteness string    `json:"text_completeness"`
	ExtractionStatus string    `json:"extraction_status"`
	ExtractionError  *string   `json:"extraction_error"`
	Role             *string   `json:"role"`
	SkillCount       int       `json:"skill_count"`
	UnmappedCount    int       `json:"unmapped_count"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type AdminJobList struct {
	Items []AdminJobSummary `json:"items"`
	Total int               `json:"total"`
	// Counts: jumlah lowongan per extraction_status (semua status, tanpa filter).
	Counts map[string]int `json:"counts"`
	// RealJobs: lowongan pasar (publik, teks lengkap, ekstraksi selesai) menuju target PRD.
	MarketJobs int `json:"market_jobs"`
	Target     int `json:"target"`
}

type JobSkill struct {
	SkillID         int     `json:"skill_id"`
	Name            string  `json:"name"`
	Slug            string  `json:"slug"`
	Category        string  `json:"category"`
	RequirementType string  `json:"requirement_type"`
	Evidence        *string `json:"evidence"`
}

type UnmappedSkill struct {
	ID              uuid.UUID `json:"id"`
	RawName         string    `json:"raw_name"`
	Status          string    `json:"status"`
	RequirementType *string   `json:"requirement_type"`
	Evidence        *string   `json:"evidence"`
	MappedSkillID   *int      `json:"mapped_skill_id"`
}

// AdminJobDetail: lowongan lengkap untuk direview admin.
type AdminJobDetail struct {
	AdminJobSummary
	Level         *string         `json:"level"`
	Location      *string         `json:"location"`
	WorkType      *string         `json:"work_type"`
	PostedDate    *time.Time      `json:"posted_date"`
	CollectedAt   time.Time       `json:"collected_at"`
	RawText       string          `json:"raw_text"`
	Skills        []JobSkill      `json:"skills"`
	Unmapped      []UnmappedSkill `json:"unmapped"`
	ListingStatus string          `json:"listing_status"`
}

// UnmappedGroup: skill tak terpetakan yang dikelompokkan per nama (huruf kecil) di semua lowongan.
type UnmappedGroup struct {
	RawName        string  `json:"raw_name"`
	JobCount       int     `json:"job_count"`
	RequiredCount  int     `json:"required_count"`
	SampleEvidence *string `json:"sample_evidence"`
}

type ResolveUnmappedResult struct {
	RawName     string `json:"raw_name"`
	Action      string `json:"action"`
	JobsUpdated int    `json:"jobs_updated"`
	AliasAdded  bool   `json:"alias_added"`
	// JobsDone: lowongan review yang menjadi done karena kini punya skill terpetakan.
	JobsDone int `json:"jobs_done"`
}
