"use client";

import { useState } from "react";
import { JobForm, changedFields, toFormState, type JobFormState } from "@/components/admin-job-form";
import { Button, Chip, EmptyState, ErrorState, Input, Panel, Skeleton } from "@/components/ui";
import {
  EXTRACTION_STATUSES,
  type AdminApi,
  type AdminJobDetail,
  type AdminJobList,
  type AdminJobSummary,
  type ExtractionStatus,
} from "@/lib/admin-api";
import { ApiError, formatDate } from "@/lib/api";
import { useAsync } from "@/lib/use-async";

const PAGE = 50;

export const STATUS_LABEL: Record<ExtractionStatus, string> = {
  review: "Perlu review",
  failed: "Gagal",
  pending: "Antre",
  done: "Selesai",
};

// Bentuk penanda ikut membawa arti: lingkaran kosong (antre), penuh hijau (selesai), segitiga (review/gagal).
export function ExtractionBadge({ status }: { status: ExtractionStatus }) {
  const cls = {
    done: "bg-compass-soft text-compass-strong",
    pending: "border border-line-strong text-ink-2",
    review: "bg-gap-soft text-gap-strong",
    failed: "bg-[#F6E3E1] text-error",
  }[status];
  const mark = { done: "●", pending: "○", review: "▲", failed: "✕" }[status];
  return (
    <span className={`inline-flex h-6 shrink-0 items-center gap-1.5 rounded-chip px-2 text-[12px] font-medium ${cls}`}>
      <span aria-hidden className="text-[9px]">
        {mark}
      </span>
      {STATUS_LABEL[status]}
    </span>
  );
}

export function JobsTab({
  api,
  list,
  params,
  onParams,
  selected,
  onSelect,
  onChanged,
}: {
  api: AdminApi;
  list: { data?: AdminJobList; error: unknown; loading: boolean; reload: () => void };
  params: { status: string; q: string; offset: number };
  onParams: (p: { status: string; q: string; offset: number }) => void;
  selected: string | null;
  onSelect: (id: string | null) => void;
  onChanged: () => void;
}) {
  const [query, setQuery] = useState(params.q);
  const data = list.data;
  const all = data ? Object.values(data.counts).reduce((a, b) => a + (b ?? 0), 0) : 0;

  const filters: { value: string; label: string; n: number }[] = [
    { value: "", label: "Semua", n: all },
    ...EXTRACTION_STATUSES.map((s) => ({ value: s, label: STATUS_LABEL[s], n: data?.counts[s] ?? 0 })),
  ];

  return (
    <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(0,600px)]">
      <div className="flex min-w-0 flex-col gap-4">
        <div className="flex flex-wrap items-center gap-2" role="group" aria-label="Filter status">
          {filters.map((f) => (
            <button
              key={f.value}
              type="button"
              aria-pressed={params.status === f.value}
              onClick={() => onParams({ ...params, status: f.value, offset: 0 })}
              className={
                "inline-flex h-8 items-center gap-2 rounded-control border px-3 text-[13px] " +
                (params.status === f.value
                  ? "border-ink bg-ink font-medium text-white"
                  : "border-line-strong bg-surface text-ink-2 hover:bg-sunken")
              }
            >
              {f.label}
              <span className="font-mono text-[12px] opacity-80">{f.n}</span>
            </button>
          ))}
        </div>
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            onParams({ ...params, q: query.trim(), offset: 0 });
          }}
        >
          <label htmlFor="job-search" className="sr-only">
            Cari judul atau perusahaan
          </label>
          <Input id="job-search" placeholder="Cari judul atau perusahaan" value={query} onChange={(e) => setQuery(e.target.value)} />
          <Button type="submit">Cari</Button>
        </form>

        {list.error ? (
          <ErrorState error={list.error} onRetry={list.reload} />
        ) : !data ? (
          <div className="flex flex-col gap-2">
            {Array.from({ length: 6 }, (_, i) => (
              <Skeleton key={i} className="h-16" />
            ))}
          </div>
        ) : data.items.length === 0 ? (
          <EmptyState title={all === 0 ? "Belum ada lowongan" : "Tidak ada lowongan yang cocok"}>
            {all === 0
              ? "Tambahkan lowongan lewat tab Tambah lowongan atau skrip add_job.py."
              : "Ubah filter status atau kata kunci pencarian."}
          </EmptyState>
        ) : (
          <>
            <Panel as="div" className="divide-y divide-line overflow-hidden">
              {data.items.map((job) => (
                <JobRow key={job.id} job={job} selected={job.id === selected} onClick={() => onSelect(job.id)} />
              ))}
            </Panel>
            <div className="flex items-center justify-between gap-3 text-[13px] text-muted">
              <span className="font-mono">
                {params.offset + 1}–{params.offset + data.items.length} dari {data.total}
              </span>
              <div className="flex gap-2">
                <Button
                  size="sm"
                  disabled={params.offset === 0}
                  onClick={() => onParams({ ...params, offset: Math.max(0, params.offset - PAGE) })}
                >
                  Sebelumnya
                </Button>
                <Button
                  size="sm"
                  disabled={params.offset + PAGE >= data.total}
                  onClick={() => onParams({ ...params, offset: params.offset + PAGE })}
                >
                  Berikutnya
                </Button>
              </div>
            </div>
          </>
        )}
      </div>

      <div className="min-w-0 xl:sticky xl:top-6">
        {selected ? (
          <JobDetailPanel key={selected} api={api} id={selected} onSelect={onSelect} onChanged={onChanged} />
        ) : (
          <EmptyState title="Pilih lowongan">
            Detail, skill hasil ekstraksi beserta kutipan buktinya, dan form edit tampil di sini.
          </EmptyState>
        )}
      </div>
    </div>
  );
}

