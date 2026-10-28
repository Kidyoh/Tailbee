import { SectionHead } from "./section-head";

const LETTERS = [
  ["Does Koozle need a database or other services?", "A sysadmin, Rotterdam", "No. It is one static binary with the web UI and SQLite built in. Logs are stored in one file per day under the data directory, so retention is just deleting old files."],
  ["How much disk does it use?", "Worried in Wellington", "Roughly 400 bytes per line including the search index. The default cap is 5 GB (about 12 million lines) and 7 days; both are configurable, and you can set shorter retention per container or label."],
  ["Is it safe to expose on a network?", "Cautious, Cape Town", "Sign-in is required by default, with a one-time setup code printed in the server log for the first admin. Passwords use argon2id, sessions are HttpOnly cookies, failed logins are rate limited and alert credentials are encrypted at rest. Put it behind HTTPS (any reverse proxy) when it leaves localhost."],
  ["Does it send my logs anywhere?", "Name withheld", "No. There is no telemetry. The only outbound requests are the alert notifications you configure."],
  ["Can I use it with Kubernetes or several hosts?", "Fleet manager, Austin", "Today Koozle watches the Docker host it runs on. Agents for multi-host fleets and Kubernetes are on the roadmap, along with a ClickHouse backend for large installations."],
  ["What does the anomaly detection actually do?", "A sceptic, Berlin", "For every container and log pattern it keeps a robust baseline of per-minute counts, with an hour-of-day profile. It flags error spikes, surging or brand-new error patterns, containers that go silent, crash loops, OOM kills and crashes, and groups what happens together into one incident."],
  ["Can I script against it?", "Automation enthusiast, Pune", "Yes. Everything in the UI is a REST endpoint with an OpenAPI description, plus Server-Sent Events for live streams. Create an API token under Settings and send it as a Bearer token; it also lets Prometheus scrape /metrics."],
];

export function Letters() {
  return (
    <section className="mx-auto max-w-7xl px-4 pt-24 sm:px-8">
      <SectionHead id="letters" page="C6" name="Letters" title={<>Letters to the editor.</>} deck="Readers ask; the editor answers. Click a letter to read the reply." />
      <div className="mt-10 grid grid-cols-1 gap-x-10 border-t border-ink md:grid-cols-2">
        {LETTERS.map(([q, from, a]) => (
          <details key={q} className="group border-b border-ink/25 py-5 [&_summary::-webkit-details-marker]:hidden">
            <summary className="flex cursor-pointer list-none items-start gap-4">
              <span className="flex-1">
                <span className="block font-display text-[1.6rem] leading-[1.05]">“{q}”</span>
                <span className="mt-1 block font-sans text-[11px] uppercase tracking-[0.14em] text-ink-muted">— {from}</span>
              </span>
              <span aria-hidden className="mt-1 font-mono text-lg leading-none text-coral-ink transition-transform duration-300 group-open:rotate-45">
                +
              </span>
            </summary>
            <p className="mt-4 border-l-2 border-coral pl-4 font-serif text-[16px] leading-[1.6] text-ink-2">
              <span className="font-sans text-[11px] font-bold uppercase tracking-[0.14em] text-ink">The editor replies: </span>
              {a}
            </p>
          </details>
        ))}
      </div>
    </section>
  );
}
