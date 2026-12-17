"use client";

import { useMemo, useState, useSyncExternalStore } from "react";
import { ImportTab } from "@/components/admin-import";
import { JobsTab } from "@/components/admin-jobs";
import { UnmappedTab } from "@/components/admin-unmapped";
import { Button, Field, Input, PageHeader, Panel, Skeleton } from "@/components/ui";
import { adminApi, isUnauthorized, readAdminToken, writeAdminToken } from "@/lib/admin-api";
import { useAsync } from "@/lib/use-async";

// Token admin disimpan di sessionStorage; store kecil ini memberi tahu halaman saat token berubah.
const listeners = new Set<() => void>();
const tokenStore = {
  subscribe(fn: () => void) {
    listeners.add(fn);
    return () => listeners.delete(fn);
  },
  set(token: string | null) {
    writeAdminToken(token);
    listeners.forEach((fn) => fn());
  },
};

export default function AdminPage() {
  // null saat render server: halaman belum tahu apakah token tersimpan.
  const token = useSyncExternalStore(tokenStore.subscribe, readAdminToken, () => null);
  if (token === null) {
    return (
      <main className="p-6 md:px-12 md:py-10">
        <Skeleton className="h-40 max-w-[480px]" />
      </main>
    );
  }
  if (!token) return <TokenGate onSubmit={tokenStore.set} />;
  return <AdminConsole token={token} onLogout={() => tokenStore.set(null)} />;
}

function TokenGate({ onSubmit, rejected }: { onSubmit: (token: string) => void; rejected?: boolean }) {
  const [value, setValue] = useState("");
  return (
    <main className="flex flex-col gap-8 p-6 md:px-12 md:py-10">
      <PageHeader title="Admin lowongan" />
      <Panel className="flex max-w-[480px] flex-col gap-4 p-6">
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            if (value.trim()) onSubmit(value.trim());
          }}
        >
          <Field
            id="admin-token"
            label="Token admin"
            hint="Nilai ADMIN_TOKEN di backend. Disimpan hanya untuk tab ini."
            error={rejected ? "Token ditolak backend. Periksa lagi nilainya." : undefined}
          >
            <Input
              id="admin-token"
              type="password"
              autoComplete="off"
              value={value}
              onChange={(e) => setValue(e.target.value)}
              invalid={rejected}
            />
          </Field>
          <div>
            <Button type="submit" variant="primary" disabled={!value.trim()}>
              Masuk
            </Button>
          </div>
        </form>
      </Panel>
    </main>
  );
}

type Tab = "jobs" | "unmapped" | "import";
const TABS: { id: Tab; label: string }[] = [
  { id: "jobs", label: "Lowongan" },
  { id: "unmapped", label: "Skill tak terpetakan" },
  { id: "import", label: "Tambah lowongan" },
];

function AdminConsole({ token, onLogout }: { token: string; onLogout: () => void }) {
  const api = useMemo(() => adminApi(token), [token]);
  const [tab, setTab] = useState<Tab>("jobs");
  const [params, setParams] = useState({ status: "review", q: "", offset: 0 });
  const [selected, setSelected] = useState<string | null>(null);
  const list = useAsync(() => api.jobs({ ...params, limit: 50 }), [token, params.status, params.q, params.offset]);

  if (isUnauthorized(list.error)) return <TokenGate rejected onSubmit={(t) => tokenStore.set(t)} />;

  const data = list.data;
  const pct = data ? Math.min(100, Math.round((data.market_jobs / data.target) * 100)) : 0;

  const open = (id: string) => {
    setTab("jobs");
    setParams({ status: "", q: "", offset: 0 });
    setSelected(id);
  };

  return (
    <main className="flex flex-col gap-8 p-6 md:px-12 md:py-10">
      <PageHeader
        title="Admin lowongan"
        meta="Review hasil ekstraksi, perbaiki data lowongan, dan petakan skill baru ke taxonomy."
        actions={
          <Button variant="ghost" size="sm" onClick={onLogout}>
            Keluar
          </Button>
        }
      />

      <div className="flex max-w-[560px] flex-col gap-2">
        <div className="flex items-baseline justify-between gap-4 text-[13px]">
          <span className="text-ink-2">Lowongan pasar (publik, teks lengkap, selesai diekstrak)</span>
          <span className="font-mono">
            {data ? data.market_jobs : "–"} / {data ? data.target : 100}
          </span>
        </div>
        <div
          className="flex h-2 rounded-[2px] bg-sunken"
          role="progressbar"
          aria-label="Lowongan pasar menuju target"
          aria-valuemin={0}
          aria-valuemax={data?.target ?? 100}
          aria-valuenow={data?.market_jobs ?? 0}
        >
          <span className="rounded-[2px] bg-compass" style={{ width: `${pct}%` }} />
        </div>
      </div>

      <div role="tablist" aria-label="Bagian admin" className="flex gap-1 overflow-x-auto border-b border-line">
        {TABS.map((t) => (
          <button
            key={t.id}
            role="tab"
            type="button"
            aria-selected={tab === t.id}
            onClick={() => setTab(t.id)}
            className={
              "-mb-px h-10 shrink-0 border-b-2 px-3 text-[14px] " +
              (tab === t.id ? "border-compass font-medium text-ink" : "border-transparent text-ink-2 hover:text-ink")
            }
          >
            {t.label}
            {t.id === "jobs" && data?.counts.review ? (
              <span className="ml-2 font-mono text-[12px] text-gap-strong">{data.counts.review} review</span>
            ) : null}
          </button>
        ))}
      </div>

      <div role="tabpanel">
        {tab === "jobs" && (
          <JobsTab
            api={api}
            list={list}
            params={params}
            onParams={setParams}
            selected={selected}
            onSelect={setSelected}
            onChanged={list.reload}
          />
        )}
        {tab === "unmapped" && <UnmappedTab api={api} onChanged={list.reload} />}
        {tab === "import" && <ImportTab api={api} onCreated={list.reload} onOpen={open} />}
      </div>
    </main>
  );
}
