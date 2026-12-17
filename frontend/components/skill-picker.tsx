"use client";

import { useMemo, useState } from "react";
import type { Proficiency, Skill } from "@/lib/api";
import { CheckIcon, Input } from "@/components/ui";

export const CATEGORY_LABEL: Record<string, string> = {
  language: "Bahasa pemrograman",
  framework: "Framework & library",
  llm: "LLM",
  ml: "Machine learning",
  mlops: "MLOps & tooling",
  cloud: "Cloud",
  data: "Data",
};
const CATEGORY_ORDER = ["language", "framework", "llm", "ml", "mlops", "cloud", "data"];

// Deskripsi konkret per level agar penilaian diri konsisten (skor kecocokan bergantung padanya).
const LEVELS: { value: Proficiency; label: string; hint: string }[] = [
  {
    value: "beginner",
    label: "Pemula",
    hint: "Pernah ikut tutorial atau kursus",
  },
  {
    value: "intermediate",
    label: "Menengah",
    hint: "Pernah dipakai di proyek",
  },
  { value: "advanced", label: "Mahir", hint: "Bisa mengajari orang lain" },
];
const LEVEL_LABEL = Object.fromEntries(LEVELS.map((l) => [l.value, l.label])) as Record<Proficiency, string>;

export type SelectedSkill = { skill_id: number; proficiency: Proficiency };

// Skor kecocokan pencarian: 0 = persis, 1 = awalan, 2 = substring, null = tidak cocok.
// Mencegah "git" memilih CI/CD (alias "github actions") alih-alih Git.
export function matchScore(skill: Skill, q: string): number | null {
  const needle = q.trim().toLowerCase();
  if (!needle) return 2;
  const terms = [skill.name.toLowerCase(), skill.slug, ...skill.aliases];
  if (terms.some((t) => t === needle)) return 0;
  if (terms.some((t) => t.startsWith(needle))) return 1;
  if (terms.some((t) => t.includes(needle))) return 2;
  return null;
}

function cx(...c: (string | false | null | undefined)[]) {
  return c.filter(Boolean).join(" ");
}

