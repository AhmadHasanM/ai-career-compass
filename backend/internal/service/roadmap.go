package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ahmadhasan/ai-career-compass/backend/internal/model"
	"github.com/ahmadhasan/ai-career-compass/backend/internal/repository"
)

const (
	maxRoadmapTargets  = 15 // gap teratas yang dijadikan target; prasyarat bisa menambah node
	maxRoadmapNodes    = 20 // batas total node agar roadmap tetap bisa dijalani
	resourcesPerNode   = 3
	explainTimeout     = 20 * time.Second
	maxRationaleChars  = 500
	minEstWeeks        = 0.5
	maxEstWeeks        = 12
	fallbackSkillHours = 20 // estimasi jam belajar per skill jika LLM tidak tersedia
	fallbackModelName  = "fallback"
)

// RoadmapExplainer meminta LLM (ai-service) menjelaskan urutan roadmap; tidak boleh menambah skill.
type RoadmapExplainer interface {
	ExplainRoadmap(ctx context.Context, req model.ExplainRequest) (*model.ExplainResponse, error)
}

type RoadmapService struct {
	gap       *GapService
	roadmaps  *repository.RoadmapRepository
	resources *repository.ResourceRepository
	catalog   *CatalogService  // untuk roadmap per lowongan
	explainer RoadmapExplainer // nil = selalu pakai penjelasan fallback
	log       *slog.Logger
}

func NewRoadmapService(gap *GapService, roadmaps *repository.RoadmapRepository, resources *repository.ResourceRepository,
	catalog *CatalogService, explainer RoadmapExplainer, log *slog.Logger) *RoadmapService {
	return &RoadmapService{gap: gap, roadmaps: roadmaps, resources: resources, catalog: catalog, explainer: explainer, log: log}
}

// draftNode: node roadmap sebelum disimpan.
type draftNode struct {
	skill       repository.SkillInfo
	depth       int
	priority    *float64
	demandPct   *float64
	requiredFor []string
	estWeeks    float64
	rationale   string
}

func stageName(depth int) string { return fmt.Sprintf("Tahap %d", depth+1) }

