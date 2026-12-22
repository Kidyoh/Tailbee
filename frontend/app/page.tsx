import type { Viewport } from "next";
import { Faq } from "@/components/faq";
import { Footer } from "@/components/footer";
import { InstallPicker } from "@/components/hive/install-picker";
import { QueryPlayground } from "@/components/hive/query-playground";
import { LINKS } from "@/components/links";
import { HoneyMark } from "@/components/logo";
import { Film } from "@/components/site/film";
import { InstallCommand } from "@/components/site/install-command";
import { RunDemo } from "@/components/site/run-demo";
import { Screens } from "@/components/site/screens";
import { getLatestRelease } from "@/lib/releases";
import { DEMO_LINK, GITHUB_URL } from "@/lib/site";

export const revalidate = 3600;
export const metadata = { alternates: { canonical: "/" } };
export const viewport: Viewport = { themeColor: "#0d0a07", colorScheme: "dark" };

const FACTS = [
  ["To install", "One file of about 20 MB. No database, no other services."],
  ["Collects from", "Any command, Docker, Compose, Kubernetes, PM2, log files, Vercel."],
  ["Tells you on", "Slack, Teams, Discord, Telegram, email, webhooks."],
  ["Runs on", "Linux and macOS on Intel and ARM, and Windows."],
  ["Your logs", "Stay on your machine. No telemetry, no account with us."],
  ["Costs", "Nothing. Open source under AGPL-3.0."],
];

export default async function Home() {
  const release = await getLatestRelease();
  return (
    <div id="top" className="home">
      <header className="absolute inset-x-0 top-0 z-20">
        <div className="wrap flex items-center gap-7 py-5">
          <a href="#top" className="inline-flex items-center gap-2.5" aria-label="Tailbee home">
            <HoneyMark className="size-8" />
            <span className="text-[21px] font-semibold tracking-[-0.02em]">tailbee</span>
          </a>
          <nav aria-label="Main" className="ml-auto flex items-center gap-7 text-[15px] font-medium text-paper/75">
            {LINKS.map((l) => (
              <a key={l.href} href={l.href} className={`hover:text-paper ${l.href === "/docs" ? "" : "max-md:hidden"}`}>
                {l.label}
              </a>
            ))}
            <a href={GITHUB_URL} className="hover:text-paper">
              GitHub
            </a>
          </nav>
        </div>
      </header>

      <main>
        <Film version={release?.version} />

        <section id="run" className="wrap grid scroll-mt-10 gap-12 py-28 lg:grid-cols-[0.8fr_1.2fr] lg:gap-20 lg:py-44 [&>*]:min-w-0">
          <div>
            <h2 className="display text-[clamp(2.4rem,5vw,4.8rem)]">Start with the app in front of you.</h2>
            <p className="mt-7 max-w-[30rem] text-[18px] leading-relaxed text-dust">Put two words before the command you already type. No Docker, no config file, no account.</p>
          </div>
          <RunDemo />
        </section>

        <section id="app" className="wrap scroll-mt-10 pb-28 lg:pb-44">
          <h2 className="display mb-12 max-w-[16ch] text-[clamp(2.4rem,5vw,4.8rem)]">Then look at everything.</h2>
          <Screens />
        </section>

        <section id="search" className="wrap grid scroll-mt-10 items-start gap-12 pb-28 lg:grid-cols-[0.8fr_1.2fr] lg:gap-20 lg:pb-44 [&>*]:min-w-0">
          <div className="lg:sticky lg:top-16">
            <h2 className="display text-[clamp(2.4rem,5vw,4.8rem)]">Ask it yourself.</h2>
            <p className="mt-7 max-w-[30rem] text-[18px] leading-relaxed text-dust">
              This search box works. Behind it is half an hour of logs from a small shop, with an outage in the middle. Mix fields, numbers and phrases, and see if you can find what broke first.
            </p>
          </div>
          <QueryPlayground />
        </section>

        <section aria-labelledby="facts" className="bg-honey text-night">
          <div className="wrap grid gap-12 py-24 lg:grid-cols-[0.8fr_1.2fr] lg:gap-20 lg:py-32">
            <h2 id="facts" className="display text-[clamp(2.4rem,5vw,4.8rem)]">Small enough to just try.</h2>
            <dl className="border-t border-night/25">
              {FACTS.map(([k, v]) => (
                <div key={k} className="grid gap-x-8 gap-y-1 border-b border-night/25 py-4 text-[17.5px] leading-snug sm:grid-cols-[10rem_1fr]">
                  <dt className="font-semibold">{k}</dt>
                  <dd>{v}</dd>
                </div>
              ))}
            </dl>
          </div>
        </section>

        <section id="install" className="wrap scroll-mt-6 pt-28 lg:pt-44">
          <h2 className="display mb-14 text-[clamp(2.4rem,5vw,4.8rem)]">Where will it run?</h2>
          <InstallPicker />
        </section>

        <Faq />

        <section className="wrap pb-28 lg:pb-40">
          <h2 className="display max-w-[14ch] text-[clamp(2.8rem,8vw,8rem)]">The next one will be short.</h2>
          <div className="mt-10 flex max-w-3xl flex-col gap-5 sm:flex-row sm:items-center">
            <InstallCommand className="min-w-0 shrink-0 sm:flex-1" />
            <a href={DEMO_LINK} className="shrink-0 px-1 text-[15px] font-medium underline decoration-honey/50 underline-offset-[6px] hover:decoration-honey">
              Open the live demo
            </a>
            <a href={GITHUB_URL} className="shrink-0 px-1 text-[15px] font-medium underline decoration-honey/50 underline-offset-[6px] hover:decoration-honey">
              Star it on GitHub
            </a>
          </div>
        </section>
      </main>
      <Footer />
    </div>
  );
}
