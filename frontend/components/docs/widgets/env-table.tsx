"use client";

import { Search } from "lucide-react";
import { useMemo, useState } from "react";
import { SETTINGS, type Setting } from "@/lib/docs/config-ref";

const GROUPS: Setting["group"][] = ["Server", "HTTPS", "Docker", "Vercel", "Storage", "Demo", "Authentication", "Secrets", "Diagnostics"];

export function EnvTable() {
  const [q, setQ] = useState("");
  const [group, setGroup] = useState<Setting["group"] | "All">("All");
  const rows = useMemo(() => {
    const t = q.toLowerCase();
    return SETTINGS.filter((s) => (group === "All" || s.group === group) && (!t || `${s.env} ${s.yaml ?? ""} ${s.description}`.toLowerCase().includes(t)));
  }, [q, group]);
  return (
    <div className="not-prose my-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
        <label className="flex flex-1 items-center gap-2 rounded-xl border border-line px-3 focus-within:border-violet">
          <Search className="size-4 text-muted" />
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Filter settings…" aria-label="Filter settings" className="h-10 flex-1 bg-transparent text-[14px] outline-none" />
        </label>
        <div className="flex flex-wrap gap-1">
          {(["All", ...GROUPS] as const).map((g) => (
            <button
              key={g}
              type="button"
              onClick={() => setGroup(g)}
              className={`rounded-full px-3 py-1.5 text-[12.5px] font-medium ${group === g ? "bg-ink text-white" : "bg-soft text-ink-2 hover:text-ink"}`}
            >
              {g}
            </button>
          ))}
        </div>
      </div>
      <ul className="mt-4 divide-y divide-line rounded-2xl border border-line">
        {rows.map((s) => (
          <li key={s.env} id={s.env.toLowerCase()} className="scroll-mt-24 px-4 py-3.5">
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <code className="font-mono text-[13.5px] font-semibold text-ink">{s.env}</code>
              {s.yaml && <code className="rounded bg-soft px-1.5 font-mono text-[12px] text-muted">{s.yaml}</code>}
              <span className="rounded bg-lilac px-1.5 text-[11.5px] font-semibold text-violet-ink">{s.type}</span>
              <span className="ml-auto text-[12.5px] text-muted">
                default <span className="font-mono text-ink-2">{s.default}</span>
              </span>
            </div>
            <p className="mt-1 text-[14px] leading-relaxed text-ink-2">{s.description}</p>
          </li>
        ))}
        {rows.length === 0 && <li className="px-4 py-6 text-center text-[14px] text-muted">No setting matches &ldquo;{q}&rdquo;.</li>}
      </ul>
    </div>
  );
}
