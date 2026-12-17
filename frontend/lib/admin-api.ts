// Client endpoint admin (X-Admin-Token). Token hanya disimpan di sessionStorage tab ini.
import { API_URL, ApiError, fetchWithTimeout, toApiError } from "@/lib/api";

const TOKEN_KEY = "acc.admin_token";

export function readAdminToken(): string {
  try {
    return window.sessionStorage.getItem(TOKEN_KEY) ?? "";
  } catch {
    return "";
  }
}

export function writeAdminToken(token: string | null) {
  try {
    if (token) window.sessionStorage.setItem(TOKEN_KEY, token);
    else window.sessionStorage.removeItem(TOKEN_KEY);
  } catch {
    // sessionStorage diblokir: token tetap dipakai dari state halaman.
  }
}

export type ExtractionStatus = "pending" | "done" | "review" | "failed";
export const EXTRACTION_STATUSES: ExtractionStatus[] = ["review", "failed", "pending", "done"];

export type AdminJobSummary = {
  id: string;
  title: string;
  company: string | null;
  source_name: string;
  source_url: string | null;
  origin: "admin" | "user" | "jooble";
  visibility: "public" | "private";
  text_completeness: "full" | "snippet";
  extraction_status: ExtractionStatus;
  extraction_error: string | null;
  role: string | null;
  skill_count: number;
  unmapped_count: number;
  created_at: string;
  updated_at: string;
};

export type AdminJobList = {
  items: AdminJobSummary[];
  total: number;
  counts: Partial<Record<ExtractionStatus, number>>;
  market_jobs: number;
  target: number;
};

export type AdminJobSkill = {
  skill_id: number;
  name: string;
  slug: string;
  category: string;
  requirement_type: "required" | "preferred";
  evidence: string | null;
};

export type AdminUnmappedSkill = {
  id: string;
  raw_name: string;
  status: "pending" | "mapped" | "ignored";
  requirement_type: "required" | "preferred" | null;
  evidence: string | null;
  mapped_skill_id: number | null;
};

export type AdminJobDetail = AdminJobSummary & {
  level: string | null;
  location: string | null;
  work_type: string | null;
  posted_date: string | null;
  collected_at: string;
  raw_text: string;
  skills: AdminJobSkill[];
  unmapped: AdminUnmappedSkill[];
  listing_status: "active" | "expired";
};

export type JobFields = {
  title: string;
  company: string | null;
  level: string | null;
  location: string | null;
  work_type: string | null;
  source_name: string;
  source_url: string | null;
  posted_date: string | null;
  raw_text: string;
};

export type AdminJobResult = { job: AdminJobDetail; processing_queued: boolean };

export type UnmappedGroup = {
  raw_name: string;
  job_count: number;
  required_count: number;
  sample_evidence: string | null;
};

export type ResolveResult = {
  raw_name: string;
  action: "map" | "ignore";
  jobs_updated: number;
  alias_added: boolean;
  jobs_done: number;
};

async function adminRequest<T>(token: string, path: string, method = "GET", body?: unknown): Promise<T> {
  const headers: Record<string, string> = { "X-Admin-Token": token };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const res = await fetchWithTimeout(`${API_URL}/api/admin${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!res.ok) throw await toApiError(res);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export function isUnauthorized(e: unknown) {
  return e instanceof ApiError && e.status === 401;
}

export function adminApi(token: string) {
  return {
    jobs: (params: { status?: string; q?: string; limit?: number; offset?: number }) => {
      const q = new URLSearchParams();
      for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== "") q.set(k, String(v));
      return adminRequest<AdminJobList>(token, `/jobs?${q}`);
    },
    job: (id: string) => adminRequest<AdminJobDetail>(token, `/jobs/${id}`),
    createJob: (fields: Partial<Record<keyof JobFields | "collected_at", string | null>>) =>
      adminRequest<AdminJobSummary & { processing_queued: boolean }>(token, "/jobs", "POST", fields),
    updateJob: (id: string, patch: Partial<JobFields>) => adminRequest<AdminJobResult>(token, `/jobs/${id}`, "PATCH", patch),
    processJob: (id: string) => adminRequest<AdminJobResult>(token, `/jobs/${id}/process`, "POST"),
    deleteJob: (id: string) => adminRequest<void>(token, `/jobs/${id}`, "DELETE"),
    unmapped: (status = "pending") =>
      adminRequest<{ items: UnmappedGroup[] }>(token, `/unmapped-skills?status=${status}&limit=200`).then((r) => r.items),
    resolve: (body: { raw_name: string; action: "map" | "ignore"; skill_id?: number; add_alias?: boolean }) =>
      adminRequest<ResolveResult>(token, "/unmapped-skills/resolve", "POST", body),
  };
}

export type AdminApi = ReturnType<typeof adminApi>;
