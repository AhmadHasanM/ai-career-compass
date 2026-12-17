"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import {
  JobMeta,
  LEVEL_LABEL,
  MatchScore,
  PROFICIENCY_LABEL,
  SearchElsewhere,
  SkillStatusChip,
  STATUS_LABEL,
} from "@/components/job-bits";
import { Button, EmptyState, ErrorState, Panel, Skeleton, SmallSampleWarning } from "@/components/ui";
import {
  api,
  ApiError,
  formatDate,
  formatPct,
  hasSession,
  type JobDetail,
  type JobGapSkill,
  type JobSkill,
  type SkillStatus,
} from "@/lib/api";
import { useAsync } from "@/lib/use-async";

const POLL_MS = 3000;

export default function JobDetailPage() {
  const { id } = useParams<{ id: string }>();
  const job = useAsync(() => api.job(id), [id]);
  const d = job.data;
  const pending = d?.extraction_status === "pending";

  // Lowongan baru dari tempel link: pantau status ekstraksi lalu muat ulang detailnya.
  const reloadJob = job.reload;
  const [polls, setPolls] = useState(0);
  useEffect(() => {
    if (!pending || !d?.is_mine) return;
    const t = setTimeout(async () => {
      try {
        const s = await api.jobStatus(id);
        if (s.extraction_status !== "pending") reloadJob();
      } catch {
        // gagal sesaat: coba lagi di putaran berikutnya
      }
      setPolls((n) => n + 1);
    }, POLL_MS);
    return () => clearTimeout(t);
  }, [pending, d?.is_mine, id, polls, reloadJob]);

  if (job.error) {
    const notFound = job.error instanceof ApiError && job.error.status === 404;
    return (
      <main className="flex flex-col gap-6 p-6 md:px-12 md:py-10">
        <BackLink />
        {notFound ? (
          <EmptyState title="Lowongan tidak ditemukan" action={<Link href="/jobs">Kembali ke daftar lowongan</Link>}>
            Lowongan ini mungkin sudah dihapus, atau merupakan lowongan pribadi milik pengguna lain.
          </EmptyState>
        ) : (
          <ErrorState error={job.error} onRetry={job.reload} />
        )}
      </main>
    );
  }
  if (!d) {
    return (
      <main className="flex flex-col gap-6 p-6 md:px-12 md:py-10">
        <BackLink />
        <Skeleton className="h-24" />
        <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_400px]">
          <Skeleton className="h-[480px]" />
          <Skeleton className="h-[480px]" />
        </div>
      </main>
    );
  }
  return <JobView job={d} polls={polls} />;
}

function BackLink() {
  return (
    <Link href="/jobs" className="text-[13px]">
      ← Semua lowongan
    </Link>
  );
}

