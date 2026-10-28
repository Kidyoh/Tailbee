import { GITHUB_URL } from "@/lib/site";
import { GitHubIcon } from "./icons";
import { Mark } from "./logo";

const LINKS = [
  ["Source", GITHUB_URL],
  ["Documentation", `${GITHUB_URL}#readme`],
  ["Report an issue", `${GITHUB_URL}/issues`],
  ["Releases", `${GITHUB_URL}/releases`],
];

export function BackPage() {
  return (
    <>
      <section className="mx-auto max-w-7xl px-4 pt-28 sm:px-8">
        <div className="rule-double pt-10 text-center">
          <p className="kicker text-coral-ink">Stop the presses</p>
          <h2 className="mx-auto mt-4 max-w-4xl font-display text-[3rem] leading-[0.92] tracking-[-0.02em] sm:text-[5.5rem]">
            The next incident is <em>already</em> in your logs.
          </h2>
          <p className="mx-auto mt-5 max-w-2xl font-serif text-lg italic text-ink-2 sm:text-xl">
            Run one container now, and the next time something breaks, the story is written before you open the page.
          </p>
          <div className="mt-8 flex flex-wrap items-center justify-center gap-4 font-sans text-sm font-semibold">
            <a href="#classifieds" className="bg-ink px-6 py-3 text-paper shadow-[4px_4px_0_var(--color-coral)] transition-transform hover:-translate-y-0.5">
              Install Koozle
            </a>
            <a href={GITHUB_URL} className="inline-flex items-center gap-2 border border-ink px-6 py-3 hover:bg-paper-2">
              <GitHubIcon className="size-4" /> Star on GitHub
            </a>
          </div>
        </div>
      </section>
      <footer className="mx-auto mt-24 max-w-7xl px-4 pb-10 sm:px-8">
        <div className="rule-thick grid grid-cols-1 gap-8 pt-6 font-sans text-[13px] text-ink-muted md:grid-cols-[1.2fr_1fr_1fr]">
          <div className="flex items-start gap-3">
            <Mark className="size-9 shrink-0" id="foot" />
            <p>
              <span className="font-display text-xl text-ink">The Koozle Report</span>
              <br />
              Self-hosted log intelligence for Docker. Open source, no telemetry.
            </p>
          </div>
          <nav aria-label="Footer" className="grid grid-cols-2 gap-x-6 gap-y-2">
            {LINKS.map(([l, href]) => (
              <a key={l} href={href} className="hover:text-ink hover:underline">
                {l}
              </a>
            ))}
          </nav>
          <p className="font-serif italic">
            Colophon: set in Instrument Serif, Newsreader &amp; JetBrains Mono. Printed on your own server. Incident data on this page is from the demo
            mode.
          </p>
        </div>
        <p className="mt-8 border-t border-ink/25 pt-4 text-center font-sans text-[11px] uppercase tracking-[0.16em] text-ink-faint">
          © {new Date().getFullYear()} Koozle · All the logs that are fit to grep
        </p>
      </footer>
    </>
  );
}
