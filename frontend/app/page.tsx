import { ArrowRight, ArrowUpRight, BellRing, Cpu, Eye, Layers, Radar, Search, ShieldCheck, Workflow } from "lucide-react";
import Image from "next/image";
import { Faq } from "@/components/faq";
import { Footer } from "@/components/footer";
import { HiveHero } from "@/components/hive/hive-hero";
import { InstallPicker } from "@/components/hive/install-picker";
import { LogStream } from "@/components/hive/log-stream";
import { QueryPlayground } from "@/components/hive/query-playground";
import { LINKS } from "@/components/links";
import { Wordmark } from "@/components/logo";
import { GITHUB_URL } from "@/lib/site";
import { getLatestRelease } from "@/lib/releases";

export const revalidate = 3600;
export const metadata = { alternates: { canonical: "/" } };

const hexClip = "[clip-path:polygon(25%_5%,75%_5%,100%_50%,75%_95%,25%_95%,0_50%)]";
const honeycomb = `url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='56' height='98' viewBox='0 0 56 98'%3E%3Cpath d='M28 66L0 50V16L28 0l28 16v34L28 66zm0 32L0 82V50l28 16 28-16v32L28 98z' fill='none' stroke='%23191536' stroke-width='1.5'/%3E%3C/svg%3E")`;

const WORKS_WITH = ["Docker", "Compose", "Kubernetes", "Vercel", "Linux", "macOS", "Slack", "Teams", "Discord", "Telegram", "Email", "Webhooks"];

const HOW = [
  { icon: <Eye />, title: "Watch", text: "Tailbee follows every container on the server, and every server you add, from the very first line." },
  { icon: <Radar />, title: "Notice", text: "It learns what normal looks like per service and hour, and flags spikes, new errors, silences and crash loops." },
  { icon: <Workflow />, title: "Explain", text: "Related anomalies become one incident, next to the deploy, restart or OOM kill that came first." },
];

const FEATURES = [
  { icon: <Search />, title: "Search", text: "level:>=error container:api \"timeout\"" },
  { icon: <Layers />, title: "Patterns", text: "Millions of lines fold into a few templates" },
  { icon: <BellRing />, title: "Alerts", text: "Slack, Teams, Discord, Telegram, email, webhooks" },
  { icon: <Cpu />, title: "Resources", text: "Live CPU and memory for every container" },
  { icon: <Workflow />, title: "Fleet", text: "One command per server, Kubernetes, Vercel" },
  { icon: <ShieldCheck />, title: "Yours", text: "Self-hosted and open source; logs stay on your servers" },
];

function SectionTitle({ eyebrow, title, text, dark }: { eyebrow: string; title: string; text?: string; dark?: boolean }) {
  return (
    <div className="max-w-2xl">
      <p className={`text-[13px] font-semibold uppercase tracking-[0.18em] ${dark ? "text-yellow" : "text-[#a26b00]"}`}>{eyebrow}</p>
      <h2 className="mt-3 text-[clamp(2rem,4vw,2.9rem)] font-bold leading-tight tracking-[-0.035em]">{title}</h2>
      {text && <p className={`mt-4 text-[16.5px] leading-relaxed ${dark ? "text-white/65" : "text-muted"}`}>{text}</p>}
    </div>
  );
}