function JobView({ job, polls }: { job: JobDetail; polls: number }) {
  const ready = job.extraction_status === "done" || job.extraction_status === "review";
  const [highlight, setHighlight] = useState<string | null>(null);
  const [pinned, setPinned] = useState<string | null>(null);
  const shown = highlight ?? pinned;

  return (
    <main className="flex flex-col gap-6 p-6 md:px-12 md:py-10">
      <BackLink />
      <header className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center gap-2">
          {job.visibility === "private" && <span className="eyebrow">pribadi · ditambahkan oleh kamu</span>}
          {job.role && <span className="eyebrow">{job.role.name}</span>}
        </div>
        <h1 className="m-0 text-[24px] leading-8 font-semibold">{job.title}</h1>
        <JobMeta job={job} />
        <div className="flex flex-wrap items-center gap-3">
          {job.source_url && (
            <a
              href={job.source_url}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex h-10 items-center rounded-control border border-line-strong bg-surface px-4 text-[14px] font-medium text-ink no-underline hover:bg-sunken"
            >
              Lihat lowongan asli ↗
            </a>
          )}
          {job.last_verified_at && (
            <span className="text-[12px] text-muted">link dicek {formatDate(job.last_verified_at)}</span>
          )}
        </div>
      </header>

      {job.listing_status === "expired" && (
        <div role="note" className="rounded-control bg-gap-soft px-4 py-3 text-[13px] leading-5 text-gap-strong">
          Lowongan ini sudah ditutup. Analisisnya tetap berguna sebagai gambaran kebutuhan skill.
        </div>
      )}

      {job.extraction_status === "pending" ? (
        <PendingState polls={polls} />
      ) : job.extraction_status === "failed" ? (
        <ErrorState
          title="Analisis lowongan gagal"
          error={new ApiError(0, "failed", job.extraction_error ?? "Skill tidak berhasil diekstrak dari teks lowongan.")}
        />
      ) : null}

      <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_400px]">
        <Panel className="flex min-w-0 flex-col">
          <div className="flex items-center justify-between gap-3 border-b border-line px-6 py-4">
            <h2 className="m-0 text-[16px] font-semibold">Teks lowongan</h2>
            {shown && <span className="text-[12px] text-muted">menyorot bukti untuk skill terpilih</span>}
          </div>
          <RawText text={job.raw_text} highlight={shown} />
        </Panel>
        <div className="flex flex-col gap-6 xl:sticky xl:top-6">
          {ready && (
            <GapPanel
              job={job}
              highlight={shown}
              onHover={(ev) => setHighlight(ev)}
              onPin={(ev) => setPinned((p) => (p === ev ? null : ev))}
            />
          )}
          {ready && <Similar id={job.id} />}
        </div>
      </div>
      <SearchElsewhere query={job.title} location={job.location ?? undefined} />
    </main>
  );
}

const STAGES = ["Membaca teks lowongan", "Mengenali skill", "Mencocokkan ke taksonomi"];

function PendingState({ polls }: { polls: number }) {
  // Tahap hanya perkiraan dari lama menunggu; backend hanya tahu "pending" atau selesai.
  const stage = Math.min(STAGES.length - 1, Math.floor(polls / 3));
  return (
    <Panel className="flex flex-col gap-3 p-6" as="div">
      <div className="text-[15px] font-semibold">Menganalisis lowongan…</div>
      <ol className="m-0 flex list-none flex-col gap-1.5 p-0 text-[14px]" aria-live="polite">
        {STAGES.map((s, i) => (
          <li key={s} className={i <= stage ? "text-ink" : "text-muted"}>
            <span className="mr-2 font-mono text-[12px]">{i < stage ? "selesai" : i === stage ? "proses" : "antri"}</span>
            {s}
          </li>
        ))}
      </ol>
      <p className="m-0 text-[13px] text-muted">Biasanya selesai dalam kurang dari satu menit. Halaman ini diperbarui otomatis.</p>
    </Panel>
  );
}

function RawText({ text, highlight }: { text: string; highlight: string | null }) {
  const markRef = useRef<HTMLElement>(null);
  const idx = highlight ? text.toLowerCase().indexOf(highlight.toLowerCase()) : -1;

  useEffect(() => {
    markRef.current?.scrollIntoView({ block: "center", behavior: "smooth" });
  }, [highlight]);

  return (
    <div className="max-h-[70vh] overflow-y-auto px-6 py-5 text-[14px] leading-6 whitespace-pre-wrap text-ink-2">
      {idx < 0 || !highlight ? (
        text
      ) : (
        <>
          {text.slice(0, idx)}
          <mark ref={markRef} className="rounded-[2px] bg-compass-soft px-0.5 text-compass-strong">
            {text.slice(idx, idx + highlight.length)}
          </mark>
          {text.slice(idx + highlight.length)}
        </>
      )}
    </div>
  );
}

