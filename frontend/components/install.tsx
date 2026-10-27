"use client";

import { Download, ShieldCheck } from "lucide-react";
import { useState } from "react";
import { ARCH_LABEL, formatSize, OS_LABEL, type Release } from "@/lib/releases";
import { COMPOSE, DOCKER_RUN, INSTALL_SH, RELEASES_URL } from "@/lib/site";
import { CopyCommand } from "./copy-command";

const TABS = ["Docker", "Compose", "Binary", "Demo"] as const;
type Tab = (typeof TABS)[number];

export function Install({ release }: { release: Release | null }) {
  const [tab, setTab] = useState<Tab>("Docker");
  return (
    <div className="ring-gradient rounded-2xl bg-ink-2/80 p-2">
      <div role="tablist" aria-label="Install method" className="flex gap-1 border-b border-line-soft p-1 pb-3">
        {TABS.map((t) => (
          <button
            key={t}
            role="tab"
            aria-selected={tab === t}
            onClick={() => setTab(t)}
            className={`rounded-lg px-3.5 py-1.5 text-sm transition-colors ${tab === t ? "bg-ink-3 text-fg" : "text-fg-muted hover:text-fg"}`}
          >
            {t}
          </button>
        ))}
        {release && <span className="ml-auto self-center pr-2 text-xs text-fg-subtle">Latest: v{release.version}</span>}
      </div>
      <div role="tabpanel" className="p-4 sm:p-5">
        {tab === "Docker" && (
          <Steps
            steps={[
              { title: "Start Koozle with access to the Docker socket", body: <CopyCommand command={DOCKER_RUN} /> },
              { title: "Find the one-time setup code", body: <CopyCommand command="docker logs koozle 2>&1 | grep setup_code" /> },
              { title: "Open localhost:7070 and create your admin account", body: <p className="text-sm text-fg-muted">Every running container shows up within a second.</p> },
            ]}
          />
        )}
        {tab === "Compose" && (
          <div>
            <p className="mb-3 text-sm text-fg-muted">
              Save as <code className="rounded bg-ink-3 px-1.5 py-0.5 text-[12px] text-fg">docker-compose.yml</code>, then{" "}
              <code className="rounded bg-ink-3 px-1.5 py-0.5 text-[12px] text-fg">docker compose up -d</code>.
            </p>
            <pre className="overflow-x-auto rounded-xl border border-line bg-ink/80 p-4 font-mono text-[12.5px] leading-6 text-fg-muted">{COMPOSE}</pre>
          </div>
        )}
        {tab === "Binary" && (
          <div>
            <p className="mb-3 text-sm text-fg-muted">Linux and macOS. Detects your platform, verifies the SHA-256 checksum, installs to /usr/local/bin.</p>
            <CopyCommand command={INSTALL_SH} />
            {release ? (
              <div className="mt-5 overflow-hidden rounded-xl border border-line-soft">
                <table className="w-full text-sm">
                  <tbody>
                    {release.assets.map((a) => (
                      <tr key={a.file} className="border-t border-line-soft first:border-t-0">
                        <td className="px-4 py-2.5 text-fg">
                          {OS_LABEL[a.os] ?? a.os} <span className="text-fg-subtle">· {ARCH_LABEL[a.arch] ?? a.arch}</span>
                        </td>
                        <td className="hidden px-4 py-2.5 font-mono text-xs text-fg-subtle sm:table-cell">{formatSize(a.size)}</td>
                        <td className="px-4 py-2.5 text-right">
                          <a href={a.url} className="inline-flex items-center gap-1.5 text-violet-bright hover:underline">
                            <Download className="size-3.5" />
                            {a.file.endsWith(".zip") ? ".zip" : ".tar.gz"}
                          </a>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                <a href={release.checksums} className="flex items-center gap-2 border-t border-line-soft px-4 py-2.5 text-xs text-fg-subtle hover:text-fg">
                  <ShieldCheck className="size-3.5" /> SHA-256 checksums for v{release.version}
                </a>
              </div>
            ) : (
              <p className="mt-4 text-xs text-fg-subtle">
                Direct downloads for Linux, macOS and Windows are published to <span className="font-mono">{RELEASES_URL}</span> with every release.
              </p>
            )}
          </div>
        )}
        {tab === "Demo" && (
          <div>
            <p className="mb-3 text-sm text-fg-muted">
              No containers handy? Demo mode simulates a five-service shop with an incident every ten minutes — a bad deploy, a memory leak, a cache
              storm or a full cascade. Sign in as <span className="font-mono text-fg">admin</span>.
            </p>
            <CopyCommand command={"docker run --rm -p 7070:7070 -e KOOZLE_DEMO=true -e KOOZLE_DOCKER=false \\\n  -e KOOZLE_ADMIN_PASSWORD=demo-password ghcr.io/kidyoh/koozle:latest"} />
          </div>
        )}
      </div>
    </div>
  );
}

function Steps({ steps }: { steps: { title: string; body: React.ReactNode }[] }) {
  return (
    <ol className="flex flex-col gap-5">
      {steps.map((s, i) => (
        <li key={s.title} className="grid grid-cols-[1.75rem_1fr] gap-3">
          <span className="flex size-7 items-center justify-center rounded-full bg-violet/20 text-xs font-semibold text-violet-bright">{i + 1}</span>
          <div className="min-w-0">
            <p className="mb-2 mt-0.5 text-sm font-medium">{s.title}</p>
            {s.body}
          </div>
        </li>
      ))}
    </ol>
  );
}
