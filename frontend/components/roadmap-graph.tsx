"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Roadmap, RoadmapNode } from "@/lib/api";
import { CheckIcon } from "@/components/ui";

// Roadmap bergaya peta belajar vertikal: tahap berurutan di tulang punggung tengah, skill tiap tahap
// bercabang ke kiri dan kanan. Prasyarat sudah tercermin dari urutan tahap; relasi rinci ada di panel detail.

export function formatPct(pct: number) {
  return `${Math.round(pct)}%`;
}

type Stage = { name: string; nodes: RoadmapNode[]; weeks: number };

function cx(...c: (string | false | null | undefined)[]) {
  return c.filter(Boolean).join(" ");
}

export function RoadmapGraph({
  roadmap,
  selected,
  onSelect,
}: {
  roadmap: Roadmap;
  selected: number | null;
  onSelect: (skillId: number) => void;
}) {
  const stages = useMemo(() => {
    const map = new Map<string, Stage>();
    for (const n of roadmap.nodes) {
      const s = map.get(n.stage) ?? { name: n.stage, nodes: [], weeks: 0 };
      s.nodes.push(n);
      s.weeks += n.est_weeks ?? 0;
      map.set(n.stage, s);
    }
    return [...map.values()];
  }, [roadmap]);

  // Skill yang terkait dengan node terpilih (prasyarat / yang dibuka), untuk penanda di kartu.
  const related = useMemo(() => {
    const m = new Map<number, "needs" | "unlocks">();
    if (selected == null) return m;
    for (const e of roadmap.edges) {
      if (e.to_skill_id === selected) m.set(e.from_skill_id, "needs");
      if (e.from_skill_id === selected) m.set(e.to_skill_id, "unlocks");
    }
    return m;
  }, [roadmap, selected]);

  const { containerRef, register, paths, spine } = useConnectors(stages);

  return (
    <div ref={containerRef} className="relative px-4 py-8 md:px-8 md:py-10">
      <svg aria-hidden className="pointer-events-none absolute inset-0 hidden size-full md:block">
        {spine && (
          <line x1={spine.x} y1={spine.y1} x2={spine.x} y2={spine.y2} stroke="#1E6B52" strokeWidth={2} />
        )}
        {paths.map((p) => (
          <path
            key={p.id}
            d={p.d}
            fill="none"
            stroke={p.active ? "#1E6B52" : "#C9C5BA"}
            strokeWidth={p.active ? 1.75 : 1.5}
            strokeDasharray="4 4"
          />
        ))}
      </svg>

      <ol className="relative m-0 flex list-none flex-col gap-10 p-0 md:gap-14" aria-label="Tahapan roadmap">
        {stages.map((stage, si) => {
          const right = stage.nodes.filter((_, i) => i % 2 === 0);
          const left = stage.nodes.filter((_, i) => i % 2 === 1);
          const card = (n: RoadmapNode, side: "left" | "right") => (
            <SkillCard
              key={n.id}
              node={n}
              side={side}
              selected={n.skill_id === selected}
              relation={related.get(n.skill_id)}
              onSelect={onSelect}
              innerRef={register(`n:${n.skill_id}`)}
            />
          );
          return (
            <li
              key={stage.name}
              className="grid grid-cols-1 gap-3 border-l-2 border-compass pl-4 md:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] md:items-center md:gap-x-16 md:border-0 md:pl-0"
            >
              <div className="order-2 flex flex-col gap-3 md:order-1 md:items-end">{left.map((n) => card(n, "left"))}</div>
              <div className="order-1 md:order-2 md:flex md:justify-center">
                <div
                  ref={register(`s:${si}`)}
                  className="inline-flex flex-col items-start rounded-panel bg-compass px-4 py-2.5 text-white md:min-w-[168px] md:items-center"
                >
                  <span className="text-[15px] font-semibold">{stage.name}</span>
                  <span className="font-mono text-[12px] opacity-85">
                    {stage.nodes.length} skill{stage.weeks > 0 && ` · ±${stage.weeks} mgg`}
                  </span>
                </div>
              </div>
              <div className="order-3 flex flex-col gap-3 md:items-start">{right.map((n) => card(n, "right"))}</div>
            </li>
          );
        })}
      </ol>
    </div>
  );
}

