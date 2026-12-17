"use client";

// Form field lowongan, dipakai untuk impor cepat dan edit di halaman admin.
import type { TextareaHTMLAttributes } from "react";
import { Field, Input, Select } from "@/components/ui";
import type { JobFields } from "@/lib/admin-api";

export const LEVELS = ["intern", "junior", "mid", "senior", "lead"];
export const WORK_TYPES = ["onsite", "remote", "hybrid"];
export const MIN_RAW_TEXT = 200;

export type JobFormState = Record<keyof JobFields, string>;

export const EMPTY_JOB_FORM: JobFormState = {
  title: "",
  company: "",
  level: "",
  location: "",
  work_type: "",
  source_name: "",
  source_url: "",
  posted_date: "",
  raw_text: "",
};

export function toFormState(job: Partial<Record<keyof JobFields, string | null>>): JobFormState {
  const out = { ...EMPTY_JOB_FORM };
  for (const k of Object.keys(out) as (keyof JobFields)[]) out[k] = (job[k] ?? "").slice(0, k === "posted_date" ? 10 : undefined);
  return out;
}

export function Textarea({ className, invalid, ...rest }: TextareaHTMLAttributes<HTMLTextAreaElement> & { invalid?: boolean }) {
  return (
    <textarea
      {...rest}
      aria-invalid={invalid || undefined}
      aria-describedby={invalid && rest.id ? `${rest.id}-error` : undefined}
      className={
        "w-full rounded-control border border-line-strong bg-surface px-3 py-2 text-[14px] leading-6 text-ink " +
        "focus:border-compass focus:ring-[3px] focus:ring-compass-soft focus:outline-none " +
        (invalid ? "border-error " : "") +
        (className ?? "")
      }
    />
  );
}

export function JobForm({
  idPrefix,
  value,
  onChange,
  errors = {},
  rawTextRows = 14,
}: {
  idPrefix: string;
  value: JobFormState;
  onChange: (next: JobFormState) => void;
  errors?: Record<string, string>;
  rawTextRows?: number;
}) {
  const set = (k: keyof JobFormState) => (e: { target: { value: string } }) => onChange({ ...value, [k]: e.target.value });
  const id = (k: string) => `${idPrefix}-${k}`;
  const text = (k: keyof JobFormState, label: string, props: { hint?: string; type?: string; placeholder?: string } = {}) => (
    <Field id={id(k)} label={label} hint={props.hint} error={errors[k]}>
      <Input
        id={id(k)}
        type={props.type ?? "text"}
        value={value[k]}
        placeholder={props.placeholder}
        onChange={set(k)}
        invalid={!!errors[k]}
      />
    </Field>
  );
  const rawLen = value.raw_text.trim().length;

  return (
    <div className="flex flex-col gap-4">
      {text("title", "Judul")}
      <div className="grid gap-4 sm:grid-cols-2">
        {text("company", "Perusahaan")}
        {text("location", "Lokasi", { placeholder: "Jakarta" })}
        <Field id={id("level")} label="Level" error={errors.level}>
          <Select id={id("level")} value={value.level} onChange={set("level")}>
            <option value="">Tidak disebut</option>
            {LEVELS.map((l) => (
              <option key={l} value={l}>
                {l}
              </option>
            ))}
          </Select>
        </Field>
        <Field id={id("work_type")} label="Tipe kerja" error={errors.work_type}>
          <Select id={id("work_type")} value={value.work_type} onChange={set("work_type")}>
            <option value="">Tidak disebut</option>
            {WORK_TYPES.map((w) => (
              <option key={w} value={w}>
                {w}
              </option>
            ))}
          </Select>
        </Field>
        {text("source_name", "Sumber", { placeholder: "JobStreet, Glints, situs karier…" })}
        {text("posted_date", "Tanggal tayang", { type: "date" })}
      </div>
      {text("source_url", "Link lowongan asli", { type: "url", placeholder: "https://", hint: "Dipakai untuk cek duplikat" })}
      <Field
        id={id("raw_text")}
        label="Teks lowongan"
        error={errors.raw_text}
        hint={`${rawLen} karakter${rawLen < MIN_RAW_TEXT ? ` · minimal ${MIN_RAW_TEXT}` : ""}. Tempel deskripsi dan kualifikasi lengkap.`}
      >
        <Textarea id={id("raw_text")} rows={rawTextRows} value={value.raw_text} onChange={set("raw_text")} invalid={!!errors.raw_text} />
      </Field>
    </div>
  );
}

// Nilai string kosong dikirim sebagai string kosong (backend mengosongkan field opsional).
export function changedFields(before: JobFormState, after: JobFormState): Partial<JobFields> {
  const patch: Record<string, string> = {};
  for (const k of Object.keys(after) as (keyof JobFormState)[]) {
    if (after[k].trim() !== before[k].trim()) patch[k] = after[k].trim();
  }
  return patch as Partial<JobFields>;
}
