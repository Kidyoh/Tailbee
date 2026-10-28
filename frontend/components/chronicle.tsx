import { SectionHead } from "./section-head";

const EVENTS = [
  { t: "13:58:00", title: "You run one container.", text: "Mount the Docker socket read-only. Koozle is a single binary with the UI and SQLite inside — there is nothing else to deploy." },
  { t: "13:58:01", title: "It finds everything.", text: "It follows Docker's event stream and attaches to each container as it starts, resuming exactly where it left off after a restart." },
  { t: "13:58:02", title: "Lines become knowledge.", text: "Every line is parsed, indexed for search and clustered into a pattern. Baselines are learned per container and pattern, hour by hour." },
  { t: "14:02:11", title: "A deploy goes out.", text: "Docker reports it; Koozle marks it on every chart, because it is usually the answer to the next question.", mark: "◆" },
  { t: "14:05:12", title: "Normal stops.", text: "Errors in the API jump to eighty times their usual rate, with a pattern never seen before. Koozle opens one incident for everything affected.", hot: true },
  { t: "14:05:14", title: "Someone is told.", text: "The alert reaches Slack with the incident, the deploy and a link to the exact lines — rehearsed against last week's data when the rule was written." },
  { t: "14:11:40", title: "Resolved.", text: "The release is rolled back, the rate returns to normal, the incident closes itself and its timeline stays searchable.", ok: true },
];

export function Chronicle() {
  return (
    <section className="mx-auto max-w-7xl px-4 pt-24 sm:px-8">
      <SectionHead id="chronicle" page="B4" name="Chronicle" title={<>How it happened, <em>minute by minute.</em></>} deck="From the first docker run to the incident closing itself." />
      <ol className="mt-10 border-t border-ink">
        {EVENTS.map((e) => (
          <li key={e.t} className="grid grid-cols-[5.5rem_1fr] gap-4 border-b border-ink/25 py-5 sm:grid-cols-[8rem_16rem_1fr] sm:gap-8">
            <span className={`font-mono text-[13px] tabular-nums ${e.hot ? "font-semibold text-coral-ink" : e.ok ? "text-ok" : "text-ink-muted"}`}>
              {e.mark ?? (e.hot ? "●" : e.ok ? "✓" : "·")} {e.t}
            </span>
            <h3 className={`font-display text-[1.7rem] leading-none ${e.hot ? "text-coral-ink" : ""}`}>{e.title}</h3>
            <p className="col-span-2 font-serif text-[16.5px] leading-[1.55] text-ink-2 sm:col-span-1">{e.text}</p>
          </li>
        ))}
      </ol>
    </section>
  );
}
