// Potongan UI lowongan yang dipakai di daftar, detail, dan form tempel link.
import type { ReactNode } from "react";
import { CheckIcon } from "@/components/ui";
import type { JobLevel, JobSummary, Proficiency, SkillStatus, WorkType } from "@/lib/api";
import { formatDate } from "@/lib/api";

export const LEVEL_LABEL: Record<JobLevel, string> = {
  intern: "Magang",
  junior: "Junior",
  mid: "Mid",
  senior: "Senior",
  lead: "Lead",
};

export const WORK_TYPE_LABEL: Record<WorkType, string> = { onsite: "On-site", remote: "Remote", hybrid: "Hybrid" };

export const PROFICIENCY_LABEL: Record<Proficiency, string> = {
  beginner: "pemula",
  intermediate: "menengah",
  advanced: "lanjutan",
};

export const STATUS_LABEL: Record<SkillStatus, string> = {
  match: "Sudah cukup",
  upgrade: "Perlu naik level",
  missing: "Belum dimiliki",
};

// Pencarian di situs yang tidak boleh di-scrape: hanya tautan ke halaman pencarian mereka (dibuka di tab baru).
export function searchElsewhere(query: string, location?: string) {
  const q = encodeURIComponent(query || "AI Engineer");
  const loc = encodeURIComponent(location || "Indonesia");
  return [
    { name: "LinkedIn", href: `https://www.linkedin.com/jobs/search/?keywords=${q}&location=${loc}` },
    { name: "JobStreet", href: `https://id.jobstreet.com/id/${slugify(query || "AI Engineer")}-jobs` },
    { name: "Glints", href: `https://glints.com/id/opportunities/jobs/explore?keyword=${q}&country=ID` },
  ];
}

function slugify(s: string) {
  return s.trim().toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "ai-engineer";
}

export function SearchElsewhere({ query, location }: { query: string; location?: string }) {
  return (
    <div className="flex flex-wrap items-center gap-2 text-[13px]">
      <span className="text-muted">Cari juga di</span>
      {searchElsewhere(query, location).map((s) => (
        <a
          key={s.name}
          href={s.href}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex h-7 items-center rounded-chip border border-line-strong px-2.5 font-medium text-ink-2 no-underline hover:border-ink hover:text-ink"
        >
          {s.name}
          <span className="sr-only"> (tab baru)</span>
          <span aria-hidden className="ml-1 text-muted">
            ↗
          </span>
        </a>
      ))}
    </div>
  );
}

// Skor kecocokan: angka mono + bar tipis. Warna mengikuti angka, teks tetap menyebut skornya.
export function MatchScore({ score, size = "md" }: { score: number | null; size?: "md" | "lg" }) {
  if (score == null) return null;
  const strong = score >= 70;
  return (
    <div className={"flex flex-col items-end gap-1 " + (size === "lg" ? "w-28" : "w-20")}>
      <span className={"font-mono font-medium " + (size === "lg" ? "text-[28px] leading-8" : "text-[18px] leading-6")}>
        {Number.isInteger(score) ? score : score.toFixed(1)}
        <span className="text-[13px] text-muted">/100</span>
      </span>
      <span className="flex h-1.5 w-full rounded-[2px] bg-sunken" aria-hidden>
        <span className={"rounded-[2px] " + (strong ? "bg-compass" : "bg-ink")} style={{ width: `${score}%` }} />
      </span>
      <span className="text-[12px] text-muted">kecocokan</span>
    </div>
  );
}

// Chip status skill terhadap profil: cukup (centang), naik level (panah), belum (kata "belum").
export function SkillStatusChip({
  status,
  required,
  children,
  active,
  onHover,
}: {
  status?: SkillStatus;
  required?: boolean;
  children: ReactNode;
  active?: boolean;
  onHover?: (on: boolean) => void;
}) {
  const styles =
    status === "match"
      ? "bg-compass-soft text-compass-strong"
      : status === "upgrade" || status === "missing"
        ? "bg-gap-soft text-gap-strong"
        : "border border-line-strong text-ink-2";
  return (
    <span
      onMouseEnter={onHover && (() => onHover(true))}
      onMouseLeave={onHover && (() => onHover(false))}
      className={
        "inline-flex h-7 items-center gap-1.5 rounded-chip px-2.5 text-[13px] font-medium " +
        styles +
        (active ? " ring-2 ring-ink" : "")
      }
    >
      {status === "match" && <CheckIcon />}
      {children}
      {status === "upgrade" && <span className="font-normal">· naik level</span>}
      {status === "missing" && <span className="font-normal">· belum</span>}
      {required === false && <span className="font-normal opacity-80">(opsional)</span>}
    </span>
  );
}

export function JobMeta({ job }: { job: JobSummary }) {
  const parts = [
    job.company,
    job.location,
    job.level ? LEVEL_LABEL[job.level] : null,
    job.work_type ? WORK_TYPE_LABEL[job.work_type] : null,
  ].filter(Boolean);
  return (
    <span className="text-[13px] leading-5 text-ink-2">
      {parts.join(" · ")}
      {parts.length > 0 && " · "}
      <span className="text-muted">
        {job.source_name} · {formatDate(job.posted_date ?? job.collected_at)}
      </span>
    </span>
  );
}
