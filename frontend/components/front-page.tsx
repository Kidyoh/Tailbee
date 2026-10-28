import { ArrowRight } from "lucide-react";
import { DOCKER_RUN, GITHUB_URL } from "@/lib/site";
import { CopyCommand } from "./copy-command";
import { IncidentSlip } from "./incident-slip";
import { Seismograph } from "./seismograph";
import { StoryProvider } from "./story";
import { Wire } from "./wire";

export function FrontPage() {
  return (
    <section id="front" className="mx-auto max-w-7xl px-4 pt-8 sm:px-8">
      <StoryProvider>
        <div className="grid grid-cols-1 gap-10 lg:grid-cols-12 lg:gap-0">
          <article className="reveal lg:col-span-8 lg:border-r lg:border-ink/30 lg:pr-10">
            <p className="kicker flex items-center gap-2 text-coral-ink">
              <span className="inline-block size-2 animate-blink rounded-full bg-coral" />
              Breaking · Filed automatically at 14:05 UTC
            </p>
            <h1 className="mt-3 font-display text-[3.4rem] leading-[0.92] tracking-[-0.02em] sm:text-[5.4rem] lg:text-[6.4rem]">
              Your logs, <em className="text-coral">already</em> investigated.
            </h1>
            <p className="mt-6 max-w-2xl font-serif text-xl italic leading-snug text-ink-2 sm:text-[1.6rem]">
              A twenty-megabyte binary tails every container, remembers every line, and files the incident report before you have opened your laptop.
            </p>
            <p className="mt-5 border-y border-ink/30 py-2 font-sans text-[12.5px] text-ink-muted">
              By <span className="font-semibold text-ink">the Koozle desk</span> · Reporting from <span className="font-mono">/var/run/docker.sock</span> · 4 min read
            </p>
            <div className="mt-6 gap-8 font-serif text-[17px] leading-[1.6] text-ink-2 sm:columns-2 columns-news">
              <p className="dropcap">
                At 14:02 a routine deploy went out. By 14:04 the API was throwing a new error nobody had seen before, and by 14:05 a report like the
                one opposite was waiting in the on-call channel: what broke, where, how badly, and the release that preceded it.
              </p>
              <p className="mt-4">
                Koozle does this without a log pipeline. Mount the Docker socket, and it tails every container, indexes every line for search, clusters
                them into patterns and learns what normal looks like for each service — hour by hour.
              </p>
              <p className="mt-4">
                When normal stops, it groups what happened together into a single incident and tells you — on Slack, Discord, Telegram, email or a
                webhook. No agents, no database, no YAML to write first.
              </p>
            </div>
            <div className="mt-8 flex flex-wrap items-center gap-4">
              <a href="#classifieds" className="group inline-flex h-12 items-center gap-2 bg-ink px-6 font-sans text-[15px] font-medium text-paper transition-colors hover:bg-coral">
                Install it — thirty seconds
                <ArrowRight className="size-4 transition-transform group-hover:translate-x-1" />
              </a>
              <a href={GITHUB_URL} className="font-sans text-[15px] font-medium underline decoration-ink/40 underline-offset-[6px] hover:decoration-coral">
                Read the source on GitHub →
              </a>
            </div>
          </article>
          <div className="reveal flex flex-col gap-8 lg:col-span-4 lg:pl-10" style={{ animationDelay: "120ms" }}>
            <IncidentSlip />
            <div>
              <p className="kicker mb-2 text-ink-muted">One command</p>
              <CopyCommand command={DOCKER_RUN} />
              <p className="mt-2 font-sans text-[12px] text-ink-muted">Then open localhost:7070. Setup code is in the log.</p>
            </div>
          </div>
        </div>
        <div className="mt-12">
          <Seismograph />
        </div>
      </StoryProvider>
      <Wire />
    </section>
  );
}