function JobRow({ job, selected, onClick }: { job: AdminJobSummary; selected: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={selected}
      className={"flex w-full flex-col gap-1.5 px-4 py-3 text-left hover:bg-sunken " + (selected ? "bg-sunken" : "")}
    >
      <span className="flex items-start justify-between gap-3">
        <span className="min-w-0">
          <span className="block truncate text-[15px] font-medium text-ink">{job.title}</span>
          <span className="block truncate text-[13px] text-muted">
            {[job.company, job.source_name, job.role].filter(Boolean).join(" · ")}
          </span>
        </span>
        <ExtractionBadge status={job.extraction_status} />
      </span>
      <span className="flex flex-wrap gap-x-4 gap-y-1 font-mono text-[12px] text-muted">
        <span>{job.skill_count} skill</span>
        {job.unmapped_count > 0 && <span className="text-gap-strong">{job.unmapped_count} tak terpetakan</span>}
        {job.visibility === "private" && <span>privat · {job.origin}</span>}
        {job.text_completeness === "snippet" && <span>cuplikan</span>}
        <span>diubah {formatDate(job.updated_at)}</span>
      </span>
    </button>
  );
}

function JobDetailPanel({
  api,
  id,
  onSelect,
  onChanged,
}: {
  api: AdminApi;
  id: string;
  onSelect: (id: string | null) => void;
  onChanged: () => void;
}) {
  const detail = useAsync(() => api.job(id), [id]);
  if (detail.error) return <ErrorState error={detail.error} onRetry={detail.reload} title="Lowongan gagal dimuat" />;
  if (!detail.data) return <Skeleton className="h-[480px]" />;
  const job = detail.data;
  return (
    <JobEditor
      key={job.updated_at}
      api={api}
      job={job}
      onSelect={onSelect}
      onChanged={() => {
        detail.reload();
        onChanged();
      }}
    />
  );
}

