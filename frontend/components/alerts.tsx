import { ArrowRight, ArrowUpRight, BellRing, Check, Clock, MessageSquare } from "lucide-react";
import { GITHUB_URL } from "@/lib/site";
import { Scene } from "./scene";

const POINTS = [
  { Icon: MessageSquare, text: "Slack, Discord, Telegram, email or a signed webhook." },
  { Icon: Clock, text: "Cooldowns, quiet hours and grouping, so one problem is one message." },
  { Icon: BellRing, text: "Rehearsed against last week's logs before you save the rule." },
];

export function Alerts() {
  return (
    <section className="mx-auto grid max-w-6xl grid-cols-1 items-center gap-12 px-5 pt-28 sm:px-8 sm:pt-36 lg:grid-cols-2">
      <div>
        <h2 className="title text-[clamp(2.3rem,5vw,3.5rem)]">
          Good alerts deserve
          <br /> good timing.
        </h2>
        <p className="mt-5 max-w-md text-[16px] leading-relaxed text-muted">
          Koozle waits for a real change against a learned baseline, groups what belongs together, and sends one message with the answer already in it.
        </p>
        <ul className="mt-7 flex flex-col gap-3.5">
          {POINTS.map(({ Icon, text }) => (
            <li key={text} className="flex items-center gap-3 text-[15px] text-ink-2">
              <Icon className="size-4 shrink-0 text-violet-ink" /> {text}
            </li>
          ))}
        </ul>
        <div className="mt-8 flex flex-wrap items-center gap-5">
          <a href="#install" className="inline-flex items-center gap-2 rounded-full bg-yellow px-5 py-2.5 text-[14.5px] font-semibold hover:bg-yellow-2">
            Set up alerts <ArrowRight className="size-4" />
          </a>
          <a href={`${GITHUB_URL}#readme`} className="inline-flex items-center gap-1 text-[14px] font-semibold underline-offset-4 hover:underline">
            Read the docs <ArrowUpRight className="size-4" />
          </a>
        </div>
      </div>
      <Scene className="flex aspect-[4/3.6] items-center justify-center rounded-3xl p-5 sm:aspect-[4/3.3]" creatures={false}>
        <div className="relative z-10 w-full max-w-sm -rotate-2 rounded-2xl bg-white p-5 shadow-[0_24px_60px_rgb(18_70_160/0.3)]">
          <div className="flex items-center gap-2 text-[13.5px] font-semibold">
            <span className="flex size-6 items-center justify-center rounded-full bg-peach text-coral-ink">
              <BellRing className="size-3.5" />
            </span>
            Incident opened in #incidents
          </div>
          <p className="mt-5 text-center text-[13px] text-muted">Errors in api right now</p>
          <p className="mt-1 text-center font-semibold tracking-[-0.04em] text-ink">
            <span className="text-[3.4rem] leading-none">312</span>
            <span className="text-[1.3rem] text-muted">/min</span>
          </p>
          <p className="mt-1 text-center text-[13px] text-muted">usually 4 at this hour</p>
          <div className="mt-5 flex items-center gap-2 border-t border-line pt-3 text-[13px]">
            <Check className="size-4 text-mint-ink" /> Started 2 min after deploy api:2.5.0-rc.3
          </div>
          <div className="mt-2 flex items-center justify-between rounded-lg bg-soft px-3 py-2 text-[13px]">
            <span>Next stop: the 1,284 lines</span>
            <ArrowUpRight className="size-4" />
          </div>
        </div>
        <div className="absolute inset-x-0 bottom-5 z-10 flex justify-center gap-2 text-[12px] font-semibold">
          {["Slack", "Discord", "Telegram", "Email"].map((c) => (
            <span key={c} className="rounded-full bg-white/90 px-3 py-1 shadow-sm">
              {c}
            </span>
          ))}
        </div>
      </Scene>
    </section>
  );
}
