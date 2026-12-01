// Homepage candidate 1 · "Night shift": dark and developer-first, with a live log stream.
import { ArrowRight, ArrowUpRight, BellRing, Boxes, Cpu, GitBranch, Layers, Radar, Search, Server, Sparkles, Terminal, Zap } from "lucide-react";
import Image from "next/image";
import { CopyCommand } from "@/components/copy-command";
import { Wordmark } from "@/components/logo";
import { DOCKER_RUN, GITHUB_URL, INSTALL_SH } from "@/lib/site";

export const metadata = { title: "Tailbee · design 1 (Night shift)", robots: { index: false } };

const STREAM: [string, string, string, string][] = [
  ["12:04:18.204", "api", "info", "GET /v1/cart 200 18ms"],
  ["12:04:18.391", "gateway", "info", "203.0.113.7 \"POST /checkout\" 200"],
  ["12:04:18.512", "worker", "info", "job email.receipt done in 412ms"],
  ["12:04:18.730", "db", "warn", "slow query: 1.84s SELECT * FROM orders"],
  ["12:04:18.902", "api", "info", "GET /v1/products 200 9ms"],
  ["12:04:19.118", "api", "error", "pq: too many connections for role \"shop\""],
  ["12:04:19.120", "api", "error", "POST /v1/checkout 500 — upstream timeout"],
  ["12:04:19.344", "cache", "info", "hit ratio 0.93 · 41k keys"],
  ["12:04:19.561", "worker", "warn", "retrying job payment.capture (2/5)"],
  ["12:04:19.702", "api", "error", "pq: too many connections for role \"shop\""],
  ["12:04:19.870", "gateway", "info", "198.51.100.4 \"GET /\" 200"],
  ["12:04:20.015", "db", "error", "FATAL: remaining connection slots are reserved"],
];
const LEVEL: Record<string, string> = { info: "text-[#7cc4ff]", warn: "text-[#ffd43b]", error: "text-[#ff7a5c]" };

function LogStream() {
  const rows = [...STREAM, ...STREAM];
  return (
    <div className="relative overflow-hidden rounded-2xl border border-white/10 bg-[#0d0c18]/90 shadow-[0_40px_120px_rgb(91_61_245/0.35)] backdrop-blur">
      <div className="flex items-center gap-1.5 border-b border-white/10 px-4 py-2.5">
        <span className="size-2.5 rounded-full bg-[#ff5f57]" />
        <span className="size-2.5 rounded-full bg-[#febc2e]" />
        <span className="size-2.5 rounded-full bg-[#28c840]" />
        <span className="ml-3 font-mono text-[11.5px] text-white/40">tailbee · live tail · 6 containers</span>
        <span className="ml-auto flex items-center gap-1.5 font-mono text-[11px] text-[#8fe3a6]">
          <span className="size-1.5 animate-pulse-dot rounded-full bg-[#8fe3a6]" />
          live
        </span>
      </div>
      <div className="relative h-[300px] overflow-hidden font-mono text-[12px] leading-6 [mask-image:linear-gradient(to_bottom,transparent,black_18%,black_82%,transparent)]">
        <div className="animate-[scroll-up_18s_linear_infinite] px-4 py-2">
          {rows.map(([ts, svc, lvl, msg], i) => (
            <div key={i} className="flex gap-3 whitespace-nowrap">
              <span className="text-white/30">{ts}</span>
              <span className="w-16 shrink-0 text-[#b9a8ff]">{svc}</span>
              <span className={`w-10 shrink-0 uppercase ${LEVEL[lvl]}`}>{lvl}</span>
              <span className={lvl === "error" ? "text-[#ffb3a0]" : "text-white/75"}>{msg}</span>
            </div>
          ))}
        </div>
      </div>
      {/* the incident Tailbee raises from the lines above */}
      <div className="absolute bottom-4 right-4 w-[min(320px,calc(100%-2rem))] rounded-xl border border-[#ff6b4a]/40 bg-[#1a0f14]/95 p-3.5 shadow-2xl">
        <div className="flex items-center gap-2 text-[11px] font-semibold uppercase tracking-wider text-[#ff8a6e]">
          <Radar className="size-3.5" /> Incident · high
        </div>
        <p className="mt-1.5 text-[14px] font-semibold text-white">Error spike in api · 3 services affected</p>
        <p className="mt-1 text-[12.5px] leading-snug text-white/60">
          Started 40 s after <span className="font-mono text-[#b9a8ff]">deploy api 2.5.0</span>. db refuses connections; api and worker follow.
        </p>
      </div>
    </div>
  );
}

const STEPS = [
  { icon: <Radar />, title: "It notices", text: "Baselines learn what normal looks like per container and hour. Spikes, new error patterns, silence and crash loops raise anomalies on their own." },
  { icon: <Layers />, title: "It connects", text: "Anomalies across services that start together become one incident, lined up with the deploy, restart or OOM kill that came first." },
  { icon: <Sparkles />, title: "It explains", text: "The incident page shows the first bad line, the patterns that appeared and the timeline, so the cause is on one screen." },
];