export default async function Home() {
  const release = await getLatestRelease();
  return (
    <div id="top" className="overflow-x-clip bg-[#fffbf0] text-ink">
      <section id="play" className="relative overflow-hidden bg-[linear-gradient(160deg,#ffe36e,#ffd43b_45%,#ffc21a)]">
        <div aria-hidden className="absolute inset-0 opacity-[0.13]" style={{ backgroundImage: honeycomb }} />
        <header className="relative mx-auto flex max-w-6xl items-center gap-6 px-5 py-5">
          <a href="#top" aria-label="Tailbee home">
            <Wordmark id="hero" />
          </a>
          <nav aria-label="Main" className="ml-auto hidden items-center gap-6 text-[14px] font-medium text-ink/70 md:flex">
            {LINKS.filter((l) => ["#how", "#search", "#install", "/docs"].includes(l.href)).map((l) => (
              <a key={l.href} href={l.href} className="hover:text-ink">
                {l.label}
              </a>
            ))}
            <a href={GITHUB_URL} className="hover:text-ink">
              GitHub
            </a>
          </nav>
          <a href="/demo" className="ml-auto rounded-full bg-ink px-4 py-1.5 text-[13.5px] font-semibold text-yellow hover:bg-ink-2 md:ml-0">
            Live demo
          </a>
        </header>
        <div className="relative mx-auto grid max-w-6xl items-center gap-10 px-5 pb-20 pt-8 lg:grid-cols-[1.05fr_1fr] lg:pb-24 lg:pt-12 [&>*]:min-w-0">
          <div>
            <a href="#install" className="inline-flex items-center gap-2 rounded-full bg-ink/90 px-3 py-1 text-[12.5px] font-medium text-yellow hover:bg-ink">
              {release ? `v${release.version} is out` : "Free & open source"} · one 20 MB binary
            </a>
            <h1 className="mt-6 text-[clamp(2.8rem,6.6vw,5rem)] font-bold leading-[0.98] tracking-[-0.045em]">
              Every container.
              <br />
              One busy hive.
            </h1>
            <p className="mt-6 max-w-lg text-[18px] leading-relaxed text-ink/75">
              Tailbee gathers the logs of every container you run, keeps watch day and night, and tells you which one is stinging, and why, before you open a terminal.
            </p>
            <div className="mt-8 flex flex-wrap gap-3">
              <a href="#install" className="inline-flex items-center gap-2 rounded-full bg-ink px-6 py-3 text-[15px] font-semibold text-white shadow-[0_6px_0_rgb(25_21_54/0.25)] transition-transform hover:-translate-y-0.5">
                Install in 30 seconds <ArrowRight className="size-4" />
              </a>
              <a href="/demo" className="inline-flex items-center gap-2 rounded-full bg-white/70 px-6 py-3 text-[15px] font-semibold backdrop-blur transition-transform hover:-translate-y-0.5">
                Open the live demo <ArrowUpRight className="size-4" />
              </a>
            </div>
          </div>
          <div className="relative">
            <Image src="/art/bee.png" alt="" width={64} height={64} priority className="pointer-events-none absolute -top-8 left-[28%] z-10 w-14 animate-bob [image-rendering:pixelated]" />
            <HiveHero />
          </div>
        </div>
      </section>

      <section aria-label="Works with" className="border-b border-[#f1e3b8] bg-[#fff6d9]">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-center gap-x-6 gap-y-2 px-5 py-5 text-[14px] font-medium text-ink/60">
          <span className="text-ink/40">Works with</span>
          {WORKS_WITH.map((w) => (
            <span key={w}>{w}</span>
          ))}
        </div>
      </section>

      <section id="how" className="mx-auto max-w-6xl scroll-mt-8 px-5 py-24">
        <SectionTitle eyebrow="How it works" title="The hive never sleeps, so you can." />
        <div className="mt-12 grid gap-6 md:grid-cols-3">
          {HOW.map((h, i) => (
            <div key={h.title} className="group relative rounded-3xl bg-white p-7 shadow-[0_2px_0_#f1e3b8,0_12px_30px_rgb(140_100_0/0.08)] transition-transform hover:-translate-y-1">
              <span className={`flex size-14 items-center justify-center bg-yellow text-ink transition-transform group-hover:rotate-[30deg] ${hexClip} [&_svg]:size-6`}>{h.icon}</span>
              <span className="absolute right-6 top-6 font-mono text-[13px] text-ink/25">0{i + 1}</span>
              <h3 className="mt-5 text-[20px] font-bold">{h.title}</h3>
              <p className="mt-2 text-[15px] leading-relaxed text-muted">{h.text}</p>
            </div>
          ))}
        </div>
      </section>

      <section className="bg-ink text-white">
        <div className="mx-auto grid max-w-6xl items-center gap-12 px-5 py-24 lg:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)]">
          <div>
            <SectionTitle
              dark
              eyebrow="Live tail"
              title="Every container, one stream."
              text="All your services in one live tail, coloured by level. Pause it, filter it, follow one service. Break a cell in the hive above and watch its errors pour in here."
            />
            <a href="#play" className="mt-8 inline-flex items-center gap-2 rounded-full bg-yellow px-5 py-2.5 text-[14.5px] font-semibold text-ink hover:bg-yellow-2">
              Break something <ArrowUpRight className="size-4" />
            </a>
          </div>
          <LogStream />
        </div>
      </section>

      <section id="search" className="mx-auto max-w-6xl scroll-mt-8 px-5 py-24">
        <div className="grid items-start gap-12 lg:grid-cols-[minmax(0,0.75fr)_minmax(0,1.25fr)]">
          <div className="lg:sticky lg:top-10">
            <SectionTitle eyebrow="Search" title="Ask your logs anything." text="Fields, levels, numbers and phrases, combined. Try it on half an hour of a real-looking shop: the incident at minute 19 is in there." />
            <dl className="mt-8 grid grid-cols-[auto_1fr] gap-x-4 gap-y-2.5 font-mono text-[13px]">
              {[
                ["level:>=warn", "warnings and worse"],
                ["container:api", "one service"],
                ["status:>=500", "numbers compare"],
                ['"timeout"', "an exact phrase"],
                ["-worker", "leave something out"],
              ].map(([k, v]) => (
                <div key={k} className="contents">
                  <dt className="rounded-md bg-white px-2 py-0.5 text-violet-ink shadow-sm">{k}</dt>
                  <dd className="self-center font-sans text-[14px] text-muted">{v}</dd>
                </div>
              ))}
            </dl>
          </div>
          <QueryPlayground />
        </div>
      </section>

      <section id="features" className="scroll-mt-8 bg-ink text-white">
        <div className="mx-auto grid max-w-6xl items-center gap-12 px-5 py-24 lg:grid-cols-2 [&>*]:min-w-0">
          <div>
            <SectionTitle dark eyebrow="Everything in the hive" title="A whole log stack, folded into one small binary." />
            <div className="mt-10 grid grid-cols-2 gap-x-6 gap-y-7">
              {FEATURES.map((f) => (
                <div key={f.title} className="flex gap-3">
                  <span className={`flex size-10 shrink-0 items-center justify-center bg-yellow text-ink ${hexClip} [&_svg]:size-4`}>{f.icon}</span>
                  <div>
                    <h3 className="font-semibold">{f.title}</h3>
                    <p className="text-[13.5px] leading-snug text-white/60">{f.text}</p>
                  </div>
                </div>
              ))}
            </div>
          </div>
          <div className="rounded-3xl bg-white/5 p-2 ring-1 ring-white/10">
            <Image src="/screenshots/overview-dark.png" alt="The Tailbee overview: log volume, incidents, resources and the fleet" width={1600} height={2066} className="h-[520px] w-full rounded-2xl object-cover object-top" />
          </div>
        </div>
      </section>

      <section id="install" className="mx-auto max-w-6xl scroll-mt-8 px-5 py-24">
        <div className="mb-12 flex flex-col items-center text-center">
          <span className={`flex size-16 items-center justify-center bg-yellow ${hexClip}`}>
            <Image src="/art/bee.png" alt="" width={40} height={40} className="w-9 [image-rendering:pixelated]" />
          </span>
          <h2 className="mt-5 text-[clamp(2rem,4vw,2.9rem)] font-bold tracking-[-0.035em]">Start your hive.</h2>
          <p className="mt-3 max-w-lg text-[16.5px] text-muted">Where will it run? Pick one and copy the commands.</p>
        </div>
        <InstallPicker />
      </section>

      <main>
        <Faq />
      </main>

      <section className="px-5 pt-24">
        <div className="relative mx-auto max-w-6xl overflow-hidden rounded-[28px] bg-[linear-gradient(160deg,#ffe36e,#ffc21a)] px-6 py-16 text-center">
          <div aria-hidden className="absolute inset-0 opacity-[0.12]" style={{ backgroundImage: honeycomb }} />
          <h2 className="relative text-[clamp(2.1rem,5vw,3.4rem)] font-bold leading-tight tracking-[-0.04em]">
            Make your next incident
            <br className="hidden sm:block" /> a short one.
          </h2>
          <p className="relative mt-4 text-[17px] text-ink/70">Free, open source, and running in thirty seconds.</p>
          <div className="relative mt-8 flex flex-wrap justify-center gap-3">
            <a href="#install" className="inline-flex items-center gap-2 rounded-full bg-ink px-6 py-3 text-[15px] font-semibold text-white shadow-[0_6px_0_rgb(25_21_54/0.25)] hover:-translate-y-0.5">
              Install Tailbee <ArrowRight className="size-4" />
            </a>
            <a href={GITHUB_URL} className="inline-flex items-center gap-2 rounded-full bg-white/80 px-6 py-3 text-[15px] font-semibold hover:-translate-y-0.5">
              Star on GitHub <ArrowUpRight className="size-4" />
            </a>
          </div>
        </div>
      </section>
      <Footer />
    </div>
  );
}