function JobEditor({
  api,
  job,
  onSelect,
  onChanged,
}: {
  api: AdminApi;
  job: AdminJobDetail;
  onSelect: (id: string | null) => void;
  onChanged: () => void;
}) {
  const initial = toFormState(job);
  const [form, setForm] = useState<JobFormState>(initial);
  const [busy, setBusy] = useState<"save" | "process" | "delete" | null>(null);
  const [error, setError] = useState<ApiError | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const patch = changedFields(initial, form);
  const dirty = Object.keys(patch).length > 0;

  async function run(kind: "save" | "process" | "delete", fn: () => Promise<string | null>) {
    setBusy(kind);
    setError(null);
    setNotice(null);
    try {
      const msg = await fn();
      setNotice(msg);
      onChanged();
    } catch (e) {
      setError(e instanceof ApiError ? e : new ApiError(0, "error", "Terjadi kesalahan yang tidak terduga."));
    } finally {
      setBusy(null);
    }
  }

  const queued = (ok: boolean) =>
    ok ? "Ekstraksi ulang dimulai. Muat ulang beberapa saat lagi." : "Tersimpan, tetapi ai-service tidak bisa dihubungi. Coba Proses ulang nanti.";

  return (
    <Panel className="flex flex-col gap-6 p-6">
      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <ExtractionBadge status={job.extraction_status} />
          <span className="font-mono text-[12px] text-muted">
            {job.origin} · {job.visibility} · {job.text_completeness} · dikumpulkan {formatDate(job.collected_at)}
          </span>
        </div>
        <h2 className="m-0 text-[18px] leading-[26px] font-semibold">{job.title}</h2>
        {job.source_url && (
          <a href={job.source_url} target="_blank" rel="noreferrer noopener" className="truncate text-[13px]">
            {job.source_url}
          </a>
        )}
        {job.extraction_error && (
          <p role="note" className="m-0 rounded-control bg-gap-soft px-3 py-2 text-[13px] leading-5 text-gap-strong">
            {job.extraction_error}
          </p>
        )}
      </div>

      <section className="flex flex-col gap-3">
        <h3 className="m-0 font-mono text-[12px] tracking-[0.06em] text-muted uppercase">
          Skill terpetakan · {job.skills.length}
        </h3>
        {job.skills.length === 0 ? (
          <p className="m-0 text-[14px] text-ink-2">Belum ada skill terpetakan.</p>
        ) : (
          <ul className="m-0 flex list-none flex-col gap-2 p-0">
            {job.skills.map((s) => (
              <li key={s.skill_id} className="flex flex-col gap-1">
                <span className="flex flex-wrap items-center gap-2">
                  <Chip>{s.name}</Chip>
                  <span className="text-[12px] text-muted">{s.requirement_type === "required" ? "wajib" : "nilai plus"}</span>
                </span>
                {s.evidence ? (
                  <q className="font-mono text-[12px] leading-[18px] text-ink-2">{s.evidence}</q>
                ) : (
                  <span className="text-[12px] text-muted">tanpa kutipan bukti</span>
                )}
              </li>
            ))}
          </ul>
        )}
        {job.unmapped.length > 0 && (
          <>
            <h3 className="m-0 mt-2 font-mono text-[12px] tracking-[0.06em] text-muted uppercase">
              Tak terpetakan · {job.unmapped.length}
            </h3>
            <ul className="m-0 flex list-none flex-wrap gap-2 p-0">
              {job.unmapped.map((u) => (
                <li key={u.id}>
                  <Chip kind={u.status === "pending" ? "gap" : "neutral"}>
                    {u.raw_name}
                    {u.status !== "pending" && <span className="font-normal text-muted">· {u.status}</span>}
                  </Chip>
                </li>
              ))}
            </ul>
            <p className="m-0 text-[12px] text-muted">Petakan atau abaikan di tab Skill tak terpetakan.</p>
          </>
        )}
      </section>

      <form
        className="flex flex-col gap-4 border-t border-line pt-6"
        onSubmit={(e) => {
          e.preventDefault();
          run("save", async () => {
            const r = await api.updateJob(job.id, patch);
            return "raw_text" in patch ? queued(r.processing_queued) : "Perubahan tersimpan.";
          });
        }}
      >
        <JobForm idPrefix={`edit-${job.id}`} value={form} onChange={setForm} errors={error?.fields} />
        {"raw_text" in patch && (
          <p role="note" className="m-0 text-[13px] text-gap-strong">
            Teks berubah: lowongan kembali ke antrean dan skill-nya diganti hasil ekstraksi ulang.
          </p>
        )}
        <Feedback error={error} notice={notice} onOpen={(existing) => onSelect(existing)} />
        <div className="flex flex-wrap items-center gap-3">
          <Button type="submit" variant="primary" disabled={!dirty} loading={busy === "save"}>
            Simpan perubahan
          </Button>
          <Button type="button" disabled={dirty} loading={busy === "process"} onClick={() =>
            run("process", async () => queued((await api.processJob(job.id)).processing_queued))
          }>
            Proses ulang
          </Button>
          {dirty && (
            <Button type="button" variant="ghost" onClick={() => setForm(initial)}>
              Batalkan edit
            </Button>
          )}
          <span className="flex-1" />
          {confirmDelete ? (
            <span className="flex items-center gap-2 text-[13px]">
              Hapus permanen?
              <Button
                type="button"
                size="sm"
                className="border-error text-error"
                loading={busy === "delete"}
                onClick={async () => {
                  setBusy("delete");
                  setError(null);
                  try {
                    await api.deleteJob(job.id);
                    onSelect(null);
                    onChanged();
                  } catch (e) {
                    setError(e instanceof ApiError ? e : new ApiError(0, "error", "Gagal menghapus."));
                    setBusy(null);
                  }
                }}
              >
                Ya, hapus
              </Button>
              <Button type="button" size="sm" variant="ghost" onClick={() => setConfirmDelete(false)}>
                Batal
              </Button>
            </span>
          ) : (
            <Button type="button" variant="ghost" className="text-error" onClick={() => setConfirmDelete(true)}>
              Hapus
            </Button>
          )}
        </div>
      </form>

      <p className="m-0 border-t border-line pt-4 font-mono text-[12px] text-muted">
        dibuat {formatDate(job.created_at)} · id {job.id}
      </p>
    </Panel>
  );
}

export function Feedback({
  error,
  notice,
  onOpen,
}: {
  error: ApiError | null;
  notice: string | null;
  onOpen?: (existingId: string) => void;
}) {
  if (error) {
    const fieldErrors = error.fields ? Object.keys(error.fields).length : 0;
    return (
      <div role="alert" className="flex flex-wrap items-center gap-3 text-[13px] text-error">
        <span>{fieldErrors ? `Periksa ${fieldErrors} field yang ditandai.` : error.message}</span>
        {error.existingId && onOpen && (
          <Button type="button" size="sm" onClick={() => onOpen(error.existingId!)}>
            Buka lowongan yang sudah ada
          </Button>
        )}
      </div>
    );
  }
  if (notice) {
    return (
      <p role="status" className="m-0 text-[13px] text-compass-strong">
        {notice}
      </p>
    );
  }
  return null;
}