export function SkillPicker({
  skills,
  value,
  onChange,
}: {
  skills: Skill[];
  value: SelectedSkill[];
  onChange: (v: SelectedSkill[]) => void;
}) {
  const [query, setQuery] = useState("");
  const byId = useMemo(() => new Map(skills.map((s) => [s.id, s])), [skills]);
  const levelOf = new Map(value.map((v) => [v.skill_id, v.proficiency]));

  // Kategori yang terbuka saat awal: yang sudah punya skill terpilih, atau kategori pertama jika profil kosong.
  const [open, setOpen] = useState<Set<string>>(() => {
    const cats = new Set(value.map((v) => byId.get(v.skill_id)?.category).filter((c): c is string => !!c));
    return cats.size ? cats : new Set([CATEGORY_ORDER[0]]);
  });

  const q = query.trim();
  const groups = useMemo(() => {
    const scored = skills
      .map((s) => ({ s, score: q ? matchScore(s, q) : 0 }))
      .filter((r): r is { s: Skill; score: number } => r.score !== null);
    return CATEGORY_ORDER.map((cat) => ({
      cat,
      total: skills.filter((s) => s.category === cat).length,
      items: scored
        .filter((r) => r.s.category === cat)
        .sort((a, b) => a.score - b.score || a.s.name.localeCompare(b.s.name))
        .map((r) => r.s),
    })).filter((g) => g.items.length > 0);
  }, [skills, q]);

  // Hasil terbaik di seluruh kategori, untuk Enter.
  const best = !q
    ? undefined
    : skills
        .filter((s) => !levelOf.has(s.id))
        .map((s) => ({ s, score: matchScore(s, q) }))
        .filter((r): r is { s: Skill; score: number } => r.score !== null)
        .sort((a, b) => a.score - b.score || a.s.name.localeCompare(b.s.name))[0]?.s;

  const add = (id: number) => onChange([...value, { skill_id: id, proficiency: "beginner" }]);
  const remove = (id: number) => onChange(value.filter((v) => v.skill_id !== id));
  const toggle = (id: number) => (levelOf.has(id) ? remove(id) : add(id));
  const setLevel = (id: number, p: Proficiency) =>
    onChange(value.map((v) => (v.skill_id === id ? { ...v, proficiency: p } : v)));
  const toggleCat = (cat: string) =>
    setOpen((o) => {
      const n = new Set(o);
      if (n.has(cat)) n.delete(cat);
      else n.add(cat);
      return n;
    });

  const allOpen = groups.every((g) => open.has(g.cat));

  return (
    <div className="flex flex-col gap-5">
      <Selected value={value} byId={byId} onRemove={remove} />

      <div className="flex flex-col gap-2">
        <label htmlFor="skill-search" className="text-[13px] font-medium text-ink-2">
          Cari skill
        </label>
        <div className="flex flex-wrap items-center gap-3">
          <Input
            id="skill-search"
            type="search"
            placeholder="python, postgres, k8s, rag…"
            value={query}
            className="max-w-md"
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                if (best) {
                  add(best.id);
                  setQuery("");
                }
              }
            }}
          />
          {!q && (
            <button
              type="button"
              onClick={() => setOpen(allOpen ? new Set() : new Set(groups.map((g) => g.cat)))}
              className="text-[13px] font-medium text-compass-strong hover:underline"
            >
              {allOpen ? "Tutup semua" : "Buka semua"}
            </button>
          )}
        </div>
        {q && (
          <span className="text-[12px] text-muted">
            {best ? (
              <>
                Enter menambahkan <span className="font-medium text-ink-2">{best.name}</span>.
              </>
            ) : groups.length ? (
              "Semua hasil sudah dipilih."
            ) : (
              <>Tidak ada skill yang cocok dengan “{q}”.</>
            )}
          </span>
        )}
      </div>

      <LevelLegend />

      <div className="flex flex-col rounded-control border border-line">
        {groups.map((g) => {
          // Saat mencari, semua kategori yang punya hasil dibuka.
          const expanded = q ? true : open.has(g.cat);
          const chosen = g.items.filter((s) => levelOf.has(s.id)).length;
          const chosenTotal = skills.filter((s) => s.category === g.cat && levelOf.has(s.id)).length;
          const panelId = `cat-${g.cat}`;
          return (
            <section key={g.cat} className="border-b border-line last:border-0">
              <h3 className="m-0">
                <button
                  type="button"
                  aria-expanded={expanded}
                  aria-controls={panelId}
                  disabled={!!q}
                  onClick={() => toggleCat(g.cat)}
                  className="flex h-12 w-full items-center gap-3 px-4 text-left hover:bg-sunken disabled:cursor-default disabled:hover:bg-transparent"
                >
                  <Chevron open={expanded} />
                  <span className="text-[15px] font-medium text-ink">{CATEGORY_LABEL[g.cat] ?? g.cat}</span>
                  <span className="ml-auto font-mono text-[12px] text-muted">
                    {q ? `${g.items.length} hasil` : `${chosenTotal} dari ${g.total} dipilih`}
                  </span>
                  {!q && chosenTotal > 0 && <span className="size-1.5 rounded-full bg-compass" aria-hidden />}
                  {q && chosen > 0 && <span className="sr-only">{chosen} sudah dipilih</span>}
                </button>
              </h3>
              {expanded && (
                <ul
                  id={panelId}
                  className="m-0 grid list-none gap-x-6 border-t border-line p-0 px-2 py-1 md:grid-cols-2"
                >
                  {g.items.map((s) => (
                    <SkillRow
                      key={s.id}
                      skill={s}
                      level={levelOf.get(s.id)}
                      onToggle={() => toggle(s.id)}
                      onLevel={(p) => setLevel(s.id, p)}
                    />
                  ))}
                </ul>
              )}
            </section>
          );
        })}
      </div>
    </div>
  );
}

