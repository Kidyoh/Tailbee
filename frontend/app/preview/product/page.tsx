// Homepage candidate 2 · "Product": light and screenshot-led, the product sells itself.
import { ArrowRight, ArrowUpRight, BellRing, Check, Cpu, Radar, Sparkles } from "lucide-react";
import Image from "next/image";
import { CopyCommand } from "@/components/copy-command";
import { Faq } from "@/components/faq";
import { Cta, Footer } from "@/components/footer";
import { Wordmark } from "@/components/logo";
import { GITHUB_URL, INSTALL_SH } from "@/lib/site";

export const metadata = { title: "Tailbee · design 2 (Product)", robots: { index: false } };

const WORKS_WITH = ["Docker", "Compose", "Kubernetes", "Vercel", "Slack", "Teams", "Discord", "Telegram", "Email", "Webhooks"];

const ROWS = [
  {
    eyebrow: "Live logs",
    title: "Every container, one stream.",
    text: "Tail the whole fleet at once, colour-coded by level, in true time order across hosts. Pause, split, jump to an incident's first line.",
    points: ["JSON and logfmt fields as filters", "Request IDs link related lines", "Millisecond order across hosts"],
    shot: "live-logs-light",
    h: 1000,
  },
  {
    eyebrow: "Patterns",
    title: "A million lines, forty patterns.",
    text: "Tailbee mines templates from every line as it arrives, so you read what changed instead of scrolling past what didn't.",
    points: ["New patterns after a deploy stand out", "Compare any two time ranges", "Silence a pattern you don't care about"],
    shot: "patterns-light",
    h: 1000,
  },
  {
    eyebrow: "Incidents",
    title: "The story, not the symptoms.",
    text: "Anomalies across services that start together become one incident, lined up with the deploy, restart or OOM kill that came first.",
    points: ["Learned baselines, no thresholds to tune", "Crash loops, silences and spikes", "The first bad line, one click away"],
    shot: "incident-light",
    h: 3993,
  },
];

function Floating({ className, children }: { className?: string; children: React.ReactNode }) {
  return <div className={`absolute hidden rounded-2xl border border-line bg-white/95 p-3.5 shadow-[0_18px_50px_rgb(25_21_54/0.16)] backdrop-blur lg:block ${className ?? ""}`}>{children}</div>;
}

