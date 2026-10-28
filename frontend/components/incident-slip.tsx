"use client";

import { phaseAt, useStory } from "./story";

/** A tear-off incident report that fills itself in as the story plays. */
export function IncidentSlip() {
  const { time } = useStory();
  const phase = phaseAt(time);
  const open = phase === "opened" || phase === "alerted" || phase === "resolved";
  const row = (label: string, value: React.ReactNode, show = true) => (
    <div className="flex justify-between gap-3 border-b border-dashed border-ink/30 py-1.5">
      <dt className="text-ink-muted">{label}</dt>
      <dd className={`text-right transition-opacity duration-500 ${show ? "opacity-100" : "opacity-0"}`}>{value}</dd>
    </div>
  );
  return (
    <aside className="perforated relative rotate-[0.6deg] px-5 pb-7 pt-8 font-mono text-[12px] text-ink shadow-[0_18px_30px_-18px_rgb(60_45_20/0.45)]" aria-live="polite">
      <div className="text-center">
        <p className="kicker text-ink-muted">Koozle · automatic report</p>
        <p className="mt-1 font-display text-[28px] leading-none tracking-tight">Incident № 36</p>
        <p className="mt-1 text-[11px] text-ink-muted">filed by your server · {open ? "14:05:12 UTC" : "—"}</p>
      </div>
      <dl className="mt-4">
        {row("Signal", "Error spike", open)}
        {row("Where", "api · gateway", open)}
        {row("Rate", "312 / min (≈4 normal)", open)}
        {row("Cause?", <span className="marker">deploy api:2.5.0-rc.3</span>, open)}
        {row("New pattern", "nil map write, coupon.go:88", open)}
        {row("Paged", "#incidents · Slack ✓", phase === "alerted" || phase === "resolved")}
        {row("Resolved", "14:11 · rolled back", phase === "resolved")}
      </dl>
      <div className="mt-4 flex items-end justify-between">
        <span className="text-[10.5px] leading-tight text-ink-muted">
          Severity
          <br />
          <span className="text-[13px] font-semibold text-ink">HIGH</span>
        </span>
        <span className="text-[10.5px] text-ink-muted">sig. ________</span>
      </div>
      {open && (
        <span
          key={phase === "resolved" ? "resolved" : "opened"}
          className={`pointer-events-none absolute right-4 top-24 animate-stamp rounded-sm border-[3px] px-2.5 py-1 font-sans text-[19px] font-extrabold uppercase tracking-[0.12em] mix-blend-multiply ${
            phase === "resolved" ? "border-ok text-ok" : "border-coral text-coral-ink"
          }`}
          style={{ transform: "rotate(-8deg)" }}
        >
          {phase === "resolved" ? "Resolved" : "Opened"}
        </span>
      )}
    </aside>
  );
}
