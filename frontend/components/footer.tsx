import { GITHUB_URL } from "@/lib/site";
import { Mark } from "./logo";
import { LINKS } from "./links";

export function Footer() {
  return (
    <footer className="mx-auto max-w-6xl px-5 pb-10 pt-12 sm:px-8">
      <div className="flex flex-col justify-between gap-8 md:flex-row md:items-start">
        <div>
          <a href="#top" className="flex items-center gap-2" aria-label="Tailbee home">
            <Mark className="size-8" id="foot" />
            <span className="text-[20px] font-semibold tracking-[-0.03em]">tailbee</span>
          </a>
          <p className="mt-2 text-[14px] text-muted">Logs that explain themselves.</p>
        </div>
        <nav aria-label="Footer" className="flex flex-wrap gap-x-6 gap-y-2 text-[14px] text-ink-2">
          {LINKS.map((l) => (
            <a key={l.href} href={l.href} className="hover:text-ink">
              {l.label}
            </a>
          ))}
          <a href={GITHUB_URL} className="hover:text-ink">
            GitHub
          </a>
        </nav>
      </div>
      <div className="mt-10 flex flex-col justify-between gap-3 border-t border-line pt-5 text-[12.5px] text-muted sm:flex-row">
        <span>© {new Date().getFullYear()} Tailbee</span>
        <span>Product previews use demo data.</span>
        <span>Self-hosted. No telemetry.</span>
      </div>
    </footer>
  );
}
