import { BellRing, Hexagon, ShieldCheck } from "lucide-react";
import { Heading } from "./heading";
import { IsoIncident, IsoPatterns, IsoSearch } from "./iso";

const BIG = [
  {
    n: 1,
    bg: "bg-mint border-[#cfe9d6]",
    Illo: IsoSearch,
    title: "Search everything.",
    text: "Full-text and structured search over every line ever logged: JSON and logfmt fields, levels, ranges and regex, with autocomplete as you type.",
  },
  {
    n: 2,
    bg: "bg-yellow-soft border-[#f6e39a]",
    Illo: IsoPatterns,
    title: "Patterns, not noise.",
    text: "Each line is clustered into a template as it arrives. A million lines become a short list, and the one you've never seen before stands out.",
  },
  {
    n: 3,
    bg: "bg-sky border-[#cfe1fb]",
    Illo: IsoIncident,
    title: "Incidents, explained.",
    text: "Learned baselines catch error spikes, silent services, crash loops and OOM kills, then file them as one incident next to the deploy that came before.",
  },
];

const SMALL = [
  { Icon: BellRing, title: "Alerts you can rehearse", text: "Replay a rule against last week before you save it. Slack, Teams, Discord, Telegram, email or any webhook." },
  { Icon: Hexagon, title: "The whole fleet", text: "A honeycomb of every container shaded by health, beside an error heatmap across time." },
  { Icon: ShieldCheck, title: "Locked by default", text: "A one-time setup code, argon2id passwords, roles, API tokens and encrypted alert credentials. No telemetry." },
];

export function Features() {
  return (
    <section id="features" className="mx-auto max-w-6xl scroll-mt-24 px-5 pt-28 sm:px-8 sm:pt-32">
      <Heading
        title={
          <>
            Less grepping.
            <br /> More knowing.
          </>
        }
      >
        From the first line to the last incident, everything has a place. Tailbee reads all of it, so you only read what matters.
      </Heading>
      <div className="mt-12 grid grid-cols-1 gap-4 md:grid-cols-3">
        {BIG.map(({ n, bg, Illo, title, text }) => (
          <article key={n} className={`flex flex-col rounded-2xl border p-6 ${bg}`}>
            <span className="flex size-6 items-center justify-center rounded-full border border-ink/15 text-[11px] font-semibold text-ink-2">{n}</span>
            <div className="mx-auto my-4 w-full max-w-[300px]">
              <Illo />
            </div>
            <h3 className="mt-auto text-[19px] font-semibold tracking-[-0.02em]">{title}</h3>
            <p className="mt-2 text-[14.5px] leading-relaxed text-ink-2">{text}</p>
          </article>
        ))}
      </div>
      <div className="mt-4 grid grid-cols-1 gap-4 md:grid-cols-3">
        {SMALL.map(({ Icon, title, text }) => (
          <article key={title} className="flex gap-4 rounded-2xl border border-line p-5">
            <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-lilac text-violet-ink">
              <Icon className="size-5" />
            </span>
            <span>
              <h3 className="text-[15.5px] font-semibold tracking-[-0.01em]">{title}</h3>
              <p className="mt-1 text-[14px] leading-relaxed text-muted">{text}</p>
            </span>
          </article>
        ))}
      </div>
    </section>
  );
}
