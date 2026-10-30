"use client";

import { ArrowRight, CheckCircle2, HardDrive, Minus, Plus } from "lucide-react";
import { useState } from "react";
import { Heading } from "./heading";

const BYTES_PER_LINE = 400;
const RETENTION = [1, 7, 14, 30];

function fmtBytes(b: number) {
  if (b >= 1e12) return `${(b / 1e12).toFixed(1)} TB`;
  if (b >= 1e9) return `${(b / 1e9).toFixed(b >= 1e10 ? 0 : 1)} GB`;
  return `${Math.max(1, Math.round(b / 1e6))} MB`;
}
const fmtInt = (n: number) => Math.round(n).toLocaleString("en-US");

export function Calculator() {
  const [containers, setContainers] = useState(12);
  const [perContainer, setPerContainer] = useState(5);
  const [days, setDays] = useState(7);
  const linesPerDay = containers * perContainer * 86400;
  const bytes = linesPerDay * days * BYTES_PER_LINE;
  const size = fmtBytes(bytes * 1.1);
  return (
    <section id="pricing" className="mx-auto max-w-6xl scroll-mt-24 px-5 pt-28 sm:px-8 sm:pt-36">
      <Heading
        title={
          <>
            Free to run.
            <br /> Clear on disk.
          </>
        }
      >
        No seats, no ingest bill, no per-gigabyte pricing. Tailbee stores about {BYTES_PER_LINE} bytes per line including the search index. Size your disk
        here.
        <span className="mt-3 flex items-center gap-2 text-[13.5px] font-medium text-ink-2">
          <span className="size-1.5 rounded-full bg-mint-ink" /> Everything stays on your server
        </span>
      </Heading>
      <div className="mt-12 grid grid-cols-1 overflow-hidden rounded-3xl border border-line lg:grid-cols-2">
        <div className="p-6 sm:p-9">
          <h3 className="text-[22px] font-semibold tracking-[-0.02em]">Size your setup.</h3>
          <p className="mt-2 max-w-sm text-[14.5px] text-muted">Tell us roughly how chatty your containers are. Retention can be set per container or label later.</p>

          <div className="mt-8 flex items-center justify-between gap-4">
            <label htmlFor="containers" className="text-[14.5px] font-medium">
              Containers on the host
            </label>
            <div className="flex items-center gap-1 rounded-full border border-line p-1">
              <button type="button" aria-label="Fewer containers" onClick={() => setContainers((c) => Math.max(1, c - 1))} className="flex size-8 items-center justify-center rounded-full hover:bg-soft">
                <Minus className="size-4" />
              </button>
              <input
                id="containers"
                inputMode="numeric"
                value={containers}
                onChange={(e) => setContainers(Math.min(500, Math.max(1, Number(e.target.value.replace(/\D/g, "")) || 1)))}
                className="w-10 bg-transparent text-center text-[17px] font-semibold tabular-nums outline-none"
              />
              <button type="button" aria-label="More containers" onClick={() => setContainers((c) => Math.min(500, c + 1))} className="flex size-8 items-center justify-center rounded-full hover:bg-soft">
                <Plus className="size-4" />
              </button>
            </div>
          </div>

          <div className="mt-8">
            <div className="flex items-baseline justify-between">
              <label htmlFor="rate" className="text-[14.5px] font-medium">
                Lines per second, per container
              </label>
              <span className="text-[14.5px] font-semibold tabular-nums">{perContainer}</span>
            </div>
            <input id="rate" type="range" min={1} max={100} value={perContainer} onChange={(e) => setPerContainer(Number(e.target.value))} className="mt-3 w-full accent-[#2b7340]" />
            <div className="mt-1 flex justify-between text-[12px] text-muted">
              <span>Quiet</span>
              <span>Very chatty</span>
            </div>
          </div>

          <fieldset className="mt-8">
            <legend className="text-[14.5px] font-medium">Keep logs for</legend>
            <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4">
              {RETENTION.map((d) => (
                <label
                  key={d}
                  className={`flex cursor-pointer items-center justify-center gap-2 rounded-xl border px-3 py-3 text-[14px] transition-colors ${days === d ? "border-mint-ink/50 bg-mint font-semibold text-mint-ink" : "border-line hover:bg-soft"}`}
                >
                  <input type="radio" name="retention" value={d} checked={days === d} onChange={() => setDays(d)} className="accent-[#2b7340]" />
                  {d === 1 ? "1 day" : `${d} days`}
                </label>
              ))}
            </div>
          </fieldset>

          <ul className="mt-8 flex flex-col gap-2 border-t border-line pt-6 text-[13.5px] text-ink-2">
            {["Every line searchable for as long as you keep it.", "Old days are dropped whole; nothing to vacuum.", "Disk cap and age limit both configurable."].map((t) => (
              <li key={t} className="flex items-center gap-2">
                <CheckCircle2 className="size-4 text-mint-ink" /> {t}
              </li>
            ))}
          </ul>
        </div>

        <div className="bg-yellow-soft p-4 sm:p-8">
          <div className="flex h-full flex-col rounded-2xl bg-white p-6 shadow-[0_10px_30px_rgb(122_88_0/0.08)]">
            <div className="flex items-center justify-between">
              <span className="flex items-center gap-2 text-[15px] font-semibold">
                <HardDrive className="size-5 text-violet-ink" /> Your estimate
              </span>
              <span className="text-[12px] text-muted">one host</span>
            </div>
            <dl className="mt-6 flex flex-col text-[14px]">
              <div className="flex justify-between border-b border-line py-3">
                <dt className="text-muted">Lines per day</dt>
                <dd className="font-semibold tabular-nums">{fmtInt(linesPerDay)}</dd>
              </div>
              <div className="flex justify-between border-b border-line py-3">
                <dt className="text-muted">Kept for</dt>
                <dd className="font-semibold">{days === 1 ? "1 day" : `${days} days`}</dd>
              </div>
              <div className="flex justify-between border-b border-line py-3">
                <dt className="text-muted">Price</dt>
                <dd className="font-semibold">$0 · forever</dd>
              </div>
            </dl>
            <p className="mt-6 text-[13px] text-muted">Disk to set aside (with 10% headroom)</p>
            <p className="text-[clamp(2.4rem,5vw,3.2rem)] font-semibold leading-tight tracking-[-0.04em] tabular-nums" aria-live="polite">
              {size}
            </p>
            <p className="mt-1 font-mono text-[12px] text-muted">
              TAILBEE_RETENTION={days}d · TAILBEE_RETENTION_SIZE={size.replace(" ", "")}
            </p>
            <a href="#install" className="mt-auto inline-flex items-center justify-between gap-2 rounded-full bg-yellow px-5 py-3 text-[14.5px] font-semibold hover:bg-yellow-2 max-lg:mt-8">
              Install Tailbee <ArrowRight className="size-4" />
            </a>
          </div>
        </div>
      </div>
      <p className="mt-4 text-center text-[12.5px] text-muted">An estimate. Real usage depends on line length; Tailbee shows exact disk use on its overview.</p>
    </section>
  );
}
