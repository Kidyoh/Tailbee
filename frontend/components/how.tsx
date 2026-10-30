"use client";

import { ArrowRight, Bell, Check, Flame, GitCommitHorizontal, Rocket, Search, Terminal } from "lucide-react";
import { useState } from "react";
import { Heading } from "./heading";

const MODES = {
  breaks: {
    tab: "When something breaks",
    Icon: Flame,
    title: (
      <>
        Your 2 a.m. page,
        <br /> already answered.
      </>
    ),
    text: "Tailbee notices before you do, works out what changed, and sends one message with the answer in it.",
    steps: [
      ["Normal is learned", "Baselines per container and pattern, hour by hour."],
      ["The change is caught", "Error spike, new pattern, crash loop or silence."],
      ["You get the story", "One incident, the deploy before it, the exact lines."],
    ],
    cta: "See it on the demo",
  },
  setup: {
    tab: "When you set it up",
    Icon: Rocket,
    title: (
      <>
        Running before
        <br /> your coffee is.
      </>
    ),
    text: "One container with read-only access to the Docker socket. There is no config file to write first.",
    steps: [
      ["Run one container", "Every container on the host appears within a second."],
      ["Claim it", "Sign in with the one-time code printed in its log."],
      ["Add a channel", "Write a rule, replay it against last week, save."],
    ],
    cta: "Install Tailbee",
  },
} as const;

type Mode = keyof typeof MODES;

export function How() {
  const [mode, setMode] = useState<Mode>("breaks");
  const m = MODES[mode];
  return (
    <section id="how" className="mx-auto max-w-6xl scroll-mt-24 px-5 pt-28 sm:px-8 sm:pt-36">
      <Heading
        title={
          <>
            Every incident.
            <br /> One clear story.
          </>
        }
      >
        Everything you need to go from &ldquo;something&apos;s wrong&rdquo; to &ldquo;it&apos;s fixed&rdquo;. Less scrolling, more knowing.
      </Heading>
      <div role="tablist" aria-label="Scenario" className="mt-10 inline-flex gap-1 rounded-full bg-soft p-1 text-[13.5px]">
        {(Object.keys(MODES) as Mode[]).map((k) => {
          const { Icon, tab } = MODES[k];
          return (
            <button
              key={k}
              role="tab"
              aria-selected={mode === k}
              onClick={() => setMode(k)}
              className={`inline-flex items-center gap-2 rounded-full px-4 py-2 font-medium transition-colors ${mode === k ? "bg-ink text-white" : "text-ink-2 hover:text-ink"}`}
            >
              <Icon className="size-4" /> {tab}
            </button>
          );
        })}
      </div>
      <div className="mt-8 grid grid-cols-1 items-center gap-10 lg:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)]">
        <div key={mode} className="animate-in">
          <h3 className="title text-[clamp(1.9rem,3.6vw,2.5rem)]">{m.title}</h3>
          <p className="mt-4 max-w-sm text-[15.5px] leading-relaxed text-muted">{m.text}</p>
          <ol className="mt-7 flex flex-col gap-5">
            {m.steps.map(([t, d], i) => (
              <li key={t} className="flex gap-4">
                <span className="flex size-7 shrink-0 items-center justify-center rounded-full border border-line text-[12px] font-semibold text-ink-2">{i + 1}</span>
                <span>
                  <span className="block text-[15px] font-semibold">{t}</span>
                  <span className="block text-[14px] text-muted">{d}</span>
                </span>
              </li>
            ))}
          </ol>
          <a href="#install" className="mt-8 inline-flex items-center gap-2 rounded-full bg-yellow px-5 py-2.5 text-[14.5px] font-semibold hover:bg-yellow-2">
            {m.cta} <ArrowRight className="size-4" />
          </a>
        </div>
        <div className="rounded-3xl bg-sky p-4 sm:p-8">{mode === "breaks" ? <IncidentMock /> : <RuleMock />}</div>
      </div>
    </section>
  );
}

