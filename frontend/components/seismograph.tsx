"use client";

import { CYCLE, T, phaseAt, useStory, volumeAt } from "./story";

const W = 1200;
const H = 190;
const PEN_X = 1080; // where the pen writes; paper moves left
const PX_PER_S = 52;
const STEP = 0.06; // seconds per sample

/** Marks (deploy, incident) as absolute story times visible in the window ending at `now`. */
function marks(now: number) {
  const out: { at: number; kind: "deploy" | "opened" | "resolved" }[] = [];
  const first = Math.floor((now - PEN_X / PX_PER_S) / CYCLE) - 1;
  for (let c = first; c <= Math.floor(now / CYCLE); c++) {
    const base = c * CYCLE;
    for (const [kind, off] of [["deploy", T.deploy], ["opened", T.opened], ["resolved", T.resolved]] as const) {
      const at = base + off;
      if (at <= now && at >= now - PEN_X / PX_PER_S) out.push({ at, kind });
    }
  }
  return out;
}

export function Seismograph() {
  const { time } = useStory();
  const xAt = (t: number) => PEN_X - (time - t) * PX_PER_S;
  const yAt = (v: number) => H - 22 - v * (H - 50);

  let d = "";
  const n = Math.ceil(PEN_X / PX_PER_S / STEP);
  for (let i = n; i >= 0; i--) {
    const t = time - i * STEP;
    const x = xAt(t);
    d += `${i === n ? "M" : "L"}${x.toFixed(1)},${yAt(volumeAt(t)).toFixed(1)}`;
  }
  const penY = yAt(volumeAt(time));
  const phase = phaseAt(time);
  const gridOffset = -((time * PX_PER_S) % 40);

  return (
    <figure className="relative">
      <div className="relative overflow-hidden border-y border-ink bg-paper-2/60">
        <svg viewBox={`0 0 ${W} ${H}`} className="block h-[150px] w-full sm:h-[190px]" preserveAspectRatio="none" role="img" aria-label="Seismograph of log volume: steady traffic, a deploy marker, a sharp spike and an incident marker, then recovery">
          <defs>
            <pattern id="seis-grid" width="40" height="20" patternUnits="userSpaceOnUse" patternTransform={`translate(${gridOffset} 0)`}>
              <path d="M40 0H0V20" fill="none" stroke="#17140f" strokeOpacity="0.09" strokeWidth="1" />
            </pattern>
          </defs>
          <rect width={W} height={H} fill="url(#seis-grid)" />
          {/* baseline and threshold */}
          <line x1="0" x2={W} y1={yAt(0.04)} y2={yAt(0.04)} stroke="#17140f" strokeOpacity="0.35" />
          <line x1="0" x2={W} y1={yAt(0.5)} y2={yAt(0.5)} stroke="#d9472b" strokeOpacity="0.6" strokeDasharray="6 5" />
          <text x="8" y={yAt(0.5) - 6} className="fill-coral font-mono" fontSize="11">
            alert threshold · 40 errors / 5 min
          </text>
          {marks(time).map((m) => {
            const x = xAt(m.at);
            if (m.kind === "deploy")
              return (
                <g key={`${m.kind}${m.at}`} transform={`translate(${x},0)`}>
                  <line y1="18" y2={H - 20} stroke="#17140f" strokeDasharray="2 4" strokeOpacity="0.7" />
                  <path d="M0 8 l6 6 -6 6 -6 -6z" fill="#17140f" />
                  <text x="9" y="18" fontSize="11" className="fill-ink font-mono">
                    deploy api:2.5.0-rc.3
                  </text>
                </g>
              );
            if (m.kind === "opened")
              return (
                <g key={`${m.kind}${m.at}`} transform={`translate(${x},${yAt(volumeAt(m.at))})`}>
                  {/* hand-drawn ring around the anomaly */}
                  <path d="M-15 -2 C-15 -16 13 -18 16 -3 C19 12 -10 17 -15 4 C-17 -4 -9 -12 2 -13" fill="none" stroke="#d9472b" strokeWidth="2" strokeLinecap="round" />
                  <circle r="4.5" fill="#d9472b" />
                  <text x="20" y="-14" fontSize="12" className="fill-coral font-mono" fontWeight="600">
                    incident opened
                  </text>
                </g>
              );
            return (
              <g key={`${m.kind}${m.at}`} transform={`translate(${x},${H - 14})`}>
                <text fontSize="11" textAnchor="middle" className="fill-ok font-mono" fontWeight="600">
                  ✓ resolved
                </text>
              </g>
            );
          })}
          <path d={d} fill="none" stroke="#17140f" strokeWidth="1.8" strokeLinejoin="round" />
          {/* the pen */}
          <line x1={PEN_X} x2={PEN_X + 60} y1={penY} y2={penY - 34} stroke="#17140f" strokeWidth="2" />
          <circle cx={PEN_X} cy={penY} r="3.5" fill={phase === "spiking" || phase === "opened" || phase === "alerted" ? "#d9472b" : "#17140f"} />
          <rect x={PEN_X + 1} y="0" width={W - PEN_X} height={H} fill="#efe8da" fillOpacity="0.55" />
        </svg>
        <span className="absolute right-3 top-2 font-mono text-[10.5px] uppercase tracking-widest text-ink-muted">● rec</span>
      </div>
      <figcaption className="mt-2 flex flex-wrap justify-between gap-2 font-sans text-[12px] text-ink-muted">
        <span>
          <strong className="font-semibold text-ink">Fig. 1</strong> — Log volume for <em>api</em>, recorded live. The pen marks the deploy and the spike that
          followed; Koozle circles it before anyone is paged.
        </span>
        <span className="font-mono">1 sq = 1 min · y = lines / s</span>
      </figcaption>
    </figure>
  );
}
