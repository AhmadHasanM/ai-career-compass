"use client";

import { useState } from "react";
import { EMPTY_JOB_FORM, JobForm, type JobFormState } from "@/components/admin-job-form";
import { Feedback } from "@/components/admin-jobs";
import { Button, Panel } from "@/components/ui";
import type { AdminApi } from "@/lib/admin-api";
import { ApiError } from "@/lib/api";

// Impor cepat: admin menempel teks lowongan yang dibuka sendiri di situs sumber.
export function ImportTab({ api, onCreated, onOpen }: { api: AdminApi; onCreated: (id: string) => void; onOpen: (id: string) => void }) {
  const [form, setForm] = useState<JobFormState>(EMPTY_JOB_FORM);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<ApiError | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  async function submit() {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const body = Object.fromEntries(Object.entries(form).map(([k, v]) => [k, v.trim() || null]));
      const job = await api.createJob(body);
      setForm({ ...EMPTY_JOB_FORM, source_name: form.source_name });
      setNotice(
        job.processing_queued
          ? `"${job.title}" tersimpan dan sedang diekstrak.`
          : `"${job.title}" tersimpan, tetapi ai-service tidak bisa dihubungi. Proses ulang dari tab Lowongan.`,
      );
      onCreated(job.id);
    } catch (e) {
      setError(e instanceof ApiError ? e : new ApiError(0, "error", "Terjadi kesalahan yang tidak terduga."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Panel className="flex max-w-[760px] flex-col gap-6 p-6">
      <div className="flex flex-col gap-1">
        <h2 className="m-0 text-[18px] leading-[26px] font-semibold">Tambah lowongan</h2>
        <p className="m-0 text-[14px] leading-6 text-ink-2">
          Buka lowongan di situs sumbernya, lalu salin judul, link, dan teks lengkapnya ke sini. Link yang sama dengan
          lowongan yang sudah ada (termasuk varian dengan parameter tracking) ditolak sebagai duplikat.
        </p>
      </div>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <JobForm idPrefix="import" value={form} onChange={setForm} errors={error?.fields} rawTextRows={16} />
        <Feedback error={error} notice={notice} onOpen={onOpen} />
        <div>
          <Button type="submit" variant="primary" loading={busy}>
            Simpan dan ekstrak
          </Button>
        </div>
      </form>
    </Panel>
  );
}