function IncidentMock() {
  return (
    <div className="animate-in rounded-2xl bg-white p-5 shadow-[0_20px_50px_rgb(29_95_207/0.12)] sm:p-7">
      <div className="flex items-center justify-between text-[12px]">
        <span className="inline-flex items-center gap-1.5 rounded-full bg-peach px-2.5 py-1 font-semibold text-coral-ink">
          <span className="size-1.5 animate-pulse-dot rounded-full bg-coral" /> Ongoing · High
        </span>
        <span className="font-mono text-muted">INC-36</span>
      </div>
      <h4 className="mt-4 text-[clamp(1.25rem,2.4vw,1.6rem)] font-semibold leading-tight tracking-[-0.02em]">Error spike in api, two minutes after a deploy.</h4>
      <div className="mt-4 flex flex-wrap items-center gap-3 text-[13px] text-muted">
        <span className="flex size-7 items-center justify-center rounded-full bg-peach font-mono text-[11px] font-bold text-coral-ink">ap</span>
        <span className="font-medium text-ink">api</span> · gateway · <span className="font-mono text-[12px]">started 14:05:12</span>
      </div>
      <div className="mt-5 flex items-center gap-3 rounded-xl bg-soft px-4 py-3">
        <GitCommitHorizontal className="size-5 text-violet-ink" />
        <span className="min-w-0 flex-1">
          <span className="block truncate font-mono text-[13px] font-medium">deploy api:2.5.0-rc.3</span>
          <span className="block text-[12px] text-muted">Docker event · 14:02:11, 3 min before</span>
        </span>
        <span className="hidden rounded-md bg-lilac px-2 py-0.5 text-[11.5px] font-semibold text-violet-ink sm:inline">likely cause</span>
      </div>
      <div className="mt-5 grid grid-cols-2 gap-4 border-t border-line pt-5 text-[13.5px]">
        <div>
          <p className="text-[12px] font-semibold uppercase tracking-wide text-muted">Normal</p>
          <p className="mt-1 text-ink-2">
            <span className="text-[20px] font-semibold text-ink">4</span> errors/min at this hour
          </p>
        </div>
        <div className="border-l border-line pl-4">
          <p className="text-[12px] font-semibold uppercase tracking-wide text-muted">Now</p>
          <p className="mt-1 text-ink-2">
            <span className="text-[20px] font-semibold text-coral-ink">312</span> errors/min, 78× higher
          </p>
        </div>
      </div>
      <div className="mt-5 rounded-xl border border-dashed border-coral/40 bg-peach/50 px-4 py-3">
        <p className="text-[12px] font-semibold text-coral-ink">New pattern · first seen 14:04:31</p>
        <p className="mt-1 truncate font-mono text-[12.5px] text-ink">unhandled exception: assignment to entry in nil map &lt;*&gt;</p>
      </div>
      <div className="mt-5 flex flex-wrap items-center justify-end gap-2 text-[13px] font-semibold">
        <span className="inline-flex items-center gap-1.5 rounded-lg border border-line px-3 py-2">
          <Search className="size-3.5" /> View 1,284 lines
        </span>
        <span className="inline-flex items-center gap-1.5 rounded-lg bg-ink px-3 py-2 text-white">
          Resolve <Check className="size-3.5" />
        </span>
      </div>
    </div>
  );
}

function RuleMock() {
  const bars = [6, 8, 5, 7, 9, 6, 22, 7, 5, 8, 6, 7, 5, 9, 6, 8, 7, 5, 46, 30, 8, 6, 7, 5, 6, 8, 7, 6];
  return (
    <div className="animate-in rounded-2xl bg-white p-5 shadow-[0_20px_50px_rgb(29_95_207/0.12)] sm:p-7">
      <div className="flex items-center justify-between text-[12px]">
        <span className="inline-flex items-center gap-1.5 rounded-full bg-mint px-2.5 py-1 font-semibold text-mint-ink">
          <Bell className="size-3" /> New alert rule
        </span>
        <span className="text-muted">Draft</span>
      </div>
      <h4 className="mt-4 text-[clamp(1.25rem,2.4vw,1.6rem)] font-semibold leading-tight tracking-[-0.02em]">Tell me when the API starts failing.</h4>
      <div className="mt-5 flex items-center gap-2 rounded-xl border border-line px-3 py-2.5 font-mono text-[13px]">
        <Terminal className="size-4 text-muted" />
        <span className="text-violet-ink">level:</span>&gt;=error <span className="text-violet-ink">container:</span>api
      </div>
      <div className="mt-3 flex flex-wrap gap-2 text-[13px]">
        <span className="rounded-lg bg-soft px-3 py-1.5">
          more than <b>40</b> in <b>5 min</b>
        </span>
        <span className="rounded-lg bg-soft px-3 py-1.5">
          then <b>Slack #incidents</b>
        </span>
        <span className="rounded-lg bg-soft px-3 py-1.5">
          cooldown <b>15 min</b>
        </span>
      </div>
      <div className="mt-5 rounded-xl bg-soft p-4">
        <div className="flex items-center justify-between text-[12px]">
          <span className="font-semibold text-ink-2">Replayed against the last 7 days</span>
          <span className="rounded-md bg-yellow-soft px-2 py-0.5 font-semibold text-[#7a5800]">would fire 2×</span>
        </div>
        <svg viewBox="0 0 280 60" className="mt-3 h-16 w-full" aria-hidden>
          <line x1="0" y1="26" x2="280" y2="26" stroke="#ff6b4a" strokeDasharray="4 3" />
          {bars.map((v, i) => (
            <rect key={i} x={i * 10 + 1} y={58 - v} width="7" height={v} rx="1.5" fill={v > 32 ? "#ff6b4a" : "#b9b2e8"} />
          ))}
        </svg>
      </div>
      <div className="mt-5 flex flex-wrap items-center justify-end gap-2 text-[13px] font-semibold">
        <span className="rounded-lg border border-line px-3 py-2">Cancel</span>
        <span className="inline-flex items-center gap-1.5 rounded-lg bg-ink px-3 py-2 text-white">
          Save rule <Check className="size-3.5" />
        </span>
      </div>
    </div>
  );
}
