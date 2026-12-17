"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { SearchElsewhere } from "@/components/job-bits";
import { Button, ErrorState, Field, Input, PageHeader, Panel } from "@/components/ui";
import { api, ApiError, type LinkPreview } from "@/lib/api";

const MIN_TEXT = 300;

export default function NewJobPage() {
  const router = useRouter();
  const [url, setUrl] = useState("");
  const [checking, setChecking] = useState(false);
  const [preview, setPreview] = useState<LinkPreview | null>(null);
  const [error, setError] = useState<unknown>();

  const [title, setTitle] = useState("");
  const [company, setCompany] = useState("");
  const [location, setLocation] = useState("");
  const [rawText, setRawText] = useState("");
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<unknown>();

  async function check(e: FormEvent) {
    e.preventDefault();
    setChecking(true);
    setError(undefined);
    setPreview(null);
    setSaveError(undefined);
    try {
      const p = await api.previewLink(url.trim());
      setPreview(p);
      setTitle(p.title ?? "");
      setCompany(p.company ?? "");
      setLocation(p.location ?? "");
      setRawText(p.raw_text ?? "");
    } catch (err) {
      setError(err);
    } finally {
      setChecking(false);
    }
  }

  async function save(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setSaveError(undefined);
    try {
      const res = await api.createFromLink({
        url: url.trim(),
        title: title.trim(),
        company: company.trim() || null,
        location: location.trim() || null,
        raw_text: rawText,
      });
      router.push(`/jobs/${res.job_id}`);
    } catch (err) {
      setSaveError(err);
      setSaving(false);
    }
  }

  const urlError = error instanceof ApiError ? error.fields?.url : undefined;
  const fields = saveError instanceof ApiError ? (saveError.fields ?? {}) : {};
  const textLen = rawText.trim().length;

  return (
    <main className="flex max-w-3xl flex-col gap-8 p-6 md:px-12 md:py-10">
      <Link href="/jobs" className="text-[13px]">
        ← Semua lowongan
      </Link>
      <PageHeader
        title="Analisis lowongan dari link"
        meta="Tempel link lowongan yang kamu temukan. Lowongan ini hanya terlihat olehmu dan tidak dihitung di statistik pasar."
      />

      <form onSubmit={check} className="flex flex-col gap-3">
        <Field id="url" label="Link lowongan" error={urlError} hint="Link https ke halaman lowongan, misalnya halaman karier perusahaan.">
          <div className="flex gap-3">
            <Input
              id="url"
              type="url"
              inputMode="url"
              required
              placeholder="https://"
              value={url}
              invalid={!!urlError}
              onChange={(e) => {
                setUrl(e.target.value);
                setPreview(null);
              }}
            />
            <Button type="submit" variant={preview ? "secondary" : "primary"} loading={checking}>
              {checking ? "Memeriksa…" : "Periksa link"}
            </Button>
          </div>
        </Field>
        {error !== undefined && !urlError && <ErrorState error={error} title="Link gagal diperiksa" />}
      </form>

      {preview?.mode === "existing" && preview.existing_job_id && (
        <Panel className="flex flex-col items-start gap-3 p-6">
          <div className="text-[15px] font-semibold">Lowongan ini sudah ada</div>
          <p className="m-0 text-[14px] text-ink-2">Link yang sama sudah pernah dianalisis, jadi tidak perlu ditambahkan lagi.</p>
          <Link href={`/jobs/${preview.existing_job_id}`} className="text-[14px] font-medium">
            Buka analisisnya →
          </Link>
        </Panel>
      )}

      {preview && preview.mode !== "existing" && (
        <form onSubmit={save} className="flex flex-col gap-5">
          {preview.mode === "paste" && (
            <div role="note" className="rounded-control bg-gap-soft px-4 py-3 text-[13px] leading-5 text-gap-strong">
              {preview.reason === "blocked" ? (
                <>
                  {preview.source_name} tidak mengizinkan halamannya diambil otomatis. Buka lowongannya, salin seluruh
                  teks deskripsinya, lalu tempel di bawah.
                </>
              ) : (
                <>{preview.message ?? "Halaman tidak bisa diambil."} Salin teks lowongan dari halamannya lalu tempel di bawah.</>
              )}{" "}
              <a href={preview.url} target="_blank" rel="noopener noreferrer" className="font-medium text-gap-strong">
                Buka halaman ↗
              </a>
            </div>
          )}
          {preview.mode === "fetched" && (
            <p className="m-0 text-[13px] text-muted">
              Teks berhasil diambil dari {preview.source_name}. Periksa dan rapikan bila perlu sebelum dianalisis.
            </p>
          )}

          <div className="grid gap-4 md:grid-cols-3">
            <div className="md:col-span-3">
              <Field id="title" label="Judul lowongan" error={fields.title}>
                <Input id="title" required value={title} invalid={!!fields.title} onChange={(e) => setTitle(e.target.value)} />
              </Field>
            </div>
            <div className="md:col-span-2">
              <Field id="company" label="Perusahaan" error={fields.company}>
                <Input id="company" value={company} onChange={(e) => setCompany(e.target.value)} />
              </Field>
            </div>
            <Field id="location" label="Lokasi" error={fields.location}>
              <Input id="location" value={location} onChange={(e) => setLocation(e.target.value)} />
            </Field>
          </div>

          <Field
            id="raw_text"
            label="Teks lowongan"
            error={fields.raw_text}
            hint={`Deskripsi dan kualifikasi lengkap. ${textLen} karakter${textLen < MIN_TEXT ? `, minimal ${MIN_TEXT}` : ""}.`}
          >
            <textarea
              id="raw_text"
              required
              rows={14}
              value={rawText}
              onChange={(e) => setRawText(e.target.value)}
              aria-invalid={!!fields.raw_text || undefined}
              className="w-full rounded-control border border-line-strong bg-surface px-3 py-2 text-[14px] leading-6 text-ink focus:border-compass focus:ring-[3px] focus:ring-compass-soft focus:outline-none"
            />
          </Field>

          {saveError !== undefined && Object.keys(fields).length === 0 && (
            <ErrorState
              error={saveError}
              title={saveError instanceof ApiError && saveError.code === "quota_exceeded" ? "Batas harian tercapai" : "Lowongan gagal disimpan"}
            />
          )}

          <div className="flex items-center gap-3">
            <Button type="submit" variant="primary" loading={saving} disabled={textLen < MIN_TEXT || !title.trim()}>
              {saving ? "Menyimpan…" : "Analisis lowongan ini"}
            </Button>
            <span className="text-[12px] text-muted">Maksimal 10 lowongan baru per hari.</span>
          </div>
        </form>
      )}

      <div className="border-t border-line pt-6">
        <SearchElsewhere query="AI Engineer" />
      </div>
    </main>
  );
}