export default function Product() {
  return (
    <div className="bg-page text-ink">
      <header className="mx-auto flex max-w-6xl items-center gap-6 px-5 py-5">
        <Wordmark className="h-7" id="prod" />
        <nav className="ml-auto hidden items-center gap-6 text-[14px] text-muted md:flex">
          <a href="#features" className="hover:text-ink">Features</a>
          <a href="#install" className="hover:text-ink">Install</a>
          <a href="/docs" className="hover:text-ink">Docs</a>
          <a href={GITHUB_URL} className="hover:text-ink">GitHub</a>
        </nav>
        <a href="/demo" className="ml-auto rounded-full bg-ink px-4 py-1.5 text-[13.5px] font-medium text-white hover:bg-ink-2 md:ml-0">
          Live demo
        </a>
      </header>

      <section className="relative overflow-hidden">
        <div aria-hidden className="absolute inset-x-0 top-0 h-[640px] bg-[radial-gradient(50%_60%_at_50%_0%,#eeeaff,transparent_70%)]" />
        <div className="relative mx-auto max-w-4xl px-5 pt-16 text-center lg:pt-24">
          <a href="/docs/setup" className="inline-flex items-center gap-2 rounded-full border border-line bg-white px-3 py-1 text-[13px] text-ink-2 shadow-sm hover:border-violet/40">
            <span className="rounded-full bg-violet px-2 py-px text-[11px] font-semibold text-white">New</span>
            One command adds a server, with self-updating agents
            <ArrowRight className="size-3.5" />
          </a>
          <h1 className="mt-7 text-balance text-[clamp(2.7rem,6.5vw,4.8rem)] font-semibold leading-[1.02] tracking-[-0.045em]">Container logs that explain themselves.</h1>
          <p className="mx-auto mt-6 max-w-2xl text-pretty text-[18px] leading-relaxed text-muted">
            Tailbee collects every container&apos;s logs, finds the patterns, spots the incident and shows you what changed. Self-hosted, free, running in thirty seconds.
          </p>
          <div className="mt-8 flex flex-wrap justify-center gap-3">
            <a href="#install" className="inline-flex items-center gap-2 rounded-full bg-violet px-6 py-3 text-[15px] font-semibold text-white shadow-[0_8px_24px_rgb(91_61_245/0.35)] hover:bg-violet-ink">
              Get started <ArrowRight className="size-4" />
            </a>
            <a href="/demo" className="inline-flex items-center gap-2 rounded-full border border-line bg-white px-6 py-3 text-[15px] font-semibold hover:border-ink/30">
              Explore the live demo <ArrowUpRight className="size-4" />
            </a>
          </div>
        </div>

        <div className="relative mx-auto mt-16 max-w-6xl px-5 [perspective:2000px]">
          <div className="origin-top rounded-3xl border border-line bg-white p-2 shadow-[0_50px_120px_rgb(25_21_54/0.18)] lg:[transform:rotateX(8deg)]">
            <div className="flex items-center gap-1.5 px-3 py-2">
              <span className="size-2.5 rounded-full bg-[#ff6b4a]" />
              <span className="size-2.5 rounded-full bg-yellow" />
              <span className="size-2.5 rounded-full bg-[#4fc36b]" />
              <span className="mx-auto rounded-md bg-soft px-3 py-0.5 font-mono text-[11.5px] text-muted">logs.example.com</span>
            </div>
            <Image src="/screenshots/overview-light.png" alt="The Tailbee overview" width={1600} height={2066} priority className="h-[min(62vw,640px)] w-full rounded-2xl object-cover object-top" />
          </div>
          <Floating className="-left-2 top-24 w-64">
            <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-coral-ink">
              <Radar className="size-3.5" /> Incident
            </div>
            <p className="mt-1 text-[13.5px] font-semibold">Error spike in api</p>
            <p className="text-[12px] text-muted">40 s after deploy 2.5.0 · 3 services</p>
          </Floating>
          <Floating className="-right-2 top-56 w-60">
            <div className="flex items-center gap-2 text-[12px] font-medium">
              <BellRing className="size-4 text-violet" /> Alert sent to Teams
            </div>
            <p className="mt-1 text-[12px] text-muted">#on-call · &ldquo;api 5xx above 2%&rdquo;</p>
          </Floating>
          <Floating className="-right-6 bottom-16 w-56">
            <div className="flex items-center gap-3">
              <svg viewBox="0 0 40 40" className="size-11 -rotate-90">
                <circle cx="20" cy="20" r="16" fill="none" stroke="#eeeaff" strokeWidth="5" />
                <circle cx="20" cy="20" r="16" fill="none" stroke="#5b3df5" strokeWidth="5" strokeLinecap="round" strokeDasharray="100.5" strokeDashoffset="72" />
              </svg>
              <div>
                <div className="flex items-center gap-1 text-[12px] text-muted">
                  <Cpu className="size-3.5" /> CPU
                </div>
                <div className="text-[18px] font-semibold tabular-nums">28%</div>
              </div>
            </div>
          </Floating>
        </div>
      </section>

      <section className="mx-auto max-w-6xl px-5 py-16">
        <p className="text-center text-[13px] font-medium text-muted">Works with what you already run</p>
        <div className="mt-5 flex flex-wrap justify-center gap-2">
          {WORKS_WITH.map((w) => (
            <span key={w} className="rounded-full border border-line px-4 py-1.5 text-[14px] font-medium text-ink-2">
              {w}
            </span>
          ))}
        </div>
      </section>

      <section id="features" className="mx-auto flex max-w-6xl flex-col gap-24 px-5 py-12">
        {ROWS.map((r, i) => (
          <div key={r.title} className="grid items-center gap-10 lg:grid-cols-2">
            <div className={i % 2 ? "lg:order-2" : ""}>
              <p className="text-[13px] font-semibold uppercase tracking-[0.16em] text-violet">{r.eyebrow}</p>
              <h2 className="mt-3 text-[clamp(1.9rem,3.6vw,2.6rem)] font-semibold leading-tight tracking-[-0.03em]">{r.title}</h2>
              <p className="mt-4 text-[16.5px] leading-relaxed text-muted">{r.text}</p>
              <ul className="mt-6 flex flex-col gap-2.5">
                {r.points.map((p) => (
                  <li key={p} className="flex items-center gap-2.5 text-[15px]">
                    <span className="flex size-5 items-center justify-center rounded-full bg-mint text-mint-ink">
                      <Check className="size-3.5" />
                    </span>
                    {p}
                  </li>
                ))}
              </ul>
            </div>
            <div className="overflow-hidden rounded-3xl border border-line bg-soft p-2 shadow-[0_24px_60px_rgb(25_21_54/0.1)]">
              <Image src={`/screenshots/${r.shot}.png`} alt={`Tailbee ${r.eyebrow}`} width={1600} height={r.h} className="h-[360px] w-full rounded-2xl object-cover object-top" />
            </div>
          </div>
        ))}
      </section>

      <section className="mx-auto mt-24 max-w-6xl px-5">
        <div className="grid gap-px overflow-hidden rounded-3xl border border-line bg-line sm:grid-cols-3">
          {[
            ["20 MB", "one binary with UI, storage and alerting"],
            ["30 s", "from curl to your first log line"],
            ["0", "databases or YAML forests to babysit"],
          ].map(([n, t]) => (
            <div key={n} className="bg-white p-8 text-center">
              <div className="text-[44px] font-semibold tracking-[-0.04em] text-violet">{n}</div>
              <div className="mt-1 text-[14.5px] text-muted">{t}</div>
            </div>
          ))}
        </div>
      </section>

      <section id="install" className="mx-auto max-w-3xl px-5 py-24 text-center">
        <Sparkles className="mx-auto size-6 text-violet" />
        <h2 className="mt-3 text-[clamp(1.9rem,3.6vw,2.6rem)] font-semibold tracking-[-0.03em]">Install it, answer three questions, done.</h2>
        <p className="mx-auto mt-3 max-w-xl text-muted">The installer fetches one binary; setup creates your admin, points your domain and gets HTTPS.</p>
        <CopyCommand command={`${INSTALL_SH}\nsudo tailbee setup`} className="mx-auto mt-8 max-w-xl text-left" />
      </section>

      <main>
        <Faq />
        <Cta />
      </main>
      <Footer />
    </div>
  );
}
