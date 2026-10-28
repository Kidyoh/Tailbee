import type { ReactNode } from "react";
import { SectionHead } from "./section-head";

function Article({ kicker, title, children, figure, caption, className }: { kicker: string; title: string; children: ReactNode; figure?: ReactNode; caption?: string; className?: string }) {
  return (
    <article className={`flex flex-col bg-paper px-1 py-8 sm:px-6 ${className ?? ""}`}>
      <p className="kicker text-coral-ink">{kicker}</p>
      <h3 className="mt-2 font-display text-[2rem] leading-[1] tracking-[-0.01em]">{title}</h3>
      <div className="mt-3 font-serif text-[16.5px] leading-[1.6] text-ink-2">{children}</div>
      {figure && (
        <figure className="mt-5">
          <div className="border border-ink bg-paper-2/70 p-3">{figure}</div>
          {caption && <figcaption className="mt-1.5 font-sans text-[11.5px] text-ink-muted">{caption}</figcaption>}
        </figure>
      )}
    </article>
  );
}

const HATCH = (
  <defs>
    <pattern id="h-diag" width="5" height="5" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
      <line y2="5" stroke="#17140f" strokeWidth="1.1" />
    </pattern>
    <pattern id="h-dots" width="5" height="5" patternUnits="userSpaceOnUse">
      <circle cx="2.5" cy="2.5" r="0.9" fill="#17140f" />
    </pattern>
    <pattern id="h-cross" width="6" height="6" patternUnits="userSpaceOnUse">
      <path d="M0 0L6 6M6 0L0 6" stroke="#17140f" strokeWidth="0.7" />
    </pattern>
    <pattern id="h-coral" width="5" height="5" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
      <line y2="5" stroke="#d9472b" strokeWidth="2" />
    </pattern>
  </defs>
);

function QueryFigure() {
  const bars = [3, 4, 3, 5, 4, 3, 4, 3, 4, 12, 16, 9, 4, 3, 4, 3, 2, 3, 4, 3];
  return (
    <div className="font-mono text-[12.5px] leading-6">
      <p>
        <span className="text-ink-muted">level:</span>
        <span className="font-semibold text-coral-ink">&gt;=error</span> <span className="text-ink-muted">container:</span>api,worker{" "}
        <span className="marker">&quot;timeout&quot;</span> <span className="text-ink-muted">since:</span>2h
      </p>
      <svg viewBox="0 0 200 40" className="mt-3 h-12 w-full" aria-hidden>
        {HATCH}
        {bars.map((v, i) => (
          <rect key={i} x={i * 10 + 1} y={40 - v * 2.4} width="8" height={v * 2.4} fill={v > 8 ? "url(#h-coral)" : "url(#h-diag)"} stroke={v > 8 ? "#d9472b" : "#17140f"} strokeWidth="0.8" />
        ))}
      </svg>
      <p className="mt-1 text-[11px] text-ink-muted">1,284 matches · 12 ms · across 7 days</p>
    </div>
  );
}

function PatternFigure() {
  const tiles: [number, number, number, number, string, string][] = [
    [0, 0, 118, 70, "url(#h-diag)", "request completed"],
    [120, 0, 80, 44, "url(#h-dots)", "cache hit key=<*>"],
    [120, 46, 38, 24, "url(#h-cross)", ""],
    [160, 46, 40, 24, "none", ""],
    [0, 72, 70, 38, "url(#h-dots)", "job completed"],
    [72, 72, 64, 38, "url(#h-coral)", "NEW nil map"],
    [138, 72, 62, 38, "url(#h-cross)", "pool stats"],
  ];
  return (
    <svg viewBox="0 0 200 110" className="h-36 w-full" aria-hidden>
      {HATCH}
      {tiles.map(([x, y, w, h, f, t], i) => (
        <g key={i}>
          <rect x={x} y={y} width={w} height={h} fill={f} stroke={f === "url(#h-coral)" ? "#d9472b" : "#17140f"} strokeWidth="1" />
          {t && (
            <text x={x + 4} y={y + 12} fontSize="7.5" fontFamily="var(--font-mono)" fill={f === "url(#h-coral)" ? "#d9472b" : "#17140f"} fontWeight={f === "url(#h-coral)" ? 700 : 500} paintOrder="stroke" stroke="#e7dfcd" strokeWidth="3">
              {t}
            </text>
          )}
        </g>
      ))}
    </svg>
  );
}

