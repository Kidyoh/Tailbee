"use client";

import { createContext, useContext, useEffect, useState, type ReactNode } from "react";

/**
 * One scripted incident, replayed on a loop, shared by the seismograph and the incident
 * slip so they stay in step: calm traffic, a deploy, errors spike, the incident opens, an
 * alert goes out, the release is rolled back, resolved.
 */
export const CYCLE = 26; // seconds
export const T = { deploy: 7, spikeStart: 9, opened: 11, alerted: 13.5, rollback: 18.5, resolved: 20.5 } as const;

export type Phase = "calm" | "deployed" | "spiking" | "opened" | "alerted" | "resolved";

export function phaseAt(t: number): Phase {
  const s = ((t % CYCLE) + CYCLE) % CYCLE;
  if (s >= T.resolved) return "resolved";
  if (s >= T.alerted) return "alerted";
  if (s >= T.opened) return "opened";
  if (s >= T.spikeStart) return "spiking";
  if (s >= T.deploy) return "deployed";
  return "calm";
}

/** Log volume (0..1) at story time t: noise, a diurnal wobble, and the incident envelope. */
export function volumeAt(t: number): number {
  const s = ((t % CYCLE) + CYCLE) % CYCLE;
  const noise = 0.5 * Math.sin(t * 7.3) * Math.sin(t * 2.9) + 0.35 * Math.sin(t * 13.1 + 1.3) * Math.sin(t * 0.7);
  let v = 0.2 + 0.06 * noise;
  if (s > T.spikeStart && s < T.rollback + 1.5) {
    const rise = Math.min(1, (s - T.spikeStart) / 1.6);
    const fall = s > T.rollback ? Math.max(0, 1 - (s - T.rollback) / 1.5) : 1;
    v += (0.48 + 0.2 * Math.abs(Math.sin(t * 9.7))) * rise * fall;
  }
  return Math.max(0.04, Math.min(0.98, v));
}

const Ctx = createContext<{ time: number; still: boolean }>({ time: T.opened + 1.2, still: true });

/** Story time in seconds. Starts on a frame that tells the story (incident just opened) so
 *  the server render and reduced-motion visitors see the interesting moment; the live clock
 *  starts just before the deploy so the incident unfolds within seconds of arriving. */
export function StoryProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState({ time: T.opened + 1.2, still: true });
  useEffect(() => {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const start = performance.now();
    let raf = 0;
    let last = 0;
    const tick = (now: number) => {
      raf = requestAnimationFrame(tick);
      if (now - last < 33) return; // ~30 fps is plenty for a pen recorder
      last = now;
      setState({ time: T.deploy - 1.5 + (now - start) / 1000, still: false });
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, []);
  return <Ctx.Provider value={state}>{children}</Ctx.Provider>;
}

export const useStory = () => useContext(Ctx);