function GapPanel({
  job,
  highlight,
  onHover,
  onPin,
}: {
  job: JobDetail;
  highlight: string | null;
  onHover: (evidence: string | null) => void;
  onPin: (evidence: string) => void;
}) {
  const router = useRouter();
  const signedIn = hasSession();
  const gap = useAsync(() => (signedIn ? api.jobGap(job.id) : Promise.resolve(null)), [job.id, signedIn]);
  const [building, setBuilding] = useState(false);
  const [buildError, setBuildError] = useState<unknown>();

  async function buildRoadmap() {
    setBuilding(true);
    setBuildError(undefined);
    try {
      await api.generateJobRoadmap(job.id);
      router.push(`/roadmap?job=${job.id}`);
    } catch (e) {
      setBuildError(e);
      setBuilding(false);
    }
  }

  const needsProfile = !signedIn || (gap.error instanceof ApiError && gap.error.code === "profile_required");
  if (needsProfile) {
    return (
      <Panel className="flex flex-col gap-4 p-6">
        <h2 className="m-0 text-[16px] font-semibold">Skill yang diminta</h2>
        <SkillList skills={job.skills} highlight={highlight} onHover={onHover} onPin={onPin} />
        <p className="m-0 text-[14px] leading-6 text-ink-2">
          <Link href="/">Isi profil skill</Link> untuk melihat skor kecocokan dan skill yang perlu kamu kejar untuk
          lowongan ini.
        </p>
      </Panel>
    );
  }
  if (gap.error) return <ErrorState error={gap.error} onRetry={gap.reload} />;
  const g = gap.data;
  if (!g) return <Skeleton className="h-[420px]" />;

  return (
    <Panel className="flex flex-col">
      <div className="flex items-start justify-between gap-4 border-b border-line p-6">
        <div className="flex flex-col gap-1.5">
          <h2 className="m-0 text-[16px] font-semibold">Gap untuk lowongan ini</h2>
          <p className="m-0 text-[13px] leading-5 text-muted">
            <span className="font-mono">{g.counts.match}</span> cukup · <span className="font-mono">{g.counts.upgrade}</span>{" "}
            naik level · <span className="font-mono">{g.counts.missing}</span> belum
          </p>
          <p className="m-0 text-[12px] leading-[18px] text-muted">
            Skill wajib diharapkan level {PROFICIENCY_LABEL[g.expected_level]}
            {g.job_level ? ` (lowongan ${LEVEL_LABEL[g.job_level]})` : ""}. Wajib berbobot 2, opsional 1.
          </p>
        </div>
        <MatchScore score={g.match_score} size="lg" />
      </div>

      {g.not_ai_role && (
        <div role="note" className="mx-6 mt-4 rounded-control bg-gap-soft px-4 py-3 text-[13px] leading-5 text-gap-strong">
          Lowongan ini sepertinya bukan role AI/ML. Gap tetap dihitung, tetapi angka permintaan pasar diambil dari
          lowongan AI Engineer.
        </div>
      )}
      {g.market.small_sample && g.market.total_jobs > 0 && (
        <div className="mx-6 mt-4">
          <SmallSampleWarning total={g.market.total_jobs} />
        </div>
      )}

      {(["missing", "upgrade", "match"] as SkillStatus[]).map((status) => {
        const items = g.skills.filter((s) => s.status === status);
        if (!items.length) return null;
        return (
          <section key={status} className="flex flex-col gap-1 border-b border-line px-6 py-4 last:border-0">
            <h3 className="eyebrow m-0 mb-1">
              {STATUS_LABEL[status]} · {items.length}
            </h3>
            {items.map((s) => (
              <GapRow key={s.skill_id} s={s} active={!!s.evidence && s.evidence === highlight} onHover={onHover} onPin={onPin} />
            ))}
          </section>
        );
      })}

      <div className="flex flex-col gap-3 border-t border-line p-6">
        <p className="m-0 text-[12px] leading-[18px] text-muted">
          Permintaan pasar: persentase dari <span className="font-mono">n = {g.market.total_jobs}</span> lowongan · snapshot{" "}
          {formatDate(g.market.snapshot_date)}
        </p>
        {g.counts.missing + g.counts.upgrade > 0 ? (
          <Button variant="primary" onClick={buildRoadmap} loading={building}>
            {building ? "Menyusun rencana…" : "Buat rencana belajar untuk lowongan ini"}
          </Button>
        ) : (
          <p className="m-0 text-[14px] text-compass-strong">Semua skill yang diminta sudah kamu kuasai.</p>
        )}
        {buildError !== undefined && <ErrorState error={buildError} title="Rencana belajar gagal dibuat" onRetry={buildRoadmap} />}
      </div>
    </Panel>
  );
}