function LanesFigure() {
  const lanes = ["gateway", "api", "worker", "db"];
  return (
    <svg viewBox="0 0 200 84" className="h-32 w-full" aria-hidden>
      {HATCH}
      <rect x="96" y="0" width="58" height="84" fill="url(#h-coral)" opacity="0.25" />
      <text x="98" y="8" fontSize="6.5" fontFamily="var(--font-mono)" fill="#d9472b" fontWeight="700">
        INCIDENT № 36
      </text>
      {lanes.map((l, i) => (
        <g key={l} transform={`translate(0 ${14 + i * 18})`}>
          <line x1="40" x2="200" y1="6" y2="6" stroke="#17140f" strokeOpacity="0.25" />
          <text y="8.5" fontSize="7" fontFamily="var(--font-mono)" fill="#5c5447">
            {l}
          </text>
        </g>
      ))}
      <path d="M90 14 l3 3 -3 3 -3 -3z" fill="#17140f" />
      <rect x="104" y="35" width="40" height="7" rx="3.5" fill="#d9472b" />
      <rect x="110" y="17" width="30" height="7" rx="3.5" fill="none" stroke="#17140f" strokeWidth="1.2" />
      <rect x="122" y="53" width="12" height="7" rx="3.5" fill="#17140f" />
      <rect x="60" y="35" width="8" height="7" rx="3.5" fill="none" stroke="#17140f" strokeWidth="1.2" />
    </svg>
  );
}

function AlertFigure() {
  const v = [2, 3, 2, 3, 2, 3, 9, 14, 6, 3, 2, 3, 2, 12, 5, 2, 3, 2, 2, 3, 2, 3];
  return (
    <svg viewBox="0 0 220 64" className="h-28 w-full" aria-hidden>
      {HATCH}
      <line x1="0" x2="220" y1="28" y2="28" stroke="#d9472b" strokeDasharray="4 3" />
      <text x="2" y="24" fontSize="7" fill="#d9472b" fontFamily="var(--font-mono)">
        &gt; 40 / 5 min
      </text>
      {v.map((x, i) => (
        <g key={i}>
          <rect x={i * 10 + 1} y={60 - x * 3.4} width="8" height={x * 3.4} fill={x > 8 ? "#d9472b" : "url(#h-diag)"} stroke="#17140f" strokeWidth={x > 8 ? 0 : 0.7} />
          {x > 13 || (x > 10 && i > 10) ? <path d={`M${i * 10 + 5} ${60 - x * 3.4 - 9} l3 -5 h-6z`} fill="#17140f" /> : null}
        </g>
      ))}
    </svg>
  );
}

function FleetFigure() {
  const hex = (r: number) =>
    Array.from({ length: 6 }, (_, i) => {
      const a = (Math.PI / 180) * (60 * i - 30);
      return `${(r * Math.cos(a)).toFixed(2)},${(r * Math.sin(a)).toFixed(2)}`;
    }).join(" ");
  const cells: [number, number, string][] = [
    [0, 0, "url(#h-diag)"],
    [1, 0, "url(#h-dots)"],
    [-1, 0, "url(#h-cross)"],
    [0, -1, "url(#h-dots)"],
    [1, -1, "url(#h-coral)"],
    [-1, 1, "url(#h-diag)"],
    [0, 1, "none"],
  ];
  return (
    <svg viewBox="-40 -30 80 60" className="mx-auto h-32" aria-hidden>
      {HATCH}
      {cells.map(([q, r, f], i) => (
        <polygon
          key={i}
          transform={`translate(${10 * Math.sqrt(3) * (q + r / 2)},${15 * r})`}
          points={hex(9.3)}
          fill={f}
          stroke={f === "url(#h-coral)" ? "#d9472b" : "#17140f"}
          strokeWidth="1"
        />
      ))}
    </svg>
  );
}

