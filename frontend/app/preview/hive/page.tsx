// Homepage candidate 3 · "Hive": warm and brand-forward; every container is a cell in the hive.
import { ArrowRight, ArrowUpRight, BellRing, Cpu, Eye, Layers, Radar, Search, ShieldCheck, Workflow } from "lucide-react";
import Image from "next/image";
import { CopyCommand } from "@/components/copy-command";
import { Faq } from "@/components/faq";
import { Footer } from "@/components/footer";
import { Wordmark } from "@/components/logo";
import { GITHUB_URL, INSTALL_SH } from "@/lib/site";

export const metadata = { title: "Tailbee · design 3 (Hive)", robots: { index: false } };

type Cell = { name: string; state: "ok" | "busy" | "warn" | "incident" | "off" };
const CELLS: Cell[] = [
  { name: "gateway", state: "ok" },
  { name: "api", state: "incident" },
  { name: "worker", state: "warn" },
  { name: "db", state: "busy" },
  { name: "cache", state: "ok" },
  { name: "auth", state: "ok" },
  { name: "search", state: "ok" },
  { name: "mailer", state: "off" },
  { name: "billing", state: "ok" },
  { name: "cdn", state: "busy" },
  { name: "queue", state: "ok" },
  { name: "cron", state: "ok" },
  { name: "web", state: "ok" },
  { name: "admin", state: "ok" },
];
const FILL: Record<Cell["state"], string> = { ok: "#2fa858", busy: "#5b3df5", warn: "#f0a70a", incident: "#ff6b4a", off: "#cfcbe0" };

/** A honeycomb of containers: colour is health, the coral cell is the incident. */
function Hive() {
  const r = 46; // hex radius
  const w = Math.sqrt(3) * r;
  const rows = [5, 5, 4];
  let k = 0;
  const cells: { x: number; y: number; c: Cell }[] = [];
  rows.forEach((n, row) => {
    for (let i = 0; i < n && k < CELLS.length; i++) {
      const x = w * i + (row % 2 === 1 ? w / 2 : 0) + w / 2 + 4;
      const y = row * r * 1.5 + r + 4;
      cells.push({ x, y, c: CELLS[k++]! });
    }
  });
  const pts = (cx: number, cy: number, rr: number) =>
    Array.from({ length: 6 }, (_, i) => {
      const a = (Math.PI / 3) * i - Math.PI / 6;
      return `${cx + rr * Math.cos(a)},${cy + rr * Math.sin(a)}`;
    }).join(" ");
  return (
    <svg viewBox={`0 0 ${w * 5.5 + 8} ${r * 1.5 * 2 + r * 2 + 8}`} className="w-full drop-shadow-[0_24px_40px_rgb(140_90_0/0.25)]" role="img" aria-label="A hive of containers: most healthy, api in an incident">
      {cells.map(({ x, y, c }) => (
        <g key={c.name}>
          {c.state === "incident" && (
            <polygon points={pts(x, y, r - 3)} fill={FILL.incident} opacity={0.35}>
              <animate attributeName="opacity" values="0.45;0;0.45" dur="1.8s" repeatCount="indefinite" />
              <animateTransform attributeName="transform" type="scale" values="1;1.18;1" dur="1.8s" repeatCount="indefinite" additive="sum" />
            </polygon>
          )}
          <polygon points={pts(x, y, r - 3)} fill="#fffaf0" stroke={FILL[c.state]} strokeWidth={3.5} />
          <polygon points={pts(x, y - 7, (r - 3) * (c.state === "off" ? 0.24 : c.state === "busy" ? 0.5 : 0.38))} fill={FILL[c.state]} />
          <text x={x} y={y + 24} textAnchor="middle" className="fill-[#5a4a1e] font-mono text-[10px] font-medium">
            {c.name}
          </text>
        </g>
      ))}
    </svg>
  );
}

const HOW = [
  { icon: <Eye />, title: "Watch", text: "Tailbee follows every container on the host, and every host you add, from the first line." },
  { icon: <Radar />, title: "Notice", text: "It learns what normal looks like and raises anomalies when a service spikes, goes quiet or crash-loops." },
  { icon: <Workflow />, title: "Explain", text: "Related anomalies become one incident, next to the deploy or restart that came first." },
];

const FEATURES = [
  { icon: <Search />, title: "Search", text: "level:>=error container:api \"timeout\"" },
  { icon: <Layers />, title: "Patterns", text: "Millions of lines, a few templates" },
  { icon: <BellRing />, title: "Alerts", text: "Slack, Teams, Discord, email, webhooks" },
  { icon: <Cpu />, title: "Resources", text: "Live CPU and memory per container" },
  { icon: <Workflow />, title: "Fleet", text: "One command per server, Kubernetes, Vercel" },
  { icon: <ShieldCheck />, title: "Yours", text: "Self-hosted; logs never leave your servers" },
];

const hexClip = "[clip-path:polygon(25%_5%,75%_5%,100%_50%,75%_95%,25%_95%,0_50%)]";

