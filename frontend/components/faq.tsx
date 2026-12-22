import { ChevronDown } from "lucide-react";

const FAQ = [
  ["Do I need Docker?", "No. Put tailbee run in front of any command, follow log files, pipe output in, or let it find your PM2 apps. Docker and Kubernetes work too, together with all of these."],
  ["Does Tailbee need a database or other services?", "No. It is one static binary with the web UI and SQLite built in. Logs are stored in one file per day under the data directory, so retention is just deleting old files."],
  ["How much disk does it use?", "Roughly 400 bytes per line including the search index. The default cap is 5 GB (about 12 million lines) and 7 days; both are configurable, and you can set shorter retention per container or label."],
  ["Is it safe to expose on a network?", "Yes. On your own computer Tailbee only answers on that computer. On a server, sign-in is required by default, with a one-time setup code printed in the server log for the first admin. Passwords use argon2id, sessions are HttpOnly cookies, failed logins are rate limited and alert credentials are encrypted at rest. For a public address, tailbee setup gets an HTTPS certificate from Let's Encrypt on its own, or put it behind your reverse proxy."],
  ["Does it send my logs anywhere?", "No. There is no telemetry, and the code is open source (AGPL-3.0) so you can check. The only outbound requests are the alert notifications you configure."],
  ["Can I use it with Kubernetes or several servers?", "Yes. Each extra server is one command (Hosts → Add a host), and its agent dials out to your hub over HTTPS, so there are no ports to open. A whole Kubernetes cluster is one kubectl apply, and Vercel projects join with an access token. Agents update themselves when you upgrade the hub."],
  ["What does the anomaly detection actually do?", "For every container and log pattern it keeps a robust baseline of per-minute counts, with an hour-of-day profile. It flags error spikes, surging or brand-new error patterns, containers that go silent, crash loops, OOM kills and crashes, and groups what happens together into one incident."],
  ["Can I script against it?", "Yes. Everything in the UI is a REST endpoint with an OpenAPI description, plus Server-Sent Events for live streams. Create an API token under Settings and send it as a Bearer token; it also lets Prometheus scrape /metrics."],
];

export function Faq() {
  return (
    <section id="faq" className="wrap grid scroll-mt-10 gap-10 py-28 lg:grid-cols-[0.7fr_1.3fr] lg:py-40">
      <h2 className="display text-[clamp(2.2rem,4.4vw,4rem)]">Good questions.</h2>
      <div className="border-t border-paper/12">
        {FAQ.map(([q, a]) => (
          <details key={q} className="group border-b border-paper/12 [&_summary::-webkit-details-marker]:hidden">
            <summary className="flex cursor-pointer list-none items-center gap-4 py-5 text-[18px] font-medium hover:text-honey">
              <span className="flex-1">{q}</span>
              <ChevronDown className="size-4 shrink-0 text-dust transition-transform duration-300 group-open:rotate-180" />
            </summary>
            <p className="-mt-1 max-w-[42rem] pb-6 pr-8 text-[16px] leading-relaxed text-dust">{a}</p>
          </details>
        ))}
      </div>
    </section>
  );
}
