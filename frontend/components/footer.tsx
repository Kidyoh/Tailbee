import { ArrowRight, ArrowUpRight } from "lucide-react";
import { GITHUB_URL } from "@/lib/site";
import { Mark } from "./logo";
import { LINKS } from "./links";
import { Scene } from "./scene";

export function Cta() {
  return (
    <div className="px-2 pt-28 sm:px-2.5 sm:pt-36">
      <Scene glow creatures={false} className="h-[480px] rounded-[22px] sm:h-[540px] sm:rounded-[28px]">
        <div className="relative z-10 mx-auto flex max-w-2xl flex-col items-center px-5 pt-12 text-center text-white [text-shadow:0_2px_0_rgb(18_70_160/0.25)] sm:pt-14">
          <h2 className="title text-[clamp(2.2rem,5.4vw,3.6rem)]">
            Let&apos;s make your next
            <br /> incident a short one.
          </h2>
          <p className="mt-4 text-[17px] font-medium text-white [text-shadow:0_1px_12px_rgb(20_80_180/0.6)]">One container. Thirty seconds. Every log, already read.</p>
          <div className="mt-7 flex flex-wrap justify-center gap-3 [text-shadow:none]">
            <a href="#install" className="inline-flex items-center gap-2 rounded-full bg-yellow px-6 py-3 text-[15px] font-semibold text-ink shadow-[0_4px_0_rgb(201_150_0/0.45)] hover:bg-yellow-2">
              Install Koozle <ArrowRight className="size-4" />
            </a>
            <a href={GITHUB_URL} className="inline-flex items-center gap-2 rounded-full bg-white px-6 py-3 text-[15px] font-semibold text-ink shadow-[0_4px_0_rgb(18_70_160/0.2)]">
              Star on GitHub <ArrowUpRight className="size-4" />
            </a>
          </div>
        </div>
      </Scene>
    </div>
  );
}

export function Footer() {
  return (
    <footer className="mx-auto max-w-6xl px-5 pb-10 pt-12 sm:px-8">
      <div className="flex flex-col justify-between gap-8 md:flex-row md:items-start">
        <div>
          <a href="#top" className="flex items-center gap-2" aria-label="Koozle home">
            <Mark className="size-8" id="foot" />
            <span className="text-[20px] font-semibold tracking-[-0.03em]">koozle</span>
          </a>
          <p className="mt-2 text-[14px] text-muted">Logs that explain themselves.</p>
        </div>
        <nav aria-label="Footer" className="flex flex-wrap gap-x-6 gap-y-2 text-[14px] text-ink-2">
          {LINKS.map((l) => (
            <a key={l.href} href={l.href} className="hover:text-ink">
              {l.label}
            </a>
          ))}
          <a href={`${GITHUB_URL}#readme`} className="hover:text-ink">
            Docs
          </a>
          <a href={GITHUB_URL} className="hover:text-ink">
            GitHub
          </a>
        </nav>
      </div>
      <div className="mt-10 flex flex-col justify-between gap-3 border-t border-line pt-5 text-[12.5px] text-muted sm:flex-row">
        <span>© {new Date().getFullYear()} Koozle</span>
        <span>Product previews use demo data.</span>
        <span>Self-hosted. No telemetry.</span>
      </div>
    </footer>
  );
}
