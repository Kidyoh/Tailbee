import { Bell, Command, Hexagon, KeyRound, Puzzle, ScrollText, Search, Siren } from "lucide-react";
import type { ReactNode } from "react";
import { SectionHeader } from "./section";

function Tile({ icon, title, children, visual, className }: { icon: ReactNode; title: string; children: ReactNode; visual?: ReactNode; className?: string }) {
  return (
    <article className={`group relative flex flex-col overflow-hidden rounded-2xl border border-line-soft bg-ink-2/60 p-6 transition-colors hover:border-line ${className ?? ""}`}>
      <div className="flex items-center gap-2.5">
        <span className="flex size-8 items-center justify-center rounded-lg bg-violet/15 text-violet-bright [&_svg]:size-4">{icon}</span>
        <h3 className="font-semibold tracking-[-0.01em]">{title}</h3>
      </div>
      <p className="mt-3 text-[15px] leading-relaxed text-fg-muted">{children}</p>
      {visual && <div className="mt-6 flex-1">{visual}</div>}
    </article>
  );
}

function QueryVisual() {
  return (
    <div className="rounded-xl border border-line-soft bg-ink/70 p-4 font-mono text-[12.5px] leading-6">
      <div>
        <span className="text-violet-bright">level:</span>
        <span className="text-err">&gt;=error</span> <span className="text-violet-bright">container:</span>
        <span className="text-ok">api,worker</span> <span className="text-warn">&quot;timeout&quot;</span>
      </div>
      <div>
        <span className="text-violet-bright">status:</span>
        <span className="text-info">&gt;=500</span> <span className="text-fg-subtle">-route:/healthz</span> <span className="text-violet-bright">since:</span>
        <span className="text-info">2h</span>
      </div>
      <div className="mt-3 flex items-center gap-2 text-[11px] text-fg-subtle">
        <span className="rounded bg-ok/15 px-1.5 py-0.5 text-ok">1,284 lines</span>
        <span>in 12 ms · 7 days · 5.1M lines</span>
      </div>
    </div>
  );
}

function TreemapVisual() {
  const tiles = [
    { x: 0, y: 0, w: 58, h: 62, c: "var(--color-info)", t: "request completed" },
    { x: 59, y: 0, w: 41, h: 38, c: "var(--color-debug)", t: "cache hit key=<*>" },
    { x: 59, y: 39, w: 22, h: 23, c: "var(--color-warn)", t: "slow" },
    { x: 82, y: 39, w: 18, h: 23, c: "var(--color-err)", t: "" },
    { x: 0, y: 63, w: 36, h: 37, c: "var(--color-info)", t: "job completed" },
    { x: 37, y: 63, w: 30, h: 37, c: "var(--color-err)", t: "nil map" },
    { x: 68, y: 63, w: 32, h: 37, c: "var(--color-debug)", t: "pool stats" },
  ];
  return (
    <svg viewBox="0 0 100 100" className="h-40 w-full" preserveAspectRatio="none" aria-hidden>
      {tiles.map((t, i) => (
        <g key={i}>
          <rect x={t.x} y={t.y} width={t.w} height={t.h} rx="2" fill={t.c} fillOpacity={i === 5 ? 0.55 : 0.2} stroke={t.c} strokeOpacity="0.5" strokeWidth="0.4" />
        </g>
      ))}
    </svg>
  );
}

function SwimlaneVisual() {
  const lanes = ["gateway", "api", "worker", "db"];
  const pills: [number, number, number, string][] = [
    [1, 52, 18, "var(--color-err)"],
    [0, 56, 14, "var(--color-warn)"],
    [2, 61, 6, "oklch(0.7 0.2 350)"],
    [3, 50, 8, "var(--color-warn)"],
    [1, 12, 5, "var(--color-info)"],
  ];
  return (
    <svg viewBox="0 0 100 48" className="h-36 w-full" aria-hidden>
      <rect x="47" y="0" width="28" height="48" fill="var(--color-err)" fillOpacity="0.07" />
      {lanes.map((l, i) => (
        <g key={l}>
          <rect x="0" y={i * 12 + 1} width="100" height="10" rx="2" fill="white" fillOpacity={i % 2 ? 0 : 0.03} />
          <text x="1" y={i * 12 + 7.6} fontSize="3.6" fill="var(--color-fg-subtle)" fontFamily="var(--font-mono)">
            {l}
          </text>
        </g>
      ))}
      {pills.map(([lane, x, w, c], i) => (
        <rect key={i} x={x} y={lane * 12 + 3.5} width={w} height="5" rx="2.5" fill={c} fillOpacity="0.85" />
      ))}
      <path d="M45 1 l2 2 l-2 2 l-2 -2 z" fill="var(--color-violet-bright)" />
    </svg>
  );
}

function HexVisual() {
  const cells: [number, number, string, number][] = [
    [0, 0, "var(--color-ok)", 0.8],
    [1, 0, "var(--color-ok)", 0.5],
    [-1, 0, "var(--color-warn)", 0.6],
    [0, -1, "var(--color-ok)", 0.7],
    [1, -1, "oklch(0.7 0.2 350)", 0.9],
    [-1, 1, "var(--color-ok)", 0.4],
    [0, 1, "var(--color-err)", 0.7],
  ];
  const size = 9;
  const hex = (r: number) =>
    Array.from({ length: 6 }, (_, i) => {
      const a = (Math.PI / 180) * (60 * i - 30);
      return `${(r * Math.cos(a)).toFixed(2)},${(r * Math.sin(a)).toFixed(2)}`;
    }).join(" ");
  return (
    <svg viewBox="-36 -30 72 60" className="mx-auto h-36" aria-hidden>
      {cells.map(([q, r, c, v], i) => {
        const x = size * Math.sqrt(3) * (q + r / 2);
        const y = size * 1.5 * r;
        return (
          <g key={i} transform={`translate(${x},${y})`}>
            <polygon points={hex(size - 0.8)} fill={c} fillOpacity="0.16" stroke={c} strokeOpacity="0.6" strokeWidth="0.6" />
            <polygon points={hex((size - 2) * v)} fill={c} fillOpacity="0.85" />
          </g>
        );
      })}
    </svg>
  );
}

