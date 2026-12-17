"use client";

import { useState } from "react";
import { Feedback } from "@/components/admin-jobs";
import { Button, EmptyState, ErrorState, Panel, Select, Skeleton } from "@/components/ui";
import type { AdminApi, UnmappedGroup } from "@/lib/admin-api";
import { ApiError, api as publicApi, type Skill } from "@/lib/api";
import { useAsync } from "@/lib/use-async";

export function UnmappedTab({ api, onChanged }: { api: AdminApi; onChanged: () => void }) {
  const [status, setStatus] = useState<"pending" | "ignored" | "mapped">("pending");
  const groups = useAsync(() => api.unmapped(status), [status]);
  const skills = useAsync(() => publicApi.skills(), []);

  return (
    <div className="flex max-w-[960px] flex-col gap-4">
      <p className="m-0 max-w-[720px] text-[14px] leading-6 text-ink-2">
        Nama skill dari lowongan yang tidak cocok dengan taxonomy. Memetakan sebuah nama menambahkan skill itu ke semua
        lowongan yang menyebutnya. Alias yang ditambahkan di sini ikut terhapus saat taxonomy di-seed ulang, jadi tulis
        juga ke <code className="font-mono text-[13px]">data/taxonomy/skills.yaml</code>.
      </p>
      <div className="flex gap-2" role="group" aria-label="Status">
        {(["pending", "ignored", "mapped"] as const).map((s) => (
          <button
            key={s}
            type="button"
            aria-pressed={status === s}
            onClick={() => setStatus(s)}
            className={
              "h-8 rounded-control border px-3 text-[13px] " +
              (status === s ? "border-ink bg-ink font-medium text-white" : "border-line-strong bg-surface text-ink-2 hover:bg-sunken")
            }
          >
            {{ pending: "Menunggu", ignored: "Diabaikan", mapped: "Dipetakan" }[s]}
          </button>
        ))}
      </div>

      {groups.error ? (
        <ErrorState error={groups.error} onRetry={groups.reload} />
      ) : !groups.data ? (
        <Skeleton className="h-64" />
      ) : groups.data.length === 0 ? (
        <EmptyState title={status === "pending" ? "Tidak ada skill yang menunggu" : "Daftar kosong"}>
          {status === "pending" ? "Semua skill hasil ekstraksi sudah cocok dengan taxonomy atau sudah ditangani." : undefined}
        </EmptyState>
      ) : (
        <Panel as="div" className="divide-y divide-line">
          {groups.data.map((g) => (
            <UnmappedRow
              key={g.raw_name.toLowerCase()}
              group={g}
              actionable={status === "pending"}
              skills={skills.data ?? []}
              api={api}
              onDone={() => {
                groups.reload();
                onChanged();
              }}
            />
          ))}
        </Panel>
      )}
    </div>
  );
}

function UnmappedRow({
  group,
  actionable,
  skills,
  api,
  onDone,
}: {
  group: UnmappedGroup;
  actionable: boolean;
  skills: Skill[];
  api: AdminApi;
  onDone: () => void;
}) {
  const [skillId, setSkillId] = useState("");
  const [alias, setAlias] = useState(true);
  const [busy, setBusy] = useState<"map" | "ignore" | null>(null);
  const [error, setError] = useState<ApiError | null>(null);
  const id = `map-${group.raw_name.toLowerCase().replace(/[^a-z0-9]+/g, "-")}`;

  async function resolve(action: "map" | "ignore") {
    setBusy(action);
    setError(null);
    try {
      await api.resolve({
        raw_name: group.raw_name,
        action,
        ...(action === "map" ? { skill_id: Number(skillId), add_alias: alias } : {}),
      });
      onDone();
    } catch (e) {
      setError(e instanceof ApiError ? e : new ApiError(0, "error", "Terjadi kesalahan yang tidak terduga."));
      setBusy(null);
    }
  }

  return (
    <div className="grid gap-3 px-4 py-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,420px)] lg:items-center">
      <div className="flex min-w-0 flex-col gap-1">
        <span className="text-[15px] font-medium">{group.raw_name}</span>
        <span className="font-mono text-[12px] text-muted">
          {group.job_count} lowongan · {group.required_count} wajib
        </span>
        {group.sample_evidence && (
          <q className="truncate font-mono text-[12px] leading-[18px] text-ink-2">{group.sample_evidence}</q>
        )}
      </div>
      {actionable && (
        <div className="flex flex-col gap-2">
          <div className="flex gap-2">
            <label htmlFor={id} className="sr-only">
              Petakan {group.raw_name} ke skill
            </label>
            <Select id={id} value={skillId} onChange={(e) => setSkillId(e.target.value)} className="h-8 text-[13px]">
              <option value="">Pilih skill…</option>
              {skills.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </Select>
            <Button size="sm" variant="secondary" disabled={!skillId} loading={busy === "map"} onClick={() => resolve("map")}>
              Petakan
            </Button>
            <Button size="sm" variant="ghost" loading={busy === "ignore"} onClick={() => resolve("ignore")}>
              Abaikan
            </Button>
          </div>
          <label className="flex items-center gap-2 text-[13px] text-ink-2">
            <input type="checkbox" checked={alias} onChange={(e) => setAlias(e.target.checked)} className="accent-compass" />
            Tambahkan sebagai alias untuk ekstraksi berikutnya
          </label>
          <Feedback error={error} notice={null} />
        </div>
      )}
    </div>
  );
}
