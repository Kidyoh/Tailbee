import { Plus } from "lucide-react";
import { SectionHeader } from "./section";

const FAQ = [
  ["Does Koozle need a database or other services?", "No. It is one static binary with the web UI and SQLite built in. Logs are stored in one file per day under the data directory, so retention is just deleting old files."],
  ["How much disk does it use?", "Roughly 400 bytes per line including the search index. The default cap is 5 GB (about 12 million lines) and 7 days; both are configurable, and you can set shorter retention per container or label."],
  ["Is it safe to expose on a network?", "Sign-in is required by default, with a one-time setup code printed in the server log for the first admin. Passwords use argon2id, sessions are HttpOnly cookies, failed logins are rate limited and alert credentials are encrypted at rest. Put it behind HTTPS (any reverse proxy) when it leaves localhost."],
  ["Does it send my logs anywhere?", "No. There is no telemetry. The only outbound requests are the alert notifications you configure."],
  ["Can I use it with Kubernetes or several hosts?", "Today Koozle watches the Docker host it runs on. Agents for multi-host fleets and Kubernetes are on the roadmap, along with a ClickHouse backend for large installations."],
  ["What does the anomaly detection actually do?", "For every container and log pattern it keeps a robust baseline of per-minute counts, with an hour-of-day profile. It flags error spikes, surging or brand-new error patterns, containers that go silent, crash loops, OOM kills and crashes, and groups what happens together into one incident."],
  ["Can I script against it?", "Yes. Everything in the UI is a REST endpoint with an OpenAPI description, plus Server-Sent Events for live streams. Create an API token under Settings and send it as a Bearer token; it also lets Prometheus scrape /metrics."],
];

export function Faq() {
  return (
    <section id="faq" className="mx-auto max-w-3xl px-4 py-28 sm:px-6">
      <SectionHeader eyebrow="FAQ" title="Questions, answered." center />
      <div className="mt-12 divide-y divide-line-soft rounded-2xl border border-line-soft bg-ink-2/40">
        {FAQ.map(([q, a]) => (
          <details key={q} className="group px-5 [&_summary::-webkit-details-marker]:hidden">
            <summary className="flex cursor-pointer list-none items-center gap-4 py-5 text-[15px] font-medium">
              <span className="flex-1">{q}</span>
              <Plus className="size-4 shrink-0 text-fg-subtle transition-transform duration-300 group-open:rotate-45" />
            </summary>
            <p className="-mt-1 pb-5 text-[15px] leading-relaxed text-fg-muted">{a}</p>
          </details>
        ))}
      </div>
    </section>
  );
}
