import { SectionHead } from "./section-head";

/** Harvey balls: 0 empty, 1 quarter, 2 half, 3 three-quarters, 4 full. */
function Ball({ v, label }: { v: 0 | 1 | 2 | 3 | 4; label: string }) {
  const r = 8;
  const a = (v / 4) * 2 * Math.PI;
  const x = 10 + r * Math.sin(a);
  const y = 10 - r * Math.cos(a);
  return (
    <svg viewBox="0 0 20 20" className="mx-auto size-6" role="img" aria-label={label}>
      <circle cx="10" cy="10" r={r} fill="none" stroke="#17140f" strokeWidth="1.4" />
      {v === 4 ? <circle cx="10" cy="10" r={r} fill="#17140f" /> : v > 0 && <path d={`M10 10 L10 ${10 - r} A${r} ${r} 0 ${v > 2 ? 1 : 0} 1 ${x} ${y} Z`} fill="#17140f" />}
    </svg>
  );
}

const COLS = ["Live tail", "Searchable history", "Patterns & changes", "Anomalies & incidents", "Alerting", "Effort to run"];
const WORDS = ["none", "a little", "partly", "mostly", "fully"];
const ROWS: { name: string; note: string; v: (0 | 1 | 2 | 3 | 4)[]; ours?: boolean }[] = [
  { name: "Live log viewers", note: "one container, logs from Docker's buffer", v: [4, 0, 0, 0, 0, 4] },
  { name: "Self-hosted log stacks", note: "collectors, storage, dashboards", v: [3, 4, 2, 2, 3, 1] },
  { name: "Koozle", note: "one 20 MB container", v: [4, 4, 4, 4, 4, 4], ours: true },
];

export function Ratings() {
  return (
    <section className="mx-auto max-w-7xl px-4 pt-24 sm:px-8">
      <SectionHead id="ratings" page="C1" name="Ratings" title={<>Our testers compared <em>three ways</em> to read container logs.</>} deck="Typical capabilities of each category out of the box. Individual tools vary, and many can be extended." />
      <div className="mt-10 overflow-x-auto">
        <table className="w-full min-w-[720px] border-collapse font-sans text-[13px]">
          <thead>
            <tr className="border-y-2 border-ink">
              <th className="w-[26%] py-3 text-left font-semibold uppercase tracking-[0.12em] text-[11px]">Category</th>
              {COLS.map((c) => (
                <th key={c} className="px-2 py-3 text-center font-semibold uppercase tracking-[0.08em] text-[10.5px] text-ink-2">
                  {c}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {ROWS.map((r) => (
              <tr key={r.name} className={`border-b border-ink/30 ${r.ours ? "bg-highlight/45" : ""}`}>
                <td className="py-4 pl-2 pr-4">
                  <span className={`font-display text-[1.45rem] leading-none ${r.ours ? "" : "text-ink-2"}`}>{r.name}</span>
                  <span className="mt-0.5 block font-serif text-[13px] italic text-ink-muted">{r.note}</span>
                </td>
                {r.v.map((v, i) => (
                  <td key={i} className="px-2 py-4">
                    <Ball v={v} label={`${COLS[i]}: ${WORDS[v]}`} />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
        <p className="mt-3 flex flex-wrap items-center gap-4 font-sans text-[11.5px] text-ink-muted">
          Key:
          {([0, 2, 4] as const).map((v) => (
            <span key={v} className="flex items-center gap-1.5">
              <span className="inline-block">
                <Ball v={v} label={WORDS[v]!} />
              </span>
              {WORDS[v]}
            </span>
          ))}
          <span>· “Effort to run”: a full ball means least effort.</span>
        </p>
      </div>
    </section>
  );
}
