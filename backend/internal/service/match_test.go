package service

import (
	"testing"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/model"
)

func TestExpectedLevel(t *testing.T) {
	cases := map[string]string{"intern": "beginner", "junior": "beginner", "mid": "intermediate",
		"senior": "advanced", "lead": "advanced"}
	for lvl, want := range cases {
		if got := ExpectedLevel(&lvl); got != want {
			t.Errorf("ExpectedLevel(%s) = %s, ingin %s", lvl, got, want)
		}
	}
	if got := ExpectedLevel(nil); got != "intermediate" {
		t.Errorf("ExpectedLevel(nil) = %s", got)
	}
}

func TestMatch(t *testing.T) {
	skills := []model.JobSkillRef{
		{SkillID: 1, RequirementType: "required"},  // advanced -> cocok
		{SkillID: 2, RequirementType: "required"},  // beginner < intermediate -> perlu ditingkatkan
		{SkillID: 3, RequirementType: "required"},  // tidak dimiliki
		{SkillID: 4, RequirementType: "preferred"}, // beginner, opsional -> cocok
		{SkillID: 5, RequirementType: "preferred"}, // tidak dimiliki
	}
	user := map[int]string{1: "advanced", 2: "beginner", 4: "beginner"}
	res := Match(skills, user, ptr("mid"))

	// (2 + 1 + 0 + 1 + 0) / (2+2+2+1+1) = 4/8 = 50
	if res.Score == nil || *res.Score != 50 {
		t.Fatalf("score = %v, ingin 50", res.Score)
	}
	if res.MissingRequired != 1 {
		t.Errorf("missing required = %d, ingin 1", res.MissingRequired)
	}
	want := map[int]string{1: model.SkillMatch, 2: model.SkillUpgrade, 3: model.SkillMissing, 4: model.SkillMatch, 5: model.SkillMissing}
	for id, st := range want {
		if res.Status[id] != st {
			t.Errorf("status skill %d = %s, ingin %s", id, res.Status[id], st)
		}
	}

	// Lowongan junior: beginner sudah cukup untuk skill wajib.
	if res := Match(skills[:2], user, ptr("junior")); *res.Score != 100 {
		t.Errorf("junior score = %v, ingin 100", *res.Score)
	}
	// Senior: intermediate belum cukup.
	if st := SkillStatus("required", ExpectedLevel(ptr("senior")), "intermediate", true); st != model.SkillUpgrade {
		t.Errorf("senior intermediate = %s, ingin upgrade", st)
	}
	if res := Match(nil, user, nil); res.Score != nil {
		t.Errorf("tanpa skill score = %v, ingin nil", *res.Score)
	}
}
