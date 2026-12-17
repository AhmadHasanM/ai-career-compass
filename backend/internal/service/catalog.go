package service

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/model"
	"github.com/ahmadhasan/ai-career-compass/backend/internal/repository"
)

const (
	catalogDefaultLimit = 20
	catalogMaxLimit     = 50
	cardSkills          = 3
	similarJobs         = 5
	maxQueryChars       = 200
)

// Urutan daftar lowongan (F-JL-4).
const (
	SortMatch  = "match"  // skor kecocokan tertinggi (butuh profil)
	SortNewest = "newest" // tanggal posting terbaru
	SortGaps   = "gaps"   // paling sedikit skill wajib yang belum dikuasai (butuh profil)
)

// CatalogService: menu lowongan, detail, dan analisis gap per lowongan untuk pengguna.
type CatalogService struct {
	catalog  *repository.CatalogRepository
	insights *repository.InsightsRepository
	profiles *repository.ProfileRepository
}

func NewCatalogService(catalog *repository.CatalogRepository, insights *repository.InsightsRepository,
	profiles *repository.ProfileRepository) *CatalogService {
	return &CatalogService{catalog: catalog, insights: insights, profiles: profiles}
}

// JobListParams: query GET /api/jobs.
type JobListParams struct {
	Q, Location, WorkType, Level, Skill, Source, Sort string
	Limit, Offset                                     int
}