function GapRow({
  s,
  active,
  onHover,
  onPin,
}: {
  s: JobGapSkill;
  active: boolean;
  onHover: (evidence: string | null) => void;
  onPin: (evidence: string) => void;
}) {
  const levelNote =
    s.status === "upgrade" && s.user_level && s.expected_level
      ? `levelmu ${PROFICIENCY_LABEL[s.user_level]}, diharapkan ${PROFICIENCY_LABEL[s.expected_level]}`
      : s.status === "match" && s.user_level
        ? `levelmu ${PROFICIENCY_LABEL[s.user_level]}`
        : null;
  return (
    <button
      type="button"
      disabled={!s.evidence}
      onMouseEnter={() => s.evidence && onHover(s.evidence)}
      onMouseLeave={() => onHover(null)}
      onFocus={() => s.evidence && onHover(s.evidence)}
      onBlur={() => onHover(null)}
      onClick={() => s.evidence && onPin(s.evidence)}
      aria-pressed={active}
      className={
        "grid w-full grid-cols-[minmax(0,1fr)_auto] items-center gap-3 rounded-chip px-2 py-1.5 text-left disabled:cursor-default " +
        (active ? "bg-sunken" : "enabled:hover:bg-sunken")
      }
    >
      <span className="flex min-w-0 flex-col">
        <span className="flex items-center gap-2 text-[14px] font-medium">
          <span className="truncate">{s.name}</span>
          <span className="shrink-0 text-[12px] font-normal text-muted">{s.requirement_type === "required" ? "wajib" : "opsional"}</span>
        </span>
        {levelNote && <span className="text-[12px] text-muted">{levelNote}</span>}
      </span>
      <span className="font-mono text-[12px] text-ink-2">{s.demand_pct != null ? formatPct(s.demand_pct) : "-"}</span>
    </button>
  );
}

function SkillList({
  skills,
  highlight,
  onHover,
  onPin,
}: {
  skills: JobSkill[];
  highlight: string | null;
  onHover: (evidence: string | null) => void;
  onPin: (evidence: string) => void;
}) {
  if (!skills.length) return <p className="m-0 text-[13px] text-muted">Tidak ada skill yang terdeteksi.</p>;
  return (
    <div className="flex flex-wrap gap-1.5">
      {skills.map((s) => (
        <button
          key={s.skill_id}
          type="button"
          disabled={!s.evidence}
          onFocus={() => s.evidence && onHover(s.evidence)}
          onBlur={() => onHover(null)}
          onClick={() => s.evidence && onPin(s.evidence)}
          className="rounded-chip disabled:cursor-default"
        >
          <SkillStatusChip
            required={s.requirement_type === "required"}
            active={!!s.evidence && s.evidence === highlight}
            onHover={(on) => s.evidence && onHover(on ? s.evidence : null)}
          >
            {s.name}
          </SkillStatusChip>
        </button>
      ))}
    </div>
  );
}

function Similar({ id }: { id: string }) {
  const similar = useAsync(() => api.similarJobs(id), [id]);
  if (!similar.data?.length) return null;
  return (
    <Panel className="flex flex-col">
      <h2 className="m-0 border-b border-line px-6 py-4 text-[16px] font-semibold">Lowongan serupa</h2>
      <ul className="m-0 list-none p-0">
        {similar.data.map((j) => (
          <li key={j.id} className="border-b border-line last:border-0">
            <Link href={`/jobs/${j.id}`} className="flex flex-col gap-0.5 px-6 py-3 no-underline hover:bg-sunken">
              <span className="text-[14px] font-medium text-ink">{j.title}</span>
              <span className="text-[12px] text-muted">
                {[j.company, j.location].filter(Boolean).join(" · ")}
                {(j.company || j.location) && " · "}
                <span className="font-mono">{j.shared_skills}</span> skill sama
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </Panel>
  );
}
