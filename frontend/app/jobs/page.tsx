"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { JobMeta, LEVEL_LABEL, MatchScore, SearchElsewhere, SkillStatusChip, WORK_TYPE_LABEL } from "@/components/job-bits";
import { Button, EmptyState, ErrorState, Field, Input, PageHeader, Panel, Select, Skeleton } from "@/components/ui";
import { api, hasSession, type JobListItem, type JobListParams } from "@/lib/api";
import { useAsync } from "@/lib/use-async";

const PAGE_SIZE = 20;

const SORT_LABEL = { match: "Paling cocok", newest: "Terbaru", gaps: "Gap wajib paling sedikit" } as const;

export default function JobsPage() {
  const [tab, setTab] = useState<"all" | "mine">("all");
  return (
    <main className="flex flex-col gap-8 p-6 md:px-12 md:py-10">
      <PageHeader
        title="Lowongan AI Engineer"
        meta="Lowongan dari sumber resmi yang sudah dianalisis skill-nya. Klik lowongan untuk melihat gap-mu terhadap lowongan itu."
        actions={
          <Link
            href="/jobs/new"
            className="inline-flex h-10 items-center rounded-control border border-compass bg-compass px-4 text-[14px] font-medium text-white no-underline hover:bg-compass-strong hover:text-white"
          >
            Analisis dari link
          </Link>
        }
      />
      <div role="tablist" aria-label="Daftar lowongan" className="flex gap-1 border-b border-line">
        {(
          [
            ["all", "Semua lowongan"],
            ["mine", "Lowongan saya"],
          ] as const
        ).map(([key, label]) => (
          <button
            key={key}
            role="tab"
            type="button"
            aria-selected={tab === key}
            onClick={() => setTab(key)}
            className={
              "-mb-px h-10 border-b-2 px-3 text-[14px] " +
              (tab === key ? "border-ink font-medium text-ink" : "border-transparent text-ink-2 hover:text-ink")
            }
          >
            {label}
          </button>
        ))}
      </div>
      {tab === "all" ? <AllJobs /> : <MyJobs />}
    </main>
  );
}

function useDebounced<T>(value: T, ms = 350): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return v;
}

function AllJobs() {
  const [q, setQ] = useState("");
  const [location, setLocation] = useState("");
  const [level, setLevel] = useState("");
  const [workType, setWorkType] = useState("");
  const [sort, setSort] = useState("");
  const [limit, setLimit] = useState(PAGE_SIZE);
  const dq = useDebounced(q);
  const dloc = useDebounced(location);

  const params: JobListParams = { q: dq, location: dloc, level, work_type: workType, sort, limit };
  const list = useAsync(() => api.jobs(params), [dq, dloc, level, workType, sort, limit]);
  const data = list.data;

  // Filter berubah: kembali ke halaman pertama.
  const resetPage = () => setLimit(PAGE_SIZE);

  return (
    <div className="flex flex-col gap-6">
      <div className="grid gap-4 md:grid-cols-[minmax(0,2fr)_minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)]">
        <Field id="q" label="Cari">
          <Input
            id="q"
            type="search"
            placeholder="judul, perusahaan, atau isi lowongan"
            value={q}
            onChange={(e) => {
              setQ(e.target.value);
              resetPage();
            }}
          />
        </Field>
        <Field id="loc" label="Lokasi">
          <Input
            id="loc"
            placeholder="Jakarta"
            value={location}
            onChange={(e) => {
              setLocation(e.target.value);
              resetPage();
            }}
          />
        </Field>
        <Field id="level" label="Level">
          <Select
            id="level"
            value={level}
            onChange={(e) => {
              setLevel(e.target.value);
              resetPage();
            }}
          >
            <option value="">Semua level</option>
            {Object.entries(LEVEL_LABEL).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </Select>
        </Field>
        <Field id="wt" label="Tipe kerja">
          <Select
            id="wt"
            value={workType}
            onChange={(e) => {
              setWorkType(e.target.value);
              resetPage();
            }}
          >
            <option value="">Semua</option>
            {Object.entries(WORK_TYPE_LABEL).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </Select>
        </Field>
        <Field id="sort" label="Urutkan">
          <Select id="sort" value={sort || data?.sort || ""} onChange={(e) => setSort(e.target.value)}>
            {(data?.has_profile ? (["match", "gaps", "newest"] as const) : (["newest"] as const)).map((k) => (
              <option key={k} value={k}>
                {SORT_LABEL[k]}
              </option>
            ))}
          </Select>
        </Field>
      </div>

      {data && !data.has_profile && (
        <p className="m-0 text-[13px] text-muted">
          <Link href="/">Isi profil skill</Link> untuk melihat skor kecocokan dan mengurutkan lowongan dari yang paling cocok.
        </p>
      )}

      {list.error ? (
        <ErrorState error={list.error} onRetry={list.reload} />
      ) : !data ? (
        <div className="flex flex-col gap-3">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-28" />
          ))}
        </div>
      ) : data.items.length === 0 ? (
        <EmptyState
          title={dq || dloc || level || workType ? "Tidak ada lowongan yang cocok dengan filter" : "Belum ada lowongan"}
          action={<SearchElsewhere query={dq} location={dloc} />}
        >
          Katalog hanya berisi lowongan yang teks lengkapnya sudah dianalisis. Kamu bisa mencari di situs lain lalu
          menempelkan link-nya di <Link href="/jobs/new">Analisis dari link</Link>.
        </EmptyState>
      ) : (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3 text-[13px] text-muted">
            <span>
              <span className="font-mono">{data.total}</span> lowongan
            </span>
            <SearchElsewhere query={dq} location={dloc} />
          </div>
          <ul className="m-0 flex list-none flex-col gap-3 p-0" aria-busy={list.loading || undefined}>
            {data.items.map((job) => (
              <JobCard key={job.id} job={job} />
            ))}
          </ul>
          {data.items.length < data.total && (
            <Button className="self-start" loading={list.loading} onClick={() => setLimit((l) => Math.min(l + PAGE_SIZE, 50))} disabled={limit >= 50}>
              {limit >= 50 ? "Persempit filter untuk melihat lainnya" : "Muat lebih banyak"}
            </Button>
          )}
        </>
      )}
    </div>
  );
}

