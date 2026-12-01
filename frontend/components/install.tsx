"use client";

import { Box, Download, FileCode2, PlayCircle, ShieldCheck, Terminal } from "lucide-react";
import { useState } from "react";
import { ARCH_LABEL, formatSize, OS_LABEL, type Release } from "@/lib/releases";
import { COMPOSE, DOCKER_RUN, GITHUB_URL, INSTALL_SH, RELEASES_URL } from "@/lib/site";
import { CopyCommand } from "./copy-command";
import { Heading } from "./heading";

const DEMO = "docker run --rm -p 7070:7070 -e TAILBEE_DEMO=true -e TAILBEE_DOCKER=false \\\n  -e TAILBEE_ADMIN_PASSWORD=demo-password ghcr.io/kidyoh/tailbee:latest";

const TABS = [
  { id: "docker", label: "Docker", Icon: Box },
  { id: "compose", label: "Compose", Icon: FileCode2 },
  { id: "binary", label: "Binary", Icon: Terminal },
  { id: "demo", label: "Demo", Icon: PlayCircle },
] as const;
type Tab = (typeof TABS)[number]["id"];

export function Install({ release }: { release: Release | null }) {
  const [tab, setTab] = useState<Tab>("docker");
  return (
    <section id="install" className="mx-auto max-w-6xl scroll-mt-24 px-5 pt-28 sm:px-8 sm:pt-36">
      <Heading
        title={
          <>
            Running in
            <br /> thirty seconds.
          </>
        }
      >
        Docker, Compose or a single binary. Tailbee finds every container on the host by itself{release ? <>. Latest release: v{release.version}</> : null}.
      </Heading>
      <div className="mt-10 grid grid-cols-1 gap-4 lg:grid-cols-[15rem_minmax(0,1fr)]">
        <div role="tablist" aria-label="Install method" className="flex gap-1 overflow-x-auto rounded-2xl bg-soft p-1.5 lg:flex-col">
          {TABS.map(({ id, label, Icon }) => (
            <button
              key={id}
              role="tab"
              aria-selected={tab === id}
              onClick={() => setTab(id)}
              className={`flex shrink-0 items-center gap-2.5 rounded-xl px-4 py-3 text-left text-[14.5px] font-medium transition-colors ${tab === id ? "bg-white text-ink shadow-sm" : "text-muted hover:text-ink"}`}
            >
              <Icon className="size-4" /> {label}
            </button>
          ))}
        </div>
        <div role="tabpanel" className="min-w-0 rounded-2xl border border-line p-5 sm:p-7">
          {tab === "docker" && (
            <Steps
              steps={[
                ["Start Tailbee next to your containers", <CopyCommand key="c" command={DOCKER_RUN} />],
                ["Find the one-time setup code", <CopyCommand key="c" command="docker logs tailbee 2>&1 | grep setup_code" />],
                ["Open localhost:7070 and create your admin account", <p key="p" className="text-[14px] text-muted">Every running container shows up within a second.</p>],
              ]}
            />
          )}
          {tab === "compose" && (
            <div>
              <p className="text-[14.5px] text-muted">
                Save as <code className="rounded bg-soft px-1.5 py-0.5 text-[12.5px] text-ink">docker-compose.yml</code>, then run{" "}
                <code className="rounded bg-soft px-1.5 py-0.5 text-[12.5px] text-ink">docker compose up -d</code>.
              </p>
              <pre className="mt-4 overflow-x-auto rounded-xl bg-ink p-4 font-mono text-[12.5px] leading-6 text-[#e9e7f5]">{COMPOSE}</pre>
            </div>
          )}
          {tab === "binary" && (
            <div>
              <p className="text-[14.5px] text-muted">Linux and macOS. Detects your platform, verifies the SHA-256 checksum and installs to /usr/local/bin.</p>
              <CopyCommand command={INSTALL_SH} className="mt-4" />
              {release ? (
                <div className="mt-5 overflow-hidden rounded-xl border border-line">
                  <table className="w-full text-[14px]">
                    <tbody>
                      {release.assets.map((a) => (
                        <tr key={a.file} className="border-t border-line first:border-t-0">
                          <td className="px-4 py-2.5">
                            {OS_LABEL[a.os] ?? a.os} <span className="text-muted">· {ARCH_LABEL[a.arch] ?? a.arch}</span>
                          </td>
                          <td className="hidden px-4 py-2.5 font-mono text-[12px] text-muted sm:table-cell">{formatSize(a.size)}</td>
                          <td className="px-4 py-2.5 text-right">
                            <a href={a.url} className="inline-flex items-center gap-1.5 font-semibold text-violet-ink hover:underline">
                              <Download className="size-3.5" /> {a.file.endsWith(".zip") ? ".zip" : ".tar.gz"}
                            </a>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  <a href={release.checksums} className="flex items-center gap-2 border-t border-line bg-soft px-4 py-2.5 text-[12.5px] text-muted hover:text-ink">
                    <ShieldCheck className="size-3.5" /> SHA-256 checksums for v{release.version}
                  </a>
                </div>
              ) : (
                <p className="mt-4 text-[13px] text-muted">
                  Direct downloads for Linux, macOS and Windows are published to{" "}
                  <a href={RELEASES_URL || `${GITHUB_URL}/releases`} className="break-all font-mono underline">
                    {RELEASES_URL || "GitHub Releases"}
                  </a>{" "}
                  with every release.
                </p>
              )}
            </div>
          )}
          {tab === "demo" && (
            <div>
              <p className="text-[14.5px] text-muted">
                No containers handy? Demo mode simulates a five-service shop with an incident every ten minutes: a bad deploy, a memory leak, a cache storm or a
                full cascade. Sign in as <span className="font-mono text-ink">admin</span> / <span className="font-mono text-ink">demo-password</span>.
              </p>
              <CopyCommand command={DEMO} className="mt-4" />
            </div>
          )}
        </div>
      </div>
    </section>
  );
}

function Steps({ steps }: { steps: [string, React.ReactNode][] }) {
  return (
    <ol className="flex flex-col gap-6">
      {steps.map(([title, body], i) => (
        <li key={title} className="grid grid-cols-[1.75rem_minmax(0,1fr)] gap-4">
          <span className="flex size-7 items-center justify-center rounded-full bg-yellow text-[12px] font-semibold">{i + 1}</span>
          <div className="min-w-0">
            <p className="mb-2.5 mt-0.5 text-[15px] font-semibold">{title}</p>
            {body}
          </div>
        </li>
      ))}
    </ol>
  );
}
