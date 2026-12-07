import { ChevronDown } from "lucide-react";

const FAQ = [
  ["Does Tailbee need a database or other services?", "No. It is one static binary with the web UI and SQLite built in. Logs are stored in one file per day under the data directory, so retention is just deleting old files."],
  ["How much disk does it use?", "Roughly 400 bytes per line including the search index. The default cap is 5 GB (about 12 million lines) and 7 days; both are configurable, and you can set shorter retention per container or label."],
  ["Is it safe to expose on a network?", "Sign-in is required by default, with a one-time setup code printed in the server log for the first admin. Passwords use argon2id, sessions are HttpOnly cookies, failed logins are rate limited and alert credentials are encrypted at rest. For a public address, tailbee setup gets an HTTPS certificate from Let's Encrypt on its own, or put it behind your reverse proxy."],
  ["Does it send my logs anywhere?", "No. There is no telemetry, and the code is open source (AGPL-3.0) so you can check. The only outbound requests are the alert notifications you configure."],
  ["Can I use it with Kubernetes or several servers?", "Yes. Each extra server is one command (Hosts → Add a host), and its agent dials out to your hub over HTTPS, so there are no ports to open. A whole Kubernetes cluster is one kubectl apply, and Vercel projects join with an access token. Agents update themselves when you upgrade the hub."],
  ["What does the anomaly detection actually do?", "For every container and log pattern it keeps a robust baseline of per-minute counts, with an hour-of-day profile. It flags error spikes, surging or brand-new error patterns, containers that go silent, crash loops, OOM kills and crashes, and groups what happens together into one incident."],
  ["Can I script against it?", "Yes. Everything in the UI is a REST endpoint with an OpenAPI description, plus Server-Sent Events for live streams. Create an API token under Settings and send it as a Bearer token; it also lets Prometheus scrape /metrics."],
];

export function Faq() {
  return (
    <section id="faq" className="mx-auto grid max-w-6xl scroll-mt-24 grid-cols-1 gap-10 px-5 pt-28 sm:px-8 sm:pt-36 lg:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)]">
      <div className="self-end lg:pb-4">
        {/* The bee from the hero, enlarged. */}
        <img src="/art/bee.png" alt="" width={20} height={9} className="pixelated mb-6 w-28" />
        <h2 className="title text-[clamp(2.3rem,5vw,3.5rem)]">
          Good questions.
          <br /> Straight answers.
        </h2>
        <p className="mt-4 text-[15.5px] text-muted">A little clarity before you install.</p>
      </div>
      <div className="border-t border-line">
        {FAQ.map(([q, a]) => (
          <details key={q} className="group border-b border-line [&_summary::-webkit-details-marker]:hidden">
            <summary className="flex cursor-pointer list-none items-center gap-4 py-5 text-[16px] font-medium">
              <span className="flex-1">{q}</span>
              <ChevronDown className="size-4 shrink-0 text-muted transition-transform duration-300 group-open:rotate-180" />
            </summary>
            <p className="-mt-1 pb-5 pr-8 text-[15px] leading-relaxed text-muted">{a}</p>
          </details>
        ))}
      </div>
    </section>
  );
}