// Generate menyusun roadmap pasar dari gap pengguna terhadap target role. Urutan ditentukan Go
// (topological sort), LLM hanya memberi alasan dan estimasi durasi per node.
func (s *RoadmapService) Generate(ctx context.Context, sessionID uuid.UUID) (*model.Roadmap, error) {
	in, err := s.gap.load(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	gaps, _, _ := ComputeGap(in.demand, in.owned, s.gap.cfg)
	if len(gaps) > maxRoadmapTargets {
		gaps = gaps[:maxRoadmapTargets]
	}
	plan := roadmapPlan{profile: in.profile, role: in.role, roleLabel: in.role.Name, owned: in.owned,
		priority: map[int]float64{}, demandPct: map[int]float64{}, reasons: map[int]string{}}
	for _, g := range gaps {
		plan.targets = append(plan.targets, g.SkillID)
		plan.priority[g.SkillID] = g.PriorityScore
	}
	for _, d := range in.demand {
		plan.demandPct[d.SkillID] = d.DemandPct
	}
	return s.build(ctx, plan)
}

// GenerateForJob menyusun roadmap untuk menutup gap terhadap satu lowongan (F-JOB-6): target = skill
// yang belum dimiliki atau levelnya kurang, urut wajib dulu lalu demand pasar.
func (s *RoadmapService) GenerateForJob(ctx context.Context, sessionID, jobID uuid.UUID) (*model.Roadmap, error) {
	if s.catalog == nil {
		return nil, ErrNotFound
	}
	jg, err := s.catalog.computeGap(ctx, sessionID, jobID)
	if err != nil {
		return nil, err
	}
	role, err := s.jobRole(ctx, jg)
	if err != nil {
		return nil, err
	}
	owned := make(map[int]bool, len(jg.profile.Skills))
	for _, sk := range jg.profile.Skills {
		owned[sk.SkillID] = true
	}
	label := jg.job.Title
	if jg.job.Company != nil {
		label += " di " + *jg.job.Company
	}
	plan := roadmapPlan{profile: jg.profile, role: role, roleLabel: label, jobID: &jg.job.ID, owned: owned,
		priority: map[int]float64{}, demandPct: map[int]float64{}, reasons: map[int]string{}}
	var targets []model.JobGapSkill
	for _, sk := range jg.gap.Skills {
		if sk.Status != model.SkillMatch {
			targets = append(targets, sk)
		}
		if sk.DemandPct != nil {
			plan.demandPct[sk.SkillID] = *sk.DemandPct
		}
	}
	if len(targets) > maxRoadmapTargets {
		targets = targets[:maxRoadmapTargets]
	}
	for i, sk := range targets {
		plan.targets = append(plan.targets, sk.SkillID)
		// Skill sudah terurut untuk tampilan (wajib dulu, lalu demand); prioritas = peringkat terbalik.
		plan.priority[sk.SkillID] = float64(len(targets) - i)
		plan.reasons[sk.SkillID] = jobReason(sk, label)
	}
	return s.build(ctx, plan)
}

// jobRole: role yang dicatat untuk roadmap lowongan. Lowongan non-AI memakai target role profil,
// lalu role default.
func (s *RoadmapService) jobRole(ctx context.Context, jg *jobGap) (model.Role, error) {
	switch {
	case jg.job.Role != nil:
		return *jg.job.Role, nil
	case jg.profile.TargetRole != nil:
		return *jg.profile.TargetRole, nil
	default:
		return s.gap.insights.RoleBySlug(ctx, DefaultRoleSlug)
	}
}

func jobReason(sk model.JobGapSkill, label string) string {
	kind := "wajib"
	if sk.RequirementType != "required" {
		kind = "nilai tambah"
	}
	if sk.Status == model.SkillUpgrade && sk.UserLevel != nil && sk.ExpectedLevel != nil {
		return fmt.Sprintf("Skill %s untuk %s; levelmu %s, lowongan ini mengharapkan %s.", kind, label, *sk.UserLevel, *sk.ExpectedLevel)
	}
	return fmt.Sprintf("Skill %s untuk %s.", kind, label)
}

// roadmapPlan: bahan roadmap sebelum diurutkan, untuk roadmap pasar maupun roadmap lowongan.
type roadmapPlan struct {
	profile   *model.Profile
	role      model.Role
	roleLabel string     // dipakai di alasan fallback dan prompt LLM
	jobID     *uuid.UUID // nil = roadmap pasar
	targets   []int
	priority  map[int]float64
	demandPct map[int]float64
	reasons   map[int]string // alasan khusus per target (roadmap lowongan)
	owned     map[int]bool
}

func (s *RoadmapService) build(ctx context.Context, plan roadmapPlan) (*model.Roadmap, error) {
	prereqs, err := s.roadmaps.Prerequisites(ctx)
	if err != nil {
		return nil, err
	}
	nodeIDs := CappedClosure(plan.targets, prereqs, plan.owned, maxRoadmapNodes)

	skills, err := s.roadmaps.SkillsByIDs(ctx, nodeIDs)
	if err != nil {
		return nil, err
	}
	priority := plan.priority
	// Prasyarat tanpa skor gap diurutkan setelah skill bernilai tinggi yang sama-sama siap,
	// tetapi topological sort tetap memaksanya muncul sebelum skill yang membutuhkannya.
	before := func(a, b int) bool {
		if priority[a] != priority[b] {
			return priority[a] > priority[b]
		}
		return skills[a].Name < skills[b].Name
	}
	order, depth, err := TopoSort(nodeIDs, prereqs, before)
	if err != nil {
		return nil, err
	}

	inRoadmap := map[int]bool{}
	for _, id := range order {
		inRoadmap[id] = true
	}
	hours := 5
	if plan.profile.HoursPerWeek != nil {
		hours = int(*plan.profile.HoursPerWeek)
	}

	drafts := make([]*draftNode, len(order))
	for i, id := range order {
		d := &draftNode{skill: skills[id], depth: depth[id]}
		if p, ok := priority[id]; ok {
			d.priority = &p
		}
		if pct, ok := plan.demandPct[id]; ok {
			d.demandPct = &pct
		}
		for dep, ps := range prereqs {
			for _, p := range ps {
				if p == id && inRoadmap[dep] {
					d.requiredFor = append(d.requiredFor, skills[dep].Name)
				}
			}
		}
		sort.Strings(d.requiredFor)
		if r, ok := plan.reasons[id]; ok {
			d.rationale = r
		} else {
			d.rationale = fallbackRationale(d, plan.role.Name)
		}
		d.estWeeks = fallbackWeeks(hours)
		drafts[i] = d
	}

	modelName := fallbackModelName
	if s.explainer != nil && len(drafts) > 0 {
		modelName = s.explain(ctx, plan, drafts, prereqs, skills, inRoadmap, hours)
	}

	inputs := make([]model.RoadmapNodeInput, len(drafts))
	for i, d := range drafts {
		inputs[i] = model.RoadmapNodeInput{
			SkillID: d.skill.ID, OrderIndex: i, Stage: stageName(d.depth),
			PriorityScore: d.priority, DemandPct: d.demandPct, EstWeeks: d.estWeeks, Rationale: d.rationale,
		}
	}
	if _, err := s.roadmaps.Save(ctx, plan.profile.ID, plan.role.ID, plan.jobID, modelName, inputs); err != nil {
		return nil, err
	}
	return s.latest(ctx, plan.profile, plan.role.ID, plan.jobID)
}

// explain memanggil LLM; kegagalan apa pun membuat roadmap tetap jadi dengan penjelasan fallback.
func (s *RoadmapService) explain(ctx context.Context, plan roadmapPlan, drafts []*draftNode, prereqs map[int][]int,
	skills map[int]repository.SkillInfo, inRoadmap map[int]bool, hours int) string {
	req := model.ExplainRequest{
		Role: plan.roleLabel,
		Profile: model.ExplainProfile{
			Education: plan.profile.Education, CurrentJob: plan.profile.CurrentJob, HoursPerWeek: hours,
			Skills: make([]string, 0, len(plan.profile.Skills)),
		},
	}
	for _, sk := range plan.profile.Skills {
		req.Profile.Skills = append(req.Profile.Skills, sk.Name+" ("+sk.Proficiency+")")
	}
	for _, d := range drafts {
		var pre []string
		for _, p := range prereqs[d.skill.ID] {
			if inRoadmap[p] {
				pre = append(pre, skills[p].Name)
			}
		}
		sort.Strings(pre)
		req.Nodes = append(req.Nodes, model.ExplainNode{
			SkillID: d.skill.ID, Name: d.skill.Name, Category: d.skill.Category, Stage: stageName(d.depth),
			DemandPct: d.demandPct, Prerequisites: pre, RequiredFor: d.requiredFor, Note: plan.reasons[d.skill.ID],
		})
	}

	ctx, cancel := context.WithTimeout(ctx, explainTimeout)
	defer cancel()
	resp, err := s.explainer.ExplainRoadmap(ctx, req)
	if err != nil {
		s.log.Warn("penjelasan roadmap gagal; memakai fallback", "error", err)
		return fallbackModelName
	}
	applied, dropped := ApplyExplanations(drafts, resp.Nodes)
	if len(dropped) > 0 {
		s.log.Warn("LLM mengembalikan skill di luar roadmap; diabaikan", "skill_ids", dropped)
	}
	if applied == 0 {
		return fallbackModelName
	}
	return resp.Model
}

// ApplyExplanations memasang alasan + estimasi dari LLM ke node yang cocok.
// Skill yang tidak ada di input ditolak (dikembalikan di dropped); duplikat diabaikan;
// node tanpa penjelasan valid tetap memakai fallback.
func ApplyExplanations(drafts []*draftNode, explained []model.ExplainedNode) (applied int, dropped []int) {
	byID := make(map[int]*draftNode, len(drafts))
	for _, d := range drafts {
		byID[d.skill.ID] = d
	}
	done := map[int]bool{}
	for _, e := range explained {
		d, ok := byID[e.SkillID]
		if !ok {
			dropped = append(dropped, e.SkillID)
			continue
		}
		if done[e.SkillID] {
			continue
		}
		done[e.SkillID] = true
		// Persentase tanpa data permintaan pasti karangan LLM (DESIGN.md: setiap angka punya sumber).
		if r := strings.TrimSpace(e.Rationale); r != "" && (d.demandPct != nil || !strings.Contains(r, "%")) {
			d.rationale = truncateRunes(r, maxRationaleChars)
		}
		if e.EstWeeks > 0 && !math.IsInf(e.EstWeeks, 0) && !math.IsNaN(e.EstWeeks) {
			d.estWeeks = clampWeeks(e.EstWeeks)
		}
		applied++
	}
	return applied, dropped
}

func fallbackRationale(d *draftNode, roleName string) string {
	switch {
	case d.demandPct != nil && len(d.requiredFor) > 0:
		return fmt.Sprintf("Diminta di %.0f%% lowongan %s dan menjadi prasyarat %s.", *d.demandPct, roleName, strings.Join(d.requiredFor, ", "))
	case d.demandPct != nil:
		return fmt.Sprintf("Diminta di %.0f%% lowongan %s.", *d.demandPct, roleName)
	case len(d.requiredFor) > 0:
		return fmt.Sprintf("Prasyarat untuk %s.", strings.Join(d.requiredFor, ", "))
	default:
		return "Bagian dari jalur belajar " + roleName + "."
	}
}

func fallbackWeeks(hoursPerWeek int) float64 {
	if hoursPerWeek <= 0 {
		hoursPerWeek = 5
	}
	return clampWeeks(float64(fallbackSkillHours) / float64(hoursPerWeek))
}

// clampWeeks membatasi estimasi ke [0.5, 12] minggu, dibulatkan ke 0.5 terdekat.
func clampWeeks(w float64) float64 {
	w = math.Round(w*2) / 2
	return math.Max(minEstWeeks, math.Min(maxEstWeeks, w))
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// Get mengembalikan roadmap terbaru untuk target role di profil pengguna.
func (s *RoadmapService) Get(ctx context.Context, sessionID uuid.UUID) (*model.Roadmap, error) {
	p, err := s.gap.profiles.GetBySession(ctx, sessionID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrProfileIncomplete
	}
	if err != nil {
		return nil, err
	}
	if p.TargetRole == nil {
		return nil, ErrProfileIncomplete
	}
	return s.latest(ctx, p, p.TargetRole.ID, nil)
}

// GetForJob mengembalikan roadmap terbaru untuk satu lowongan.
func (s *RoadmapService) GetForJob(ctx context.Context, sessionID, jobID uuid.UUID) (*model.Roadmap, error) {
	p, err := s.gap.profiles.GetBySession(ctx, sessionID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.latest(ctx, p, 0, &jobID)
}

// List: roadmap terbaru per target (pasar per role, dan per lowongan) milik sesi.
func (s *RoadmapService) List(ctx context.Context, sessionID uuid.UUID) ([]model.RoadmapRef, error) {
	p, err := s.gap.profiles.GetBySession(ctx, sessionID)
	if errors.Is(err, repository.ErrNotFound) {
		return []model.RoadmapRef{}, nil
	}
	if err != nil {
		return nil, err
	}
	return s.roadmaps.List(ctx, p.ID)
}

var roadmapNodeStatuses = []string{"todo", "in_progress", "done"}

// UpdateNodeStatus (F-RM-4): node selesai menambahkan skill-nya ke profil jika belum ada.
func (s *RoadmapService) UpdateNodeStatus(ctx context.Context, sessionID, nodeID uuid.UUID, status string) (*model.NodeStatusUpdate, error) {
	if !slices.Contains(roadmapNodeStatuses, status) {
		var v validator
		v.add("status", "harus salah satu dari: todo, in_progress, done")
		return nil, v.err()
	}
	res, err := s.roadmaps.UpdateNodeStatus(ctx, sessionID, nodeID, status)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &model.NodeStatusUpdate{NodeID: nodeID, Status: status, SkillID: res.SkillID, SkillAdded: res.SkillAdded}, nil
}

func (s *RoadmapService) latest(ctx context.Context, p *model.Profile, roleID int16, jobID *uuid.UUID) (*model.Roadmap, error) {
	rm, err := s.roadmaps.Latest(ctx, p.ID, roleID, jobID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rm.HoursPerWeek = p.HoursPerWeek

	ids := make([]int, len(rm.Nodes))
	for i, n := range rm.Nodes {
		ids[i] = n.SkillID
		if n.EstWeeks != nil {
			rm.TotalWeeks += *n.EstWeeks
		}
	}
	res, err := s.resources.BySkills(ctx, ids, resourcesPerNode)
	if err != nil {
		return nil, err
	}
	for i := range rm.Nodes {
		if r, ok := res[rm.Nodes[i].SkillID]; ok {
			rm.Nodes[i].Resources = r
		}
	}
	if rm.Edges == nil {
		rm.Edges = []model.RoadmapEdge{}
	}
	return rm, nil
}