// userLevels: skill_id -> proficiency dari profil sesi; nil jika tanpa sesi atau belum ada profil.
func (s *CatalogService) userLevels(ctx context.Context, sessionID uuid.UUID) (*model.Profile, map[int]string, error) {
	if sessionID == uuid.Nil {
		return nil, nil, nil
	}
	p, err := s.profiles.GetBySession(ctx, sessionID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	levels := make(map[int]string, len(p.Skills))
	for _, sk := range p.Skills {
		levels[sk.SkillID] = sk.Proficiency
	}
	return p, levels, nil
}

// market: sampel dan demand_pct per skill untuk role (default AI Engineer).
func (s *CatalogService) market(ctx context.Context, role *model.Role) (model.MarketSample, map[int]float64, error) {
	var roleID int16
	if role != nil {
		roleID = role.ID
	} else {
		r, err := s.insights.RoleBySlug(ctx, DefaultRoleSlug)
		if err != nil {
			return model.MarketSample{}, nil, err
		}
		roleID = r.ID
	}
	n, snapshot, err := s.insights.Sample(ctx, roleID, nil)
	if err != nil {
		return model.MarketSample{}, nil, err
	}
	items, err := s.insights.Demand(ctx, roleID, nil, 0)
	if err != nil {
		return model.MarketSample{}, nil, err
	}
	demand := make(map[int]float64, len(items))
	for _, d := range items {
		demand[d.SkillID] = d.DemandPct
	}
	return model.MarketSample{TotalJobs: n, SnapshotDate: snapshot, SmallSample: n < smallSampleThreshold}, demand, nil
}

func (s *CatalogService) validateList(p *JobListParams) (model.JobFilter, error) {
	var v validator
	f := model.JobFilter{
		Q: strings.TrimSpace(p.Q), Location: strings.TrimSpace(p.Location),
		SkillSlug: strings.TrimSpace(p.Skill), SourceName: strings.TrimSpace(p.Source),
	}
	if len([]rune(f.Q)) > maxQueryChars {
		v.add("q", "maksimal 200 karakter")
	}
	if p.WorkType != "" {
		if !slices.Contains(model.JobWorkTypes, p.WorkType) {
			v.add("work_type", "harus salah satu dari: "+strings.Join(model.JobWorkTypes, ", "))
		}
		f.WorkType = &p.WorkType
	}
	if p.Level != "" {
		if !slices.Contains(model.JobLevels, p.Level) {
			v.add("level", "harus salah satu dari: "+strings.Join(model.JobLevels, ", "))
		}
		f.Level = &p.Level
	}
	if p.Sort != "" && !slices.Contains([]string{SortMatch, SortNewest, SortGaps}, p.Sort) {
		v.add("sort", "harus match, newest, atau gaps")
	}
	switch {
	case p.Limit == 0:
		p.Limit = catalogDefaultLimit
	case p.Limit < 0 || p.Limit > catalogMaxLimit:
		v.add("limit", "harus 1–50")
	}
	if p.Offset < 0 {
		v.add("offset", "tidak boleh negatif")
	}
	return f, v.err()
}

// List: lowongan publik aktif. Dengan profil, setiap lowongan diberi skor kecocokan dan status skill.
func (s *CatalogService) List(ctx context.Context, sessionID uuid.UUID, p JobListParams) (*model.JobList, error) {
	filter, err := s.validateList(&p)
	if err != nil {
		return nil, err
	}
	profile, levels, err := s.userLevels(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	jobs, err := s.catalog.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	_, demand, err := s.market(ctx, nil)
	if err != nil {
		return nil, err
	}

	hasProfile := profile != nil
	// Tanpa profil tidak ada skor, jadi semua urutan jatuh ke terbaru. Dengan profil, default paling cocok.
	sortBy := p.Sort
	switch {
	case !hasProfile:
		sortBy = SortNewest
	case sortBy == "":
		sortBy = SortMatch
	}

	items := make([]model.JobListItem, len(jobs))
	for i, j := range jobs {
		items[i] = listItem(j, levels, hasProfile, demand)
	}
	sortJobs(items, sortBy)

	out := &model.JobList{Items: []model.JobListItem{}, Total: len(items), Limit: p.Limit, Offset: p.Offset,
		Sort: sortBy, HasProfile: hasProfile}
	if p.Offset < len(items) {
		out.Items = items[p.Offset:min(p.Offset+p.Limit, len(items))]
	}
	return out, nil
}

// Mine: lowongan pribadi sesi (dari tempel link), dengan skor jika profil ada.
func (s *CatalogService) Mine(ctx context.Context, sessionID uuid.UUID) ([]model.JobListItem, error) {
	profile, levels, err := s.userLevels(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	jobs, err := s.catalog.Mine(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	_, demand, err := s.market(ctx, nil)
	if err != nil {
		return nil, err
	}
	items := make([]model.JobListItem, len(jobs))
	for i, j := range jobs {
		items[i] = listItem(j, levels, profile != nil, demand)
	}
	return items, nil
}

func listItem(j repository.CatalogJob, levels map[int]string, hasProfile bool, demand map[int]float64) model.JobListItem {
	item := model.JobListItem{JobSummary: j.JobSummary, SkillCount: len(j.Skills), TopSkills: []model.JobCardSkill{}}
	skills := slices.Clone(j.Skills)
	SortSkillsForDisplay(skills, demand)
	var res MatchResult
	if hasProfile {
		res = Match(skills, levels, j.Level)
		item.MatchScore = res.Score
		item.MissingRequired = &res.MissingRequired
	}
	for _, sk := range skills[:min(cardSkills, len(skills))] {
		item.TopSkills = append(item.TopSkills, model.JobCardSkill{
			SkillID: sk.SkillID, Name: sk.Name, RequirementType: sk.RequirementType, Status: res.Status[sk.SkillID],
		})
	}
	return item
}

func sortJobs(items []model.JobListItem, by string) {
	score := func(j model.JobListItem) float64 {
		if j.MatchScore == nil {
			return -1
		}
		return *j.MatchScore
	}
	missing := func(j model.JobListItem) int {
		if j.MissingRequired == nil {
			return 1 << 30
		}
		return *j.MissingRequired
	}
	sort.SliceStable(items, func(a, b int) bool {
		x, y := items[a], items[b]
		switch by {
		case SortMatch:
			if score(x) != score(y) {
				return score(x) > score(y)
			}
		case SortGaps:
			if missing(x) != missing(y) {
				return missing(x) < missing(y)
			}
			if score(x) != score(y) {
				return score(x) > score(y)
			}
		}
		return false // repository sudah mengurutkan terbaru dulu
	})
}

// visibleJob mengambil lowongan yang boleh dilihat sesi: publik yang sudah diproses, atau pribadi miliknya.
func (s *CatalogService) visibleJob(ctx context.Context, sessionID, id uuid.UUID) (*repository.CatalogDetail, error) {
	d, err := s.catalog.Get(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	mine := d.SubmittedBy != nil && sessionID != uuid.Nil && *d.SubmittedBy == sessionID
	if d.Visibility == "private" && !mine {
		return nil, ErrNotFound
	}
	if d.Visibility == "public" && (d.ExtractionStatus != "done" || d.TextCompleteness != "full") && !mine {
		return nil, ErrNotFound
	}
	return d, nil
}

func detailSkills(skills []model.JobSkillRef, demand map[int]float64) []model.JobDetailSkill {
	sorted := slices.Clone(skills)
	SortSkillsForDisplay(sorted, demand)
	out := make([]model.JobDetailSkill, len(sorted))
	for i, sk := range sorted {
		out[i] = model.JobDetailSkill{JobSkillRef: sk}
		if pct, ok := demand[sk.SkillID]; ok {
			out[i].DemandPct = &pct
		}
	}
	return out
}

func (s *CatalogService) Get(ctx context.Context, sessionID, id uuid.UUID) (*model.JobDetail, error) {
	d, err := s.visibleJob(ctx, sessionID, id)
	if err != nil {
		return nil, err
	}
	sample, demand, err := s.market(ctx, d.Role)
	if err != nil {
		return nil, err
	}
	return &model.JobDetail{
		JobSummary:      d.JobSummary,
		RawText:         d.RawText,
		ExtractionError: d.ExtractionError,
		Skills:          detailSkills(d.Skills, demand),
		IsMine:          d.SubmittedBy != nil && *d.SubmittedBy == sessionID,
		Market:          sample,
	}, nil
}

func (s *CatalogService) Similar(ctx context.Context, sessionID, id uuid.UUID) ([]model.SimilarJob, error) {
	if _, err := s.visibleJob(ctx, sessionID, id); err != nil {
		return nil, err
	}
	return s.catalog.Similar(ctx, id, similarJobs)
}

// Status: tahap ekstraksi lowongan, untuk UI yang menunggu hasil tempel link.
func (s *CatalogService) Status(ctx context.Context, sessionID, id uuid.UUID) (*model.JobStatus, error) {
	d, err := s.visibleJob(ctx, sessionID, id)
	if err != nil {
		return nil, err
	}
	return &model.JobStatus{JobID: d.ID, ExtractionStatus: d.ExtractionStatus, ExtractionError: d.ExtractionError,
		Role: d.Role, SkillCount: len(d.Skills)}, nil
}

// jobGap: hasil gap beserta bahan mentahnya, dipakai juga oleh roadmap per lowongan.
type jobGap struct {
	gap     *model.JobGap
	job     *repository.CatalogDetail
	profile *model.Profile
}

func (s *CatalogService) computeGap(ctx context.Context, sessionID, id uuid.UUID) (*jobGap, error) {
	d, err := s.visibleJob(ctx, sessionID, id)
	if err != nil {
		return nil, err
	}
	if d.ExtractionStatus != "done" && d.ExtractionStatus != "review" {
		return nil, ErrJobNotReady
	}
	profile, levels, err := s.userLevels(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, ErrProfileIncomplete
	}
	sample, demand, err := s.market(ctx, d.Role)
	if err != nil {
		return nil, err
	}

	skills := detailSkills(d.Skills, demand)
	refs := make([]model.JobSkillRef, len(skills))
	for i, sk := range skills {
		refs[i] = sk.JobSkillRef
	}
	res := Match(refs, levels, d.Level)
	expected := ExpectedLevel(d.Level)

	g := &model.JobGap{JobID: d.ID, JobLevel: d.Level, ExpectedLevel: expected, NotAIRole: d.Role == nil,
		Market: sample, Skills: make([]model.JobGapSkill, len(skills))}
	if res.Score != nil {
		g.MatchScore = *res.Score
	}
	for i, sk := range skills {
		item := model.JobGapSkill{JobDetailSkill: sk, Status: res.Status[sk.SkillID]}
		if sk.RequirementType == "required" {
			item.ExpectedLevel = &expected
		}
		if lvl, ok := levels[sk.SkillID]; ok {
			item.UserLevel = &lvl
		}
		switch item.Status {
		case model.SkillMatch:
			g.Counts.Match++
		case model.SkillUpgrade:
			g.Counts.Upgrade++
		default:
			g.Counts.Missing++
		}
		g.Skills[i] = item
	}
	return &jobGap{gap: g, job: d, profile: profile}, nil
}

// Gap: analisis gap profil terhadap satu lowongan (PRD 6.5). Deterministik, tanpa LLM.
func (s *CatalogService) Gap(ctx context.Context, sessionID, id uuid.UUID) (*model.JobGap, error) {
	g, err := s.computeGap(ctx, sessionID, id)
	if err != nil {
		return nil, err
	}
	return g.gap, nil
}