function Selected({
  value,
  byId,
  onRemove,
}: {
  value: SelectedSkill[];
  byId: Map<number, Skill>;
  onRemove: (id: number) => void;
}) {
  return (
    <div className="flex flex-col gap-2">
      <div className="text-[13px] font-medium text-ink-2">
        Skill yang sudah kamu kuasai <span className="font-mono text-muted">({value.length})</span>
      </div>
      {value.length === 0 ? (
        <div className="rounded-control border border-dashed border-line-strong px-4 py-3 text-[14px] text-muted">
          Belum ada skill dipilih. Buka kategori di bawah lalu centang skill yang kamu kuasai.
        </div>
      ) : (
        <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0">
          {value.map((v) => {
            const s = byId.get(v.skill_id);
            if (!s) return null;
            return (
              <li key={v.skill_id}>
                <span className="inline-flex h-7 items-center gap-1.5 rounded-chip bg-compass-soft pr-1 pl-2.5 text-[13px] font-medium text-compass-strong">
                  <CheckIcon />
                  {s.name}
                  <span className="font-normal opacity-80">· {LEVEL_LABEL[v.proficiency]}</span>
                  <button
                    type="button"
                    onClick={() => onRemove(v.skill_id)}
                    aria-label={`Hapus ${s.name}`}
                    className="flex size-5 items-center justify-center rounded-[3px] hover:bg-compass-strong/10"
                  >
                    <svg width="10" height="10" viewBox="0 0 12 12" stroke="currentColor" strokeWidth="1.6" aria-hidden>
                      <path d="M2.5 2.5l7 7M9.5 2.5l-7 7" />
                    </svg>
                  </button>
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

function LevelLegend() {
  return (
    <dl className="m-0 grid gap-x-6 gap-y-1 text-[12px] leading-[18px] sm:grid-cols-3">
      {LEVELS.map((l) => (
        <div key={l.value} className="flex gap-1.5">
          <dt className="font-medium text-ink-2">{l.label}:</dt>
          <dd className="m-0 text-muted">{l.hint}</dd>
        </div>
      ))}
    </dl>
  );
}

function SkillRow({
  skill,
  level,
  onToggle,
  onLevel,
}: {
  skill: Skill;
  level: Proficiency | undefined;
  onToggle: () => void;
  onLevel: (p: Proficiency) => void;
}) {
  const checked = level !== undefined;
  const id = `skill-${skill.id}`;
  return (
    <li className="flex min-h-12 flex-wrap items-center gap-x-3 gap-y-1.5 rounded-control px-2 py-2 hover:bg-sunken/60">
      <label htmlFor={id} className="flex min-w-0 flex-1 cursor-pointer items-start gap-2.5">
        <input id={id} type="checkbox" checked={checked} onChange={onToggle} className="peer sr-only" />
        <span
          aria-hidden
          className={cx(
            "mt-0.5 flex size-[18px] shrink-0 items-center justify-center rounded-[4px] border",
            "peer-focus-visible:ring-[3px] peer-focus-visible:ring-compass-soft",
            checked ? "border-compass bg-compass text-white" : "border-line-strong bg-surface",
          )}
        >
          {checked && <CheckIcon />}
        </span>
        <span className="flex min-w-0 flex-col">
          <span className={cx("text-[14px]", checked ? "font-medium text-ink" : "text-ink-2")}>{skill.name}</span>
          {skill.description && <span className="line-clamp-1 text-[12px] text-muted">{skill.description}</span>}
        </span>
      </label>
      {checked && (
        <div
          role="radiogroup"
          aria-label={`Level ${skill.name}`}
          className="flex shrink-0 gap-0.5 rounded-control bg-sunken p-0.5"
        >
          {LEVELS.map((l) => (
            <button
              key={l.value}
              type="button"
              role="radio"
              aria-checked={level === l.value}
              title={l.hint}
              onClick={() => onLevel(l.value)}
              className={cx(
                "h-7 rounded-chip px-2.5 text-[12px] font-medium",
                level === l.value ? "bg-surface text-ink shadow-[0_0_0_1px_#C9C5BA]" : "text-ink-2 hover:text-ink",
              )}
            >
              {l.label}
            </button>
          ))}
        </div>
      )}
    </li>
  );
}

function Chevron({ open }: { open: boolean }) {
  return (
    <svg
      width="12"
      height="12"
      viewBox="0 0 12 12"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      aria-hidden
      className={cx("shrink-0 text-muted transition-transform motion-reduce:transition-none", open && "rotate-90")}
    >
      <path d="M4.5 2.5L8 6l-3.5 3.5" />
    </svg>
  );
}
