package service

import (
	"math"
	"sort"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/model"
)

var proficiencyRank = map[string]int{"beginner": 1, "intermediate": 2, "advanced": 3}

// ExpectedLevel: level minimal skill wajib menurut level lowongan (PRD 6.5).
func ExpectedLevel(jobLevel *string) string {
	if jobLevel == nil {
		return "intermediate"
	}
	switch *jobLevel {
	case "intern", "junior":
		return "beginner"
	case "senior", "lead":
		return "advanced"
	default:
		return "intermediate"
	}
}

// SkillStatus menilai satu skill. Skill opsional cukup dimiliki di level apa pun.
func SkillStatus(requirement, expected, userLevel string, has bool) string {
	switch {
	case !has:
		return model.SkillMissing
	case requirement != "required":
		return model.SkillMatch
	case proficiencyRank[userLevel] >= proficiencyRank[expected]:
		return model.SkillMatch
	default:
		return model.SkillUpgrade
	}
}

// MatchResult: hasil pencocokan profil dengan satu lowongan.
type MatchResult struct {
	// Score 0–100; nil jika lowongan tidak punya skill.
	Score           *float64
	MissingRequired int
	Status          map[int]string
}

// Match menghitung skor kecocokan: wajib berbobot 2, opsional 1; cocok bernilai 1, perlu ditingkatkan 0,5,
// belum dikuasai 0. Skor = Σ(nilai × bobot) / Σ bobot × 100. Fungsi ini dipakai daftar dan detail lowongan.
func Match(skills []model.JobSkillRef, userLevels map[int]string, jobLevel *string) MatchResult {
	expected := ExpectedLevel(jobLevel)
	res := MatchResult{Status: make(map[int]string, len(skills))}
	var got, total float64
	for _, s := range skills {
		lvl, has := userLevels[s.SkillID]
		st := SkillStatus(s.RequirementType, expected, lvl, has)
		res.Status[s.SkillID] = st
		weight := 1.0
		if s.RequirementType == "required" {
			weight = 2
			if st == model.SkillMissing {
				res.MissingRequired++
			}
		}
		total += weight
		switch st {
		case model.SkillMatch:
			got += weight
		case model.SkillUpgrade:
			got += weight / 2
		}
	}
	if total > 0 {
		score := math.Round(got/total*1000) / 10
		res.Score = &score
	}
	return res
}

// SortSkillsForDisplay: wajib dulu, lalu permintaan pasar tertinggi, lalu nama.
func SortSkillsForDisplay(skills []model.JobSkillRef, demand map[int]float64) {
	sort.SliceStable(skills, func(i, j int) bool {
		a, b := skills[i], skills[j]
		if (a.RequirementType == "required") != (b.RequirementType == "required") {
			return a.RequirementType == "required"
		}
		if demand[a.SkillID] != demand[b.SkillID] {
			return demand[a.SkillID] > demand[b.SkillID]
		}
		return a.Name < b.Name
	})
}
