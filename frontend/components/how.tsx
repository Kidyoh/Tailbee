import { Bell, Container, Radar, Sparkles } from "lucide-react";
import { SectionHeader } from "./section";

const STEPS = [
  { icon: Container, title: "Run one container", text: "Mount the Docker socket read-only. Koozle is a single binary with the UI embedded and SQLite inside: nothing else to deploy." },
  { icon: Radar, title: "Everything is discovered", text: "It follows Docker's event stream, attaches to every container as it starts, and resumes exactly where it left off after a restart." },
  { icon: Sparkles, title: "Logs become knowledge", text: "Lines are parsed, indexed and clustered into patterns. Baselines are learned per container and pattern, hour by hour." },
  { icon: Bell, title: "You hear about it first", text: "Spikes, new errors, crash loops and OOM kills become incidents with context, sent to Slack, Discord, Telegram, email or a webhook." },
];

export function How() {
  return (
    <section id="how" className="mx-auto max-w-6xl px-4 py-28 sm:px-6">
      <SectionHeader eyebrow="How it works" title="From docker run to “here’s what broke” in four steps." />
      <ol className="mt-14 grid gap-4 md:grid-cols-2 lg:grid-cols-4">
        {STEPS.map((s, i) => (
          <li key={s.title} className="relative rounded-2xl border border-line-soft bg-ink-2/50 p-6">
            <span className="font-mono text-xs text-fg-subtle">0{i + 1}</span>
            <s.icon className="mt-4 size-6 text-violet-bright" />
            <h3 className="mt-4 font-semibold">{s.title}</h3>
            <p className="mt-2 text-[15px] leading-relaxed text-fg-muted">{s.text}</p>
          </li>
        ))}
      </ol>
    </section>
  );
}