function ChannelsVisual() {
  return (
    <div className="flex flex-wrap gap-2">
      {["Slack", "Discord", "Telegram", "Email", "Webhook"].map((c) => (
        <span key={c} className="rounded-full border border-line px-3 py-1 text-xs text-fg-muted">
          {c}
        </span>
      ))}
      <div className="mt-3 w-full rounded-xl border border-line-soft bg-ink/70 p-3">
        <div className="flex h-12 items-end gap-[3px]">
          {[2, 3, 2, 4, 3, 2, 9, 14, 5, 3, 2, 3, 2, 11, 4, 2, 3, 2, 2, 3].map((v, i) => (
            <span key={i} className={`flex-1 rounded-sm ${v > 8 ? "bg-err/80" : "bg-violet/35"}`} style={{ height: `${v * 6}%` }} />
          ))}
        </div>
        <div className="mt-2 border-t border-dashed border-err/60 pt-1.5 text-[11px] text-fg-subtle">Would have fired 2× in the last 7 days</div>
      </div>
    </div>
  );
}

export function Features() {
  return (
    <section id="features" className="mx-auto max-w-6xl px-4 py-28 sm:px-6">
      <SectionHeader eyebrow="Features" title={<>Everything between <span className="whitespace-nowrap">“tail -f”</span> and a full observability stack.</>}>
        Koozle starts where log viewers stop: it remembers, it searches, and it notices — without a single extra service to run.
      </SectionHeader>
      <div className="mt-14 grid gap-4 md:grid-cols-6">
        <Tile className="md:col-span-3" icon={<Search />} title="Search that speaks logs" visual={<QueryVisual />}>
          Full-text and structured search over every line ever written: JSON and logfmt fields, levels, containers, numeric comparisons, regex and
          time ranges, with autocomplete.
        </Tile>
        <Tile className="md:col-span-3" icon={<ScrollText />} title="A live tail that keeps up">
          Every container streams in within a second, merged or side by side, with ANSI colours, JSON trees, highlight rules and a scroll that stays
          smooth past 100,000 lines. Click any line to see what every other container was doing at that moment.
          <span className="mt-5 block overflow-hidden rounded-xl border border-line-soft bg-ink/70 font-mono text-[11.5px] leading-6">
            {[
              ["14:02:41", "api", "INF", "request completed route=/api/cart 11ms", "text-info"],
              ["14:02:41", "worker", "WRN", "job slow job=capture_payment 1.2s", "text-warn"],
              ["14:02:42", "db", "ERR", "canceling statement due to statement timeout", "text-err"],
            ].map(([t, s, l, m, c], i) => (
              <span key={i} className="flex gap-2 px-3 py-0.5">
                <span className="text-fg-subtle">{t}</span>
                <span className="w-12 text-fg-muted">{s}</span>
                <span className={c}>{l}</span>
                <span className="truncate text-fg-muted">{m}</span>
              </span>
            ))}
          </span>
        </Tile>
        <Tile className="md:col-span-2" icon={<Puzzle />} title="Patterns, not noise" visual={<TreemapVisual />}>
          Every line is clustered into a template as it arrives. See which patterns are new, which grew, and what changed since yesterday.
        </Tile>
        <Tile className="md:col-span-2" icon={<Siren />} title="Incidents, already correlated" visual={<SwimlaneVisual />}>
          Baselines per container and pattern catch error spikes, new errors, silent services, crash loops and OOM kills, grouped into one incident
          with the deploy that came before it.
        </Tile>
        <Tile className="md:col-span-2" icon={<Hexagon />} title="Your fleet at a glance" visual={<HexVisual />}>
          A honeycomb of every container, coloured by health and sized by volume, pulsing when new errors land. Plus an error heatmap across time.
        </Tile>
        <Tile className="md:col-span-3" icon={<Bell />} title="Alerts you can trust before you save them" visual={<ChannelsVisual />}>
          Alert on any query or on incidents, with cooldowns, quiet hours and grouping. The rule builder replays the last seven days so you see exactly
          how often it would have paged you.
        </Tile>
        <Tile className="md:col-span-3" icon={<KeyRound />} title="Secure from the first start">
          Sign-in is on by default: argon2id passwords, admin and read-only roles, API tokens for scripts and Prometheus, and alert credentials
          encrypted at rest. Behind Authelia or Authentik? Trust their header instead.
          <span className="mt-5 grid grid-cols-2 gap-2 text-xs">
            {["Setup code from the server log", "Sessions you can revoke", "Encrypted channel secrets", "No telemetry, ever"].map((t) => (
              <span key={t} className="flex items-center gap-2 rounded-lg border border-line-soft bg-ink/60 px-3 py-2 text-fg-muted">
                <span className="size-1.5 rounded-full bg-ok" />
                {t}
              </span>
            ))}
          </span>
          <span className="mt-4 flex flex-wrap items-center gap-2 text-xs text-fg-subtle">
            <Command className="size-3.5" />
            And keyboard-first throughout:{" "}
            {["⌘K", "/", "g p", "g a"].map((k) => (
              <kbd key={k} className="whitespace-nowrap rounded border border-line bg-ink-3 px-1.5 font-mono text-[10.5px] text-fg-muted">
                {k}
              </kbd>
            ))}
          </span>
        </Tile>
      </div>
    </section>
  );
}