const FEATURES: { icon: React.ReactNode; title: string; text: string; wide?: boolean }[] = [
  { icon: <Terminal />, title: "Live tail that keeps up", text: "Every container in one stream, colour by level, pause, split view, millisecond order across hosts.", wide: true },
  { icon: <Search />, title: "Search that speaks logs", text: "level:>=error container:api \"timeout\" since:1h. JSON and logfmt fields become filters." },
  { icon: <Layers />, title: "Patterns, not noise", text: "Millions of lines fold into a few hundred templates you can compare before and after a deploy." },
  { icon: <BellRing />, title: "Alerts you can rehearse", text: "Replay a rule against last week before saving it. Slack, Teams, Discord, Telegram, email, webhooks." },
  { icon: <GitBranch />, title: "Deploys on every chart", text: "An image change becomes a marker, so 'what changed?' answers itself." },
  { icon: <Cpu />, title: "CPU and memory, live", text: "docker stats for the whole fleet, with five-minute history per container.", wide: true },
  { icon: <Boxes />, title: "Every host, one hub", text: "One command adds a server. Kubernetes with a kubectl apply. Vercel functions with a token." },
];

export default function NightShift() {
  return (
    <div className="min-h-screen overflow-x-clip bg-[#08070f] text-white">
      <style>{`@keyframes scroll-up{to{transform:translateY(-50%)}}`}</style>
      <div aria-hidden className="pointer-events-none absolute inset-x-0 top-0 h-[900px] bg-[radial-gradient(60%_50%_at_70%_20%,rgb(91_61_245/0.35),transparent_70%),radial-gradient(40%_40%_at_10%_10%,rgb(255_212_59/0.12),transparent_70%)]" />
      <div aria-hidden className="pointer-events-none absolute inset-x-0 top-0 h-[900px] bg-[linear-gradient(rgb(255_255_255/0.035)_1px,transparent_1px),linear-gradient(90deg,rgb(255_255_255/0.035)_1px,transparent_1px)] bg-[size:48px_48px] [mask-image:radial-gradient(70%_60%_at_50%_30%,black,transparent)]" />

      <header className="relative z-10 mx-auto flex max-w-6xl items-center gap-6 px-5 py-5">
        <Wordmark className="h-7 text-white" id="night" />
        <nav className="ml-auto hidden items-center gap-6 text-[14px] text-white/60 md:flex">
          <a href="#how" className="hover:text-white">How it works</a>
          <a href="#features" className="hover:text-white">Features</a>
          <a href="/docs" className="hover:text-white">Docs</a>
          <a href={GITHUB_URL} className="hover:text-white">GitHub</a>
        </nav>
        <a href="/demo" className="ml-auto rounded-full border border-white/15 px-4 py-1.5 text-[13.5px] font-medium hover:bg-white/10 md:ml-0">
          Live demo
        </a>
      </header>

      <section className="relative z-10 mx-auto grid max-w-6xl items-center gap-12 px-5 pb-24 pt-12 lg:grid-cols-[1fr_1.05fr] lg:pt-20">
        <div className="min-w-0">
          <span className="inline-flex items-center gap-2 rounded-full border border-white/10 bg-white/5 px-3 py-1 text-[12.5px] text-white/70">
            <Zap className="size-3.5 text-yellow" /> Self-hosted · one 20 MB binary · free
          </span>
          <h1 className="mt-6 text-[clamp(2.6rem,6vw,4.4rem)] font-semibold leading-[1.02] tracking-[-0.04em]">
            Your containers are talking.{" "}
            <span className="bg-gradient-to-r from-[#ffd43b] via-[#ffb86b] to-[#b9a8ff] bg-clip-text text-transparent">Tailbee listens.</span>
          </h1>
          <p className="mt-6 max-w-lg text-[17px] leading-relaxed text-white/65">
            Every log line from every container, searchable in milliseconds, with incidents that tell you what broke and what changed right before.
          </p>
          <div className="mt-8 flex flex-wrap gap-3">
            <a href="#install" className="inline-flex items-center gap-2 rounded-full bg-yellow px-6 py-3 text-[15px] font-semibold text-ink hover:bg-yellow-2">
              Install in 30 seconds <ArrowRight className="size-4" />
            </a>
            <a href="/demo" className="inline-flex items-center gap-2 rounded-full border border-white/15 px-6 py-3 text-[15px] font-semibold hover:bg-white/10">
              Try the live demo <ArrowUpRight className="size-4" />
            </a>
          </div>
          <CopyCommand command={INSTALL_SH} className="mt-8 max-w-md border border-white/10 !bg-white/5" />
        </div>
        <div className="min-w-0">
          <LogStream />
        </div>
      </section>

      <section id="how" className="relative z-10 border-y border-white/5 bg-white/[0.02]">
        <div className="mx-auto max-w-6xl px-5 py-20">
          <p className="text-[13px] font-semibold uppercase tracking-[0.18em] text-yellow">From 3 a.m. page to root cause</p>
          <h2 className="mt-3 max-w-2xl text-[clamp(1.9rem,4vw,2.8rem)] font-semibold leading-tight tracking-[-0.03em]">You stop reading logs. Tailbee reads them for you.</h2>
          <div className="mt-12 grid gap-4 md:grid-cols-3">
            {STEPS.map((s, i) => (
              <div key={s.title} className="relative rounded-2xl border border-white/10 bg-[#0e0d18] p-6">
                <span className="font-mono text-[12px] text-white/30">0{i + 1}</span>
                <span className="mt-3 flex size-10 items-center justify-center rounded-xl bg-violet/20 text-[#b9a8ff] [&_svg]:size-5">{s.icon}</span>
                <h3 className="mt-4 text-[18px] font-semibold">{s.title}</h3>
                <p className="mt-2 text-[14.5px] leading-relaxed text-white/60">{s.text}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section id="features" className="relative z-10 mx-auto max-w-6xl px-5 py-24">
        <h2 className="max-w-2xl text-[clamp(1.9rem,4vw,2.8rem)] font-semibold leading-tight tracking-[-0.03em]">Everything a log stack does. None of the stack.</h2>
        <p className="mt-4 max-w-xl text-white/60">No Elasticsearch, no Loki, no Grafana to wire up. One container with its own storage, UI and alerting.</p>
        <div className="mt-12 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {FEATURES.map((f) => (
            <div key={f.title} className={`group rounded-2xl border border-white/10 bg-gradient-to-b from-white/[0.05] to-transparent p-6 transition-colors hover:border-violet/50 ${f.wide ? "lg:col-span-2" : ""}`}>
              <span className="text-yellow [&_svg]:size-5">{f.icon}</span>
              <h3 className="mt-4 text-[17px] font-semibold">{f.title}</h3>
              <p className="mt-2 text-[14.5px] leading-relaxed text-white/60">{f.text}</p>
            </div>
          ))}
        </div>
        <div className="relative mt-16 rounded-3xl border border-white/10 bg-white/[0.03] p-2 shadow-[0_40px_140px_rgb(91_61_245/0.3)] sm:p-3">
          <Image src="/screenshots/overview-dark.png" alt="The Tailbee overview: log volume, incidents, resources and the fleet" width={1600} height={2066} className="h-auto max-h-[720px] w-full rounded-2xl object-cover object-top" />
        </div>
      </section>

      <section id="install" className="relative z-10 border-t border-white/5">
        <div className="mx-auto grid max-w-6xl gap-10 px-5 py-24 lg:grid-cols-2 [&>*]:min-w-0">
          <div>
            <h2 className="text-[clamp(1.9rem,4vw,2.8rem)] font-semibold leading-tight tracking-[-0.03em]">Running before your coffee cools.</h2>
            <p className="mt-4 max-w-md text-white/60">
              One command installs it; <span className="font-mono text-white/80">tailbee setup</span> sets the admin, your domain, DNS and HTTPS. Adding a server is one more line.
            </p>
            <ul className="mt-8 flex flex-col gap-3 text-[14.5px] text-white/70">
              {["Linux & macOS · Docker & Compose · Kubernetes", "HTTPS from Let's Encrypt, automatically", "No database, no JVM, no YAML forest"].map((t) => (
                <li key={t} className="flex items-center gap-2.5">
                  <Server className="size-4 text-[#8fe3a6]" />
                  {t}
                </li>
              ))}
            </ul>
          </div>
          <div className="flex flex-col gap-4">
            <div>
              <p className="mb-2 text-[12.5px] uppercase tracking-wider text-white/40">On a server</p>
              <CopyCommand command={`${INSTALL_SH}\nsudo tailbee setup`} className="border border-white/10 !bg-[#0e0d18]" />
            </div>
            <div>
              <p className="mb-2 text-[12.5px] uppercase tracking-wider text-white/40">With Docker</p>
              <CopyCommand command={DOCKER_RUN} className="border border-white/10 !bg-[#0e0d18]" />
            </div>
          </div>
        </div>
      </section>

      <footer className="relative z-10 border-t border-white/5">
        <div className="mx-auto flex max-w-6xl flex-col items-center gap-6 px-5 py-16 text-center">
          <h2 className="text-[clamp(1.8rem,4vw,2.6rem)] font-semibold tracking-[-0.03em]">Make your next incident a short one.</h2>
          <div className="flex flex-wrap justify-center gap-3">
            <a href="#install" className="rounded-full bg-yellow px-6 py-3 text-[15px] font-semibold text-ink hover:bg-yellow-2">Install Tailbee</a>
            <a href={GITHUB_URL} className="rounded-full border border-white/15 px-6 py-3 text-[15px] font-semibold hover:bg-white/10">Star on GitHub</a>
          </div>
          <p className="text-[13px] text-white/35">© {new Date().getFullYear()} Tailbee · Free and self-hosted</p>
        </div>
      </footer>
    </div>
  );
}
