import { ArrowRight, ArrowUpRight } from "lucide-react";
import { GITHUB_URL } from "@/lib/site";
import { Nav } from "./nav";
import { Scene } from "./scene";

export function Hero({ version }: { version: string | null }) {
  return (
    <div id="top" className="p-2 sm:p-2.5">
      <Scene glow className="h-[max(640px,min(820px,96svh))] rounded-[22px] sm:rounded-[28px]">
        <Nav />
        <div className="relative z-10 mx-auto flex max-w-3xl flex-col items-center px-5 pt-[clamp(6rem,14svh,8.5rem)] text-center text-white [text-shadow:0_2px_0_rgb(18_70_160/0.25)]">
          <a
            href="#install"
            className="animate-in inline-flex items-center gap-2 rounded-full bg-white/90 px-3 py-1 text-[12.5px] font-medium text-ink shadow-sm [text-shadow:none] hover:bg-white"
          >
            <span className="size-1.5 rounded-full bg-coral" />
            {version ? `v${version} is out` : "Free & self-hosted"} · one 20 MB container
          </a>
          <h1 className="title animate-in mt-6 text-[clamp(3rem,8.4vw,5.6rem)] font-semibold leading-[0.98] tracking-[-0.045em] [animation-delay:60ms]">
            Logs that explain
            <br /> themselves.
          </h1>
          <p className="animate-in mt-6 max-w-xl text-[clamp(1.05rem,1.7vw,1.25rem)] font-medium leading-snug text-white [animation-delay:120ms] [text-shadow:0_1px_12px_rgb(20_80_180/0.6),0_1px_0_rgb(18_70_160/0.35)]">
            Tailbee tails every Docker container, remembers every line, and tells you what broke — and why — before you&apos;ve opened a terminal.
          </p>
          <div className="animate-in mt-8 flex flex-wrap items-center justify-center gap-3 [text-shadow:none] [animation-delay:180ms]">
            <a href="#install" className="inline-flex items-center gap-2 rounded-full bg-yellow px-6 py-3 text-[15px] font-semibold text-ink shadow-[0_4px_0_rgb(201_150_0/0.45)] transition-transform hover:-translate-y-0.5 hover:bg-yellow-2">
              Install in 30 seconds <ArrowRight className="size-4" />
            </a>
            <a href={GITHUB_URL} className="inline-flex items-center gap-2 rounded-full bg-white px-6 py-3 text-[15px] font-semibold text-ink shadow-[0_4px_0_rgb(18_70_160/0.2)] transition-transform hover:-translate-y-0.5">
              Star on GitHub <ArrowUpRight className="size-4" />
            </a>
          </div>
          <p className="animate-in mt-5 text-[13px] font-medium text-white/90 [animation-delay:240ms]">Docker &amp; Compose · Linux and macOS · No database to run.</p>
        </div>
      </Scene>
    </div>
  );
}

const RUNS = ["Docker", "Compose", "Linux", "macOS"];
const ALERTS = ["Slack", "Discord", "Telegram", "Email", "Webhooks"];

export function Strip() {
  return (
    <div className="mx-auto max-w-6xl px-5 sm:px-8">
      <div className="flex flex-col items-center justify-between gap-4 border-b border-line py-6 text-[13.5px] text-muted md:flex-row">
        <span>Made for the way you run containers.</span>
        <div className="flex flex-wrap items-center justify-center gap-x-6 gap-y-2">
          <span className="flex items-center gap-4">
            {RUNS.map((r) => (
              <span key={r} className="font-medium text-ink-2">
                {r}
              </span>
            ))}
          </span>
          <span className="hidden h-4 w-px bg-line sm:block" />
          <span className="flex flex-wrap items-center justify-center gap-x-4 gap-y-1">
            <span>Alerts to</span>
            {ALERTS.map((a) => (
              <span key={a} className="font-bold tracking-[-0.01em] text-ink">
                {a}
              </span>
            ))}
          </span>
        </div>
      </div>
    </div>
  );
}
