import { ArrowRight } from "lucide-react";
import { GITHUB_URL, RELEASES_URL } from "@/lib/site";
import { GitHubIcon } from "./icons";
import { Mark, Wordmark } from "./logo";

export function Cta() {
  return (
    <section className="mx-auto max-w-6xl px-4 pb-28 sm:px-6">
      <div className="ring-gradient relative isolate overflow-hidden rounded-3xl bg-ink-2 px-6 py-16 text-center sm:px-16">
        <div
          className="absolute inset-x-0 -top-40 -z-10 mx-auto h-80 w-[40rem] rounded-full opacity-70 blur-3xl"
          style={{ background: "radial-gradient(closest-side, oklch(0.47 0.23 284 / 0.6), transparent)" }}
          aria-hidden
        />
        <Mark className="mx-auto size-14 animate-float" id="cta" />
        <h2 className="mx-auto mt-6 max-w-2xl text-3xl font-semibold tracking-[-0.035em] sm:text-4xl">Stop grepping. Start knowing.</h2>
        <p className="mx-auto mt-4 max-w-xl text-lg text-fg-muted">Your containers are already writing the story. Koozle reads it for you.</p>
        <div className="mt-8 flex flex-wrap justify-center gap-3">
          <a href="#install" className="inline-flex h-11 items-center gap-2 rounded-xl bg-fg px-5 text-sm font-semibold text-ink transition-transform hover:-translate-y-0.5">
            Install Koozle
            <ArrowRight className="size-4" />
          </a>
          <a href={GITHUB_URL} className="inline-flex h-11 items-center gap-2 rounded-xl border border-line px-5 text-sm font-medium transition-colors hover:border-fg-subtle">
            <GitHubIcon className="size-4" />
            View source
          </a>
        </div>
      </div>
    </section>
  );
}

export function Footer() {
  return (
    <footer className="border-t border-line-soft">
      <div className="mx-auto flex max-w-6xl flex-col gap-8 px-4 py-12 sm:flex-row sm:items-start sm:px-6">
        <div className="max-w-xs">
          <Wordmark id="footer" />
          <p className="mt-3 text-sm text-fg-subtle">Self-hosted container log intelligence. One binary, every answer.</p>
        </div>
        <nav aria-label="Footer" className="grid flex-1 grid-cols-2 gap-8 text-sm sm:ml-auto sm:max-w-md sm:grid-cols-3">
          <div className="flex flex-col gap-2.5">
            <span className="font-medium text-fg">Product</span>
            <a className="text-fg-subtle hover:text-fg" href="#features">Features</a>
            <a className="text-fg-subtle hover:text-fg" href="#product">Screens</a>
            <a className="text-fg-subtle hover:text-fg" href="#install">Install</a>
          </div>
          <div className="flex flex-col gap-2.5">
            <span className="font-medium text-fg">Resources</span>
            <a className="text-fg-subtle hover:text-fg" href={`${GITHUB_URL}#readme`}>Documentation</a>
            <a className="text-fg-subtle hover:text-fg" href={`${GITHUB_URL}#security`}>Security</a>
            <a className="text-fg-subtle hover:text-fg" href={`${RELEASES_URL}/latest.json`}>Releases</a>
          </div>
          <div className="flex flex-col gap-2.5">
            <span className="font-medium text-fg">Project</span>
            <a className="text-fg-subtle hover:text-fg" href={GITHUB_URL}>GitHub</a>
            <a className="text-fg-subtle hover:text-fg" href={`${GITHUB_URL}/issues`}>Issues</a>
            <a className="text-fg-subtle hover:text-fg" href="#faq">FAQ</a>
          </div>
        </nav>
      </div>
      <div className="border-t border-line-soft">
        <p className="mx-auto max-w-6xl px-4 py-6 text-xs text-fg-subtle sm:px-6">© {new Date().getFullYear()} Koozle. Made for people who read logs at 3 a.m.</p>
      </div>
    </footer>
  );
}
