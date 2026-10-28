import type { ReactNode } from "react";
import { ARCH_LABEL, formatSize, OS_LABEL, type Release } from "@/lib/releases";
import { COMPOSE, DOCKER_RUN, INSTALL_SH, RELEASES_URL } from "@/lib/site";
import { CopyCommand } from "./copy-command";
import { SectionHead } from "./section-head";

const DEMO = "docker run --rm -p 7070:7070 -e KOOZLE_DEMO=true -e KOOZLE_DOCKER=false \\\n  -e KOOZLE_ADMIN_PASSWORD=demo-password ghcr.io/kidyoh/koozle:latest";

/** One classified ad: a boxed heading in caps, a short serif body and the goods. */
function Ad({ head, tag, children, className }: { head: string; tag: string; children: ReactNode; className?: string }) {
  return (
    <article className={`min-w-0 border border-ink bg-paper p-5 sm:p-6 ${className ?? ""}`}>
      <div className="flex items-baseline justify-between gap-3 border-b border-ink pb-2">
        <h3 className="font-sans text-[13px] font-bold uppercase tracking-[0.14em]">{head}</h3>
        <span className="font-mono text-[11px] text-ink-muted">{tag}</span>
      </div>
      <div className="mt-4 font-serif text-[15.5px] leading-[1.55] text-ink-2">{children}</div>
    </article>
  );
}

export function Classifieds({ release }: { release: Release | null }) {
  return (
    <section className="mx-auto max-w-7xl px-4 pt-24 sm:px-8">
      <SectionHead
        id="classifieds"
        page="C4"
        name="Classifieds"
        title={<>Wanted: one container. <em>Will pay in insight.</em></>}
        deck={
          <>
            Four ways to install. All of them take under a minute, none of them need a config file
            {release ? <> — latest edition v{release.version}</> : null}.
          </>
        }
      />
      <div className="mt-10 grid grid-cols-1 gap-5 lg:grid-cols-2">
        <Ad head="Docker · most popular" tag="ad. 01">
          <p>Start it next to your containers with read-only access to the socket. Every running container appears within a second.</p>
          <CopyCommand command={DOCKER_RUN} className="mt-4" />
          <p className="mt-4 text-[14px] italic text-ink-muted">Then fetch the one-time setup code and open localhost:7070:</p>
          <CopyCommand command="docker logs koozle 2>&1 | grep setup_code" className="mt-2" />
        </Ad>
        <Ad head="Compose · for keeps" tag="ad. 02">
          <p>
            Save as <code className="font-mono text-[13px]">docker-compose.yml</code>, then run <code className="font-mono text-[13px]">docker compose up -d</code>.
          </p>
          <pre className="mt-4 overflow-x-auto border border-ink/40 bg-paper-2 px-4 py-3 font-mono text-[12px] leading-[1.6] text-ink">{COMPOSE}</pre>
        </Ad>
        <Ad head="Single binary · no Docker image" tag="ad. 03">
          <p>Linux and macOS. Detects your platform, verifies the SHA-256 checksum and installs to /usr/local/bin.</p>
          <CopyCommand command={INSTALL_SH} className="mt-4" />
          {release ? (
            <table className="mt-5 w-full border-collapse font-sans text-[13px]">
              <tbody>
                {release.assets.map((a) => (
                  <tr key={a.file} className="border-b border-dotted border-ink/50">
                    <td className="py-2">
                      {OS_LABEL[a.os] ?? a.os} <span className="text-ink-muted">· {ARCH_LABEL[a.arch] ?? a.arch}</span>
                    </td>
                    <td className="py-2 text-right font-mono text-[12px] text-ink-muted">{formatSize(a.size)}</td>
                    <td className="py-2 pl-4 text-right">
                      <a href={a.url} className="font-semibold underline decoration-coral decoration-2 underline-offset-4 hover:text-coral-ink">
                        {a.file.endsWith(".zip") ? ".zip" : ".tar.gz"}
                      </a>
                    </td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr>
                  <td colSpan={3} className="pt-3 text-[12px] text-ink-muted">
                    <a href={release.checksums} className="underline underline-offset-4 hover:text-ink">
                      SHA-256 checksums for v{release.version}
                    </a>
                  </td>
                </tr>
              </tfoot>
            </table>
          ) : (
            <p className="mt-4 text-[13.5px] italic text-ink-muted">
              Direct downloads for Linux, macOS and Windows are published to <span className="break-all font-mono not-italic">{RELEASES_URL}</span> with every
              release.
            </p>
          )}
        </Ad>
        <Ad head="Demo · no containers required" tag="ad. 04">
          <p>
            Simulates a five-service shop with an incident every ten minutes — a bad deploy, a memory leak, a cache storm or a full cascade. Sign in as{" "}
            <span className="font-mono text-[13px] text-ink">admin</span> / <span className="font-mono text-[13px] text-ink">demo-password</span>.
          </p>
          <CopyCommand command={DEMO} className="mt-4" />
        </Ad>
      </div>
    </section>
  );
}
