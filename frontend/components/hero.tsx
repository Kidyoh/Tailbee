import { ArrowRight, Star } from "lucide-react";
import { DOCKER_RUN, GITHUB_URL } from "@/lib/site";
import { CopyCommand } from "./copy-command";
import { LiveConsole } from "./live-console";

export function Hero({ version }: { version: string | null }) {
  return (
    <section id="top" className="relative isolate overflow-hidden pb-24 pt-32 sm:pt-40">
      <div className="bg-grid absolute inset-0 -z-10" aria-hidden />
      <div
        className="absolute left-1/2 top-[-12rem] -z-10 h-[38rem] w-[62rem] -translate-x-1/2 rounded-full opacity-60 blur-3xl"
        style={{ background: "radial-gradient(closest-side, oklch(0.47 0.23 284 / 0.55), transparent)" }}
        aria-hidden
      />
      <div className="mx-auto grid max-w-6xl grid-cols-1 items-center gap-16 px-4 sm:px-6 lg:grid-cols-[minmax(0,1.05fr)_minmax(0,1fr)]">
        <div className="reveal min-w-0">
          <a
            href="#product"
            className="inline-flex items-center gap-2 rounded-full border border-line bg-ink-2/70 py-1 pl-1 pr-3 text-xs text-fg-muted transition-colors hover:border-violet/60 hover:text-fg"
          >
            <span className="rounded-full bg-violet/20 px-2 py-0.5 font-medium text-violet-bright">{version ? `v${version}` : "New"}</span>
            Anomaly detection, incidents & alerts
            <ArrowRight className="size-3.5" />
          </a>
          <h1 className="mt-6 text-[2.6rem] font-semibold leading-[1.04] tracking-[-0.045em] sm:text-6xl">
            Container logs that <span className="text-gradient">explain themselves.</span>
          </h1>
          <p className="mt-6 max-w-xl text-lg leading-relaxed text-fg-muted">
            Koozle tails every Docker container, keeps the history searchable, learns what normal looks like, and tells you what broke and why. One
            self-hosted binary, running in under a minute.
          </p>
          <div className="mt-8 flex flex-wrap items-center gap-3">
            <a
              href="#install"
              className="group inline-flex h-11 items-center gap-2 rounded-xl bg-fg px-5 text-sm font-semibold text-ink shadow-[0_8px_30px_-8px_oklch(0.76_0.16_290/0.6)] transition-transform hover:-translate-y-0.5"
            >
              Install in 30 seconds
              <ArrowRight className="size-4 transition-transform group-hover:translate-x-0.5" />
            </a>
            <a
              href={GITHUB_URL}
              className="inline-flex h-11 items-center gap-2 rounded-xl border border-line bg-ink-2/60 px-5 text-sm font-medium text-fg transition-colors hover:border-fg-subtle"
            >
              <Star className="size-4" />
              Star on GitHub
            </a>
          </div>
          <CopyCommand command={DOCKER_RUN} className="mt-8 max-w-xl" />
          <p className="mt-3 text-xs text-fg-subtle">Then open localhost:7070. No database, no agents, no config files.</p>
        </div>
        <div className="reveal relative min-w-0 lg:pl-4" style={{ animationDelay: "120ms" }}>
          <LiveConsole />
        </div>
      </div>
    </section>
  );
}