function SkillCard({
  node,
  side,
  selected,
  relation,
  onSelect,
  innerRef,
}: {
  node: RoadmapNode;
  side: "left" | "right";
  selected: boolean;
  relation?: "needs" | "unlocks";
  onSelect: (id: number) => void;
  innerRef: (el: HTMLElement | null) => void;
}) {
  const done = node.status === "done";
  const progress = node.status === "in_progress";
  return (
    <button
      ref={innerRef}
      type="button"
      data-side={side}
      onClick={() => onSelect(node.skill_id)}
      aria-pressed={selected}
      className={cx(
        "relative flex w-full flex-col gap-1 rounded-panel border px-3 py-2.5 text-left md:w-[248px]",
        done ? "bg-sunken" : "bg-surface",
        selected
          ? "border-compass ring-[3px] ring-compass-soft"
          : relation
            ? "border-dashed border-compass"
            : "border-line-strong hover:border-ink",
      )}
    >
      <span className="flex items-center gap-2">
        <StatusMark done={done} progress={progress} />
        <span className={cx("min-w-0 flex-1 truncate text-[14px] font-medium", done ? "text-ink-2 line-through" : "text-ink")}>
          {node.name}
        </span>
      </span>
      <span className="flex flex-wrap gap-x-3 pl-6 font-mono text-[12px] text-muted">
        <span>{node.demand_pct != null ? `${formatPct(node.demand_pct)} lowongan` : "prasyarat"}</span>
        {node.est_weeks != null && <span>{node.est_weeks} mgg</span>}
        {relation && (
          <span className="font-sans font-medium text-compass-strong">
            {relation === "needs" ? "dibutuhkan" : "dibuka setelahnya"}
          </span>
        )}
      </span>
    </button>
  );
}

function StatusMark({ done, progress }: { done: boolean; progress: boolean }) {
  const label = done ? "Selesai" : progress ? "Sedang dipelajari" : "Belum mulai";
  return (
    <span
      role="img"
      aria-label={label}
      title={label}
      className={cx(
        "flex size-4 shrink-0 items-center justify-center rounded-full",
        done ? "bg-compass text-white" : progress ? "border-[1.5px] border-ink" : "border-[1.5px] border-muted",
      )}
    >
      {done && <CheckIcon className="size-2.5" />}
      {progress && <span className="h-2 w-1 translate-x-[2px] rounded-r-full bg-ink" />}
    </span>
  );
}

type Conn = { id: string; d: string; active: boolean };

// Mengukur posisi kartu dan label tahap lalu menggambar garis penghubung (hanya tampilan md ke atas).
function useConnectors(stages: Stage[]) {
  const containerRef = useRef<HTMLDivElement>(null);
  const els = useRef(new Map<string, HTMLElement>());
  const [paths, setPaths] = useState<Conn[]>([]);
  const [spine, setSpine] = useState<{ x: number; y1: number; y2: number } | null>(null);

  const register = useCallback(
    (key: string) => (el: HTMLElement | null) => {
      if (el) els.current.set(key, el);
      else els.current.delete(key);
    },
    [],
  );

  useEffect(() => {
    const root = containerRef.current;
    if (!root) return;
    const measure = () => {
      const base = root.getBoundingClientRect();
      const box = (el: HTMLElement) => {
        const r = el.getBoundingClientRect();
        return { l: r.left - base.left, r: r.right - base.left, t: r.top - base.top, b: r.bottom - base.top };
      };
      const next: Conn[] = [];
      const stageBoxes: ReturnType<typeof box>[] = [];
      stages.forEach((stage, si) => {
        const sEl = els.current.get(`s:${si}`);
        if (!sEl) return;
        const s = box(sEl);
        stageBoxes.push(s);
        const sy = (s.t + s.b) / 2;
        for (const n of stage.nodes) {
          const el = els.current.get(`n:${n.skill_id}`);
          if (!el) continue;
          const c = box(el);
          const cy = (c.t + c.b) / 2;
          const left = el.dataset.side === "left";
          const x1 = left ? s.l : s.r;
          const x2 = left ? c.r : c.l;
          const mid = (x1 + x2) / 2;
          next.push({
            id: n.id,
            d: `M ${x1} ${sy} C ${mid} ${sy}, ${mid} ${cy}, ${x2} ${cy}`,
            active: el.getAttribute("aria-pressed") === "true",
          });
        }
      });
      setPaths(next);
      if (stageBoxes.length > 1) {
        const first = stageBoxes[0];
        const last = stageBoxes[stageBoxes.length - 1];
        setSpine({ x: (first.l + first.r) / 2, y1: first.b, y2: last.t });
      } else setSpine(null);
    };
    const ro = new ResizeObserver(measure);
    ro.observe(root);
    // Perubahan pilihan/status mengubah atribut kartu; ukur ulang setelah DOM ter-commit.
    const mo = new MutationObserver(measure);
    mo.observe(root, { attributes: true, subtree: true, attributeFilter: ["aria-pressed", "class"] });
    return () => {
      ro.disconnect();
      mo.disconnect();
    };
  }, [stages]);

  return { containerRef, register, paths, spine };
}