function MyJobs() {
  const mine = useAsync(() => (hasSession() ? api.myJobs() : Promise.resolve([])), []);
  if (mine.error) return <ErrorState error={mine.error} onRetry={mine.reload} />;
  if (!mine.data) return <Skeleton className="h-28" />;
  if (mine.data.length === 0)
    return (
      <EmptyState
        title="Belum ada lowongan yang kamu tambahkan"
        action={
          <Link href="/jobs/new" className="text-[14px] font-medium">
            Analisis lowongan dari link →
          </Link>
        }
      >
        Tempel link lowongan dari situs mana pun. Lowongan yang kamu tambahkan hanya terlihat olehmu dan tidak ikut
        dihitung di statistik pasar.
      </EmptyState>
    );
  return (
    <ul className="m-0 flex list-none flex-col gap-3 p-0">
      {mine.data.map((job) => (
        <JobCard key={job.id} job={job} />
      ))}
    </ul>
  );
}

function JobCard({ job }: { job: JobListItem }) {
  const pending = job.extraction_status === "pending";
  return (
    <li>
      <Panel as="div" className="relative flex gap-6 p-5 hover:border-line-strong">
        <div className="flex min-w-0 flex-1 flex-col gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <Link href={`/jobs/${job.id}`} className="text-[16px] font-semibold text-ink no-underline after:absolute after:inset-0 hover:underline">
              {job.title}
            </Link>
            {job.visibility === "private" && <span className="eyebrow">pribadi</span>}
            {job.listing_status === "expired" && <span className="eyebrow text-gap-strong">ditutup</span>}
          </div>
          <JobMeta job={job} />
          {pending ? (
            <span className="text-[13px] text-muted">Skill sedang dianalisis…</span>
          ) : job.extraction_status === "failed" ? (
            <span className="text-[13px] text-error">Analisis gagal</span>
          ) : (
            <div className="flex flex-wrap items-center gap-1.5">
              {job.top_skills.map((s) => (
                <SkillStatusChip key={s.skill_id} status={s.status} required={s.requirement_type === "required"}>
                  {s.name}
                </SkillStatusChip>
              ))}
              {job.skill_count > job.top_skills.length && (
                <span className="text-[13px] text-muted">+{job.skill_count - job.top_skills.length} skill</span>
              )}
            </div>
          )}
        </div>
        <div className="flex shrink-0 flex-col items-end justify-between gap-2">
          <MatchScore score={job.match_score} />
          {job.missing_required != null && (
            <span className="text-[12px] text-muted">
              <span className="font-mono">{job.missing_required}</span> skill wajib belum
            </span>
          )}
        </div>
      </Panel>
    </li>
  );
}
