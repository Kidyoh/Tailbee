import { Check, Copy, FlaskConical, Plug, Container as ContainerIcon } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { useInfo, useSetDemo } from "@/lib/api/queries";
import { useCanEdit, VIEWER_HINT } from "@/lib/auth";

function CommandBlock({ command }: { command: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className="group relative mt-3 rounded-lg border border-border bg-bg">
      <pre className="overflow-x-auto px-4 py-3 pr-12 font-mono text-xs leading-5 text-fg">{command}</pre>
      <Button
        variant="ghost"
        size="icon-sm"
        className="absolute right-2 top-2"
        aria-label="Copy command"
        onClick={() =>
          void navigator.clipboard?.writeText(command).then(() => {
            setCopied(true);
            setTimeout(() => setCopied(false), 1500);
          })
        }
      >
        {copied ? <Check /> : <Copy />}
      </Button>
    </div>
  );
}

const RUN_WITH_SOCKET = `docker run -d --name tailbee -p 7070:7070 \\
  -v /var/run/docker.sock:/var/run/docker.sock:ro \\
  -v tailbee-data:/data \\
  ghcr.io/kidyoh/tailbee:latest`;

const HELLO = `docker run -d --name hello alpine sh -c \\
  'while true; do echo "INFO hello from $(hostname)"; sleep 1; done'`;

/** Shown when there are no containers: explains the exact fix and offers demo mode. */
export function EmptyState() {
  const info = useInfo();
  const demo = useSetDemo();
  const canEdit = useCanEdit();
  const docker = info.data?.docker;
  const noDocker = !docker || !docker.connected;

  return (
    <div className="surface mx-auto mt-[6vh] w-full max-w-2xl p-6 md:p-8 animate-fade-in">
      <div className="flex size-10 items-center justify-center rounded-lg bg-accent-soft text-accent">
        {noDocker ? <Plug className="size-5" /> : <ContainerIcon className="size-5" />}
      </div>
      {noDocker ? (
        <>
          <h2 className="mt-4 text-xl font-semibold tracking-tight">Connect Tailbee to Docker</h2>
          <p className="mt-1 text-sm text-fg-muted">
            Tailbee reads logs through the Docker socket. {docker ? "It can't reach the daemon right now." : "Docker discovery is turned off."} Mount the socket read-only
            and restart:
          </p>
          <CommandBlock command={RUN_WITH_SOCKET} />
          <p className="mt-4 text-sm text-fg-muted">No Docker? Put Tailbee in front of any command, or follow PM2 apps and log files, on this machine:</p>
          <CommandBlock command={"tailbee run npm run dev\ntailbee follow 'logs/*.log'"} />
          {docker?.error && <p className="mt-2 font-mono text-2xs text-fg-subtle">Last error: {docker.error}</p>}
        </>
      ) : (
        <>
          <h2 className="mt-4 text-xl font-semibold tracking-tight">No containers running{docker.host ? ` on ${docker.host}` : ""}</h2>
          <p className="mt-1 text-sm text-fg-muted">Tailbee is connected and watching. Start any container and its logs will stream in here within a second — for example:</p>
          <CommandBlock command={HELLO} />
        </>
      )}
      <div className="mt-6 flex flex-wrap items-center gap-3 border-t border-border pt-5">
        <Button variant="primary" size="lg" onClick={() => demo.mutate(true)} disabled={demo.isPending || !canEdit} title={canEdit ? undefined : VIEWER_HINT}>
          <FlaskConical />
          {demo.isPending ? "Starting demo…" : "Try demo mode"}
        </Button>
        <p className="text-xs text-fg-subtle">Simulates a five-service shop with real-looking traffic and a scripted incident every few minutes.</p>
      </div>
    </div>
  );
}