export function Inside() {
  return (
    <section className="mx-auto max-w-7xl px-4 pt-20 sm:px-8">
      <SectionHead
        id="inside"
        page="A2"
        name="Inside this edition"
        title={
          <>
            Everything between <span className="whitespace-nowrap">tail -f</span> and a whole <em>observability department.</em>
          </>
        }
        deck="Six departments, one process. Each one would be its own service somewhere else."
      />
      <div className="mt-6 grid grid-cols-1 gap-px border-y border-ink bg-ink/25 md:grid-cols-2 lg:grid-cols-3">
        <Article kicker="Search" title="Every line, found in milliseconds" figure={<QueryFigure />} caption="Fig. 2 — A query and the histogram it draws.">
          Full-text and structured search over everything ever logged: JSON and logfmt fields, levels, numeric comparisons, regex and time ranges,
          with autocomplete that knows your containers.
        </Article>
        <Article kicker="Patterns" title="A million lines, sixty-seven stories" figure={<PatternFigure />} caption="Fig. 3 — Templates sized by volume. One is new today.">
          Each line is clustered into a template the moment it arrives, so a flood of noise becomes a short list — and the one pattern that has
          never appeared before stands out.
        </Article>
        <Article kicker="Incidents" title="The deploy did it" figure={<LanesFigure />} caption="Fig. 4 — One lane per container; the shaded column is one incident.">
          Baselines per container and pattern catch error spikes, new errors, silent services, crash loops and OOM kills, and file them together,
          next to the deploy that came first.
        </Article>
        <Article kicker="Alerts" title="Rehearsed before they ring" figure={<AlertFigure />} caption="Fig. 5 — The rule builder replays seven days: it would have fired twice.">
          Alert on any query or on incidents, to Slack, Discord, Telegram, email or a signed webhook, with cooldowns, quiet hours and grouping —
          and see how noisy a rule is before you save it.
        </Article>
        <Article kicker="The fleet" title="Every container on one page" figure={<FleetFigure />} caption="Fig. 6 — The honeycomb: health by ink, trouble in coral.">
          A honeycomb of the whole host, shaded by health and sized by volume, beside an error heatmap across time. Click anything to land in its
          logs at that minute.
        </Article>
        <Article kicker="Security" title="Locked from the first start">
          <p>
            Nothing is open by default. The first admin is claimed with a one-time code printed in the server log; after that it is argon2id
            passwords, read-only viewers, revocable sessions and API tokens.
          </p>
          <ul className="mt-4 space-y-1.5 font-sans text-[14px]">
            {["Alert credentials encrypted at rest", "Rate-limited sign-in, CSRF-checked writes", "Authelia / Authentik header mode", "No telemetry. None."].map((t) => (
              <li key={t} className="flex gap-2">
                <span className="text-coral-ink">✓</span>
                {t}
              </li>
            ))}
          </ul>
        </Article>
      </div>
      <blockquote className="mx-auto my-16 max-w-4xl text-center">
        <p className="font-display text-[2.2rem] leading-[1.05] sm:text-[3.4rem]">
          “Error spike in api — started two minutes after deploy <span className="text-coral-ink">api:2.5.0-rc.3</span>.”
        </p>
        <footer className="mt-4 font-sans text-[12px] uppercase tracking-[0.16em] text-ink-muted">— An incident title, as Koozle writes them (demo data)</footer>
      </blockquote>
    </section>
  );
}