export default function HiveHome() {
  return (
    <div className="bg-[#fffbf0] text-ink">
      <section className="relative overflow-hidden bg-[linear-gradient(160deg,#ffe36e,#ffd43b_45%,#ffc21a)]">
        <div aria-hidden className="absolute inset-0 opacity-[0.13] [background-image:url(&quot;data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='56' height='98' viewBox='0 0 56 98'%3E%3Cpath d='M28 66L0 50V16L28 0l28 16v34L28 66zm0 32L0 82V50l28 16 28-16v32L28 98z' fill='none' stroke='%23191536' stroke-width='1.5'/%3E%3C/svg%3E&quot;)]" />
        <header className="relative mx-auto flex max-w-6xl items-center gap-6 px-5 py-5">
          <Wordmark className="h-7" id="hive" />
          <nav className="ml-auto hidden items-center gap-6 text-[14px] font-medium text-ink/70 md:flex">
            <a href="#how" className="hover:text-ink">How it works</a>
            <a href="#install" className="hover:text-ink">Install</a>
            <a href="/docs" className="hover:text-ink">Docs</a>
            <a href={GITHUB_URL} className="hover:text-ink">GitHub</a>
          </nav>
          <a href="/demo" className="ml-auto rounded-full bg-ink px-4 py-1.5 text-[13.5px] font-semibold text-yellow hover:bg-ink-2 md:ml-0">
            Live demo
          </a>
        </header>
        <div className="relative mx-auto grid max-w-6xl items-center gap-10 px-5 pb-20 pt-10 lg:grid-cols-[1.05fr_1fr] lg:pb-28 lg:pt-16">
          <div>
            <span className="inline-flex items-center gap-2 rounded-full bg-ink/90 px-3 py-1 text-[12.5px] font-medium text-yellow">Free · self-hosted · one 20 MB binary</span>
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
                Peek inside the demo <ArrowUpRight className="size-4" />
              </a>
            </div>
          </div>
          <div className="relative">
            <Hive />
            <Image src="/art/bee.png" alt="" width={64} height={64} className="pointer-events-none absolute -top-6 left-[30%] w-14 animate-bob [image-rendering:pixelated]" />
            <div className="relative mx-auto -mt-2 w-[min(340px,92%)] rounded-2xl bg-white p-3.5 shadow-[0_20px_50px_rgb(120_80_0/0.25)]">
              <p className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-coral-ink">
                <Radar className="size-3.5" /> api needs you
              </p>
              <p className="mt-1 text-[14px] font-semibold">Error spike, 40 s after deploy 2.5.0</p>
              <p className="text-[12.5px] text-muted">db refused connections · worker retrying</p>
            </div>
          </div>
        </div>
      </section>

      <section id="how" className="mx-auto max-w-6xl px-5 py-24">
        <h2 className="max-w-xl text-[clamp(2rem,4vw,2.9rem)] font-bold leading-tight tracking-[-0.035em]">The hive never sleeps, so you can.</h2>
        <div className="mt-12 grid gap-6 md:grid-cols-3">
          {HOW.map((h, i) => (
            <div key={h.title} className="relative rounded-3xl bg-white p-7 shadow-[0_2px_0_#f1e3b8,0_12px_30px_rgb(140_100_0/0.08)]">
              <span className={`flex size-14 items-center justify-center bg-yellow text-ink ${hexClip} [&_svg]:size-6`}>{h.icon}</span>
              <span className="absolute right-6 top-6 font-mono text-[13px] text-ink/25">0{i + 1}</span>
              <h3 className="mt-5 text-[20px] font-bold">{h.title}</h3>
              <p className="mt-2 text-[15px] leading-relaxed text-muted">{h.text}</p>
            </div>
          ))}
        </div>
      </section>

      <section className="bg-ink text-white">
        <div className="mx-auto grid max-w-6xl items-center gap-12 px-5 py-24 lg:grid-cols-2">
          <div>
            <p className="text-[13px] font-semibold uppercase tracking-[0.18em] text-yellow">Everything in the hive</p>
            <h2 className="mt-3 text-[clamp(2rem,4vw,2.9rem)] font-bold leading-tight tracking-[-0.035em]">A whole log stack, folded into one small binary.</h2>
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
            <Image src="/screenshots/overview-dark.png" alt="The Tailbee overview" width={1600} height={2066} className="h-[520px] w-full rounded-2xl object-cover object-top" />
          </div>
        </div>
      </section>

      <section id="install" className="mx-auto max-w-4xl px-5 py-24 text-center">
        <span className={`mx-auto flex size-16 items-center justify-center bg-yellow ${hexClip}`}>
          <Image src="/art/bee.png" alt="" width={40} height={40} className="w-9 [image-rendering:pixelated]" />
        </span>
        <h2 className="mt-5 text-[clamp(2rem,4vw,2.9rem)] font-bold tracking-[-0.035em]">Start your hive.</h2>
        <p className="mx-auto mt-3 max-w-lg text-[16.5px] text-muted">Install, answer three questions, and every container on the server is in. Add more servers with one line each.</p>
        <CopyCommand command={`${INSTALL_SH}\nsudo tailbee setup`} className="mx-auto mt-8 max-w-xl text-left" />
      </section>

      <main>
        <Faq />
      </main>
      <Footer />
    </div>
  );
}
