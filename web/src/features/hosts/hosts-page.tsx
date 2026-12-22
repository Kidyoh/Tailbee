import { useNavigate } from "@tanstack/react-router";
import { Boxes, CheckCircle2, Container, KeyRound, LoaderCircle, MoreHorizontal, Plus, Server, ShieldCheck, Trash2, Unplug } from "lucide-react";
import { useMemo, useState } from "react";
import { RelativeTime } from "@/components/log/relative-time";
import { Button } from "@/components/ui/button";
import { CopyButton } from "@/components/ui/copy-button";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Panel, PanelHeader } from "@/components/ui/panel";
import { Segmented } from "@/components/ui/segmented";
import { Skeleton } from "@/components/ui/skeleton";
import { useCanEdit } from "@/lib/auth";
import { useCreateJoinToken, useDeleteJoinToken, useHosts, useJoinTokens, useRemoveHost, type AgentHost, type JoinTokenCreated } from "@/lib/hosts";
import { cn } from "@/lib/utils";

const STATUS: Record<string, { label: string; dot: string; text: string }> = {
  online: { label: "Online", dot: "bg-success", text: "text-success" },
  offline: { label: "Offline", dot: "bg-fg-subtle", text: "text-fg-muted" },
  revoked: { label: "Revoked", dot: "bg-error", text: "text-error" },
};

export function HostsPage() {
  const hosts = useHosts();
  const canEdit = useCanEdit();
  const [adding, setAdding] = useState(false);
  const agents = hosts.data?.agents ?? [];
  const local = hosts.data?.local;
  const online = agents.filter((a) => a.status === "online").length + (local?.connected ? 1 : 0);

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-4 p-4 sm:p-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold tracking-tight">Hosts</h1>
          <p className="text-sm text-fg-muted">
            Every machine and cluster sending logs here. {hosts.data ? `${online} online.` : ""}
          </p>
        </div>
        {canEdit && (
          <Button variant="primary" onClick={() => setAdding(true)}>
            <Plus />
            Add a host
          </Button>
        )}
      </div>

      <Panel>
        <PanelHeader title="Connected hosts" actions={<span className="tabular text-xs text-fg-subtle">{agents.length + (local ? 1 : 0)}</span>} />
        <ul className="flex flex-col">
          {hosts.isLoading && (
            <li className="p-4">
              <Skeleton className="h-12 w-full" />
            </li>
          )}
          {local && (
            <li className="flex items-center gap-3 border-t border-border px-4 py-3 first:border-t-0">
              <span className="flex size-9 items-center justify-center rounded-lg bg-accent-soft text-accent">
                <Server className="size-4" />
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2 text-sm">
                  <span className="font-medium">{local.name || "This server"}</span>
                  <span className="rounded-full bg-surface-2 px-2 py-0.5 text-[11px] text-fg-muted">this server · Docker</span>
                </div>
                <div className="text-xs text-fg-subtle">{local.connected ? `${local.readers} containers followed` : local.error || "Docker not connected"}</div>
              </div>
              <StatusPill status={local.connected ? "online" : "offline"} />
            </li>
          )}
          {agents.map((h) => (
            <HostRow key={h.id} host={h} canEdit={canEdit} />
          ))}
          {!hosts.isLoading && agents.length === 0 && (
            <li className="flex flex-col items-center gap-3 border-t border-border px-4 py-12 text-center first:border-t-0">
              <span className="flex size-11 items-center justify-center rounded-xl bg-surface-2 text-fg-muted">
                <Boxes className="size-5" />
              </span>
              <div>
                <p className="text-sm font-medium">Only this server so far</p>
                <p className="mx-auto mt-1 max-w-md text-sm text-fg-muted">
                  Add a host to collect logs from other machines and Kubernetes clusters. Their containers show up next to these, with search, patterns, incidents and alerts across all of them.
                </p>
              </div>
              {canEdit && (
                <Button variant="secondary" onClick={() => setAdding(true)}>
                  <Plus />
                  Add a host
                </Button>
              )}
            </li>
          )}
        </ul>
      </Panel>

      {canEdit && <TokensPanel />}
      {adding && <AddHostDialog onClose={() => setAdding(false)} known={agents.map((a) => a.id)} />}
    </div>
  );
}

function StatusPill({ status }: { status: string }) {
  const s = STATUS[status] ?? STATUS.offline!;
  return (
    <span className={cn("inline-flex items-center gap-1.5 text-xs font-medium", s.text)}>
      <span className={cn("size-2 rounded-full", s.dot, status === "online" && "animate-ping-soft")} />
      {s.label}
    </span>
  );
}

function HostRow({ host: h, canEdit }: { host: AgentHost; canEdit: boolean }) {
  const remove = useRemoveHost();
  const navigate = useNavigate();
  const lagging = h.status === "online" && (h.lagSeconds > 10 || h.queue > 5000);
  return (
    <li className="flex items-center gap-3 border-t border-border px-4 py-3 first:border-t-0">
      <span className="flex size-9 items-center justify-center rounded-lg bg-surface-2 text-fg-muted">{h.kind === "kubernetes" ? <Boxes className="size-4" /> : <Container className="size-4" />}</span>
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <button className="font-medium hover:underline" onClick={() => void navigate({ to: "/explore", search: { q: `host:${h.name}` } })} title="Search this host's logs">
            {h.name}
          </button>
          <span className="rounded-full bg-surface-2 px-2 py-0.5 text-[11px] text-fg-muted">{h.kind === "kubernetes" ? "Kubernetes" : h.kind === "local" ? "This computer" : "Docker"}</span>
          {lagging && <span className="rounded-full bg-warn-soft px-2 py-0.5 text-[11px] font-medium text-warn">behind by {Math.round(h.lagSeconds)} s</span>}
        </div>
        <div className="truncate text-xs text-fg-subtle">
          {h.containers} containers · {h.version || "unknown version"}
          {h.runtime ? ` · ${h.runtime}` : ""} · {new Date(h.lastSeen).getTime() > 0 ? <>seen <RelativeTime date={h.lastSeen} /></> : "never seen"}
          {h.lastIp ? ` from ${h.lastIp}` : ""}
          {h.error && h.status !== "online" ? ` · ${h.error}` : ""}
        </div>
      </div>
      <StatusPill status={h.status} />
      {canEdit && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${h.name}`}>
              <MoreHorizontal />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {h.status !== "revoked" && (
              <DropdownMenuItem
                onSelect={() => {
                  if (confirm(`Revoke ${h.name}? Its agent stops at once; its logs stay searchable.`)) remove.mutate({ id: h.id, forget: false });
                }}
              >
                <Unplug />
                Revoke
              </DropdownMenuItem>
            )}
            <DropdownMenuItem
              onSelect={() => {
                if (confirm(`Remove ${h.name}? It can join again later with a new token; its logs stay searchable.`)) remove.mutate({ id: h.id, forget: true });
              }}
            >
              <Trash2 />
              Remove
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </li>
  );
}

function TokensPanel() {
  const tokens = useJoinTokens(true);
  const del = useDeleteJoinToken();
  if (!tokens.data?.length) return null;
  return (
    <Panel>
      <PanelHeader title="Join tokens" description="Hosts that already joined keep working if you delete a token." />
      <ul className="flex flex-col">
        {tokens.data.map((t) => {
          const expired = new Date(t.expiresAt).getTime() > 0 && new Date(t.expiresAt).getTime() < Date.now();
          const spent = t.usesLeft === 0;
          return (
            <li key={t.id} className="flex items-center gap-3 border-t border-border px-4 py-2.5 first:border-t-0">
              <KeyRound className="size-4 text-fg-subtle" />
              <div className="min-w-0 flex-1 text-sm">
                <span className="font-medium">{t.name}</span> <code className="font-mono text-xs text-fg-subtle">{t.prefix}…</code>
                <div className="text-xs text-fg-subtle">
                  used by {t.uses} · {t.usesLeft < 0 ? "unlimited" : `${t.usesLeft} left`} ·{" "}
                  {new Date(t.expiresAt).getTime() > 0 ? <>expires {new Date(t.expiresAt).toLocaleString()}</> : "no expiry"}
                </div>
              </div>
              {(expired || spent) && <span className="rounded-full bg-surface-2 px-2 py-0.5 text-[11px] text-fg-muted">{expired ? "expired" : "used up"}</span>}
              <Button variant="ghost" size="sm" onClick={() => del.mutate(t.id)}>
                <Trash2 />
                Delete
              </Button>
            </li>
          );
        })}
      </ul>
    </Panel>
  );
}

const METHODS = [
  { value: "oneLine", label: "Linux server" },
  { value: "docker", label: "Docker" },
  { value: "kubernetes", label: "Kubernetes" },
  { value: "ssh", label: "SSH" },
  { value: "cloudInit", label: "cloud-init" },
  { value: "ansible", label: "Ansible" },
] as const;

// What each method does, shown under the command.
const METHOD_NOTE: Record<Method, string> = {
  oneLine: "Run it as root on the server. It downloads the agent from this hub, checks it, installs it as a systemd service and connects it; the agent then follows this hub's version.",
  docker: "Runs the agent as a container with read-only access to the Docker socket.",
  kubernetes: "The manifest runs the agent on every node as a DaemonSet with read-only access to pod logs.",
  ssh: "On the hub, tailbee hosts add installs agents on several servers at once over SSH (it makes its own token). The loop does the same from any machine with SSH access, using this token.",
  cloudInit: "Paste it into the user-data of new virtual machines: they join on first boot.",
  ansible: "Save it as a playbook and run it against your inventory.",
};
const MULTI: Method[] = ["ssh", "cloudInit", "ansible"];
type Method = (typeof METHODS)[number]["value"];

function AddHostDialog({ onClose, known }: { onClose: () => void; known: number[] }) {
  const create = useCreateJoinToken();
  const [name, setName] = useState("");
  const [many, setMany] = useState("one");
  const [expiry, setExpiry] = useState("24h");
  const [method, setMethod] = useState<Method>("oneLine");
  const [created, setCreated] = useState<JoinTokenCreated | null>(null);
  const hosts = useHosts(!!created);
  const joined = useMemo(() => (hosts.data?.agents ?? []).filter((a) => !known.includes(a.id) && a.status === "online"), [hosts.data, known]);
  const cmd = created ? created.commands[method] : "";

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent title="Add a host" description="Run one command on the machine (or cluster) whose containers you want here." className="max-w-2xl">
        <div className="flex flex-col gap-4 px-5 pb-5 pt-4">
          {!created ? (
            <form
              className="flex flex-col gap-4"
              onSubmit={(e) => {
                e.preventDefault();
                create.mutate(
                  { name: name.trim() || undefined, uses: many === "one" ? 1 : -1, ...(expiry !== "never" ? { expiresIn: expiry } : {}) },
                  { onSuccess: setCreated },
                );
              }}
            >
              <label className="flex flex-col gap-1.5">
                <span className="text-xs font-medium text-fg-muted">Label (optional)</span>
                <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="web-2, staging cluster…" maxLength={80} />
              </label>
              <div className="flex flex-wrap gap-6">
                <div className="flex flex-col gap-1.5">
                  <span className="text-xs font-medium text-fg-muted">For</span>
                  <Segmented
                    label="How many hosts"
                    value={many}
                    onChange={setMany}
                    options={[
                      { value: "one", label: "One host" },
                      { value: "many", label: "Many (cluster, fleet)" },
                    ]}
                  />
                </div>
                <div className="flex flex-col gap-1.5">
                  <span className="text-xs font-medium text-fg-muted">Token expires</span>
                  <Segmented
                    label="Expiry"
                    value={expiry}
                    onChange={setExpiry}
                    options={[
                      { value: "1h", label: "1 hour" },
                      { value: "24h", label: "1 day" },
                      { value: "7d", label: "7 days" },
                      { value: "never", label: "Never" },
                    ]}
                  />
                </div>
              </div>
              <p className="text-xs text-fg-subtle">
                The token only lets a host join. Each host then gets its own credential, which you can revoke here at any time.
              </p>
              <div className="flex justify-end">
                <Button type="submit" variant="primary" disabled={create.isPending}>
                  {create.isPending ? <LoaderCircle className="animate-spin" /> : <KeyRound />}
                  Create join command
                </Button>
              </div>
            </form>
          ) : (
            <>
              <div className="-mx-1 overflow-x-auto px-1">
                <Segmented label="Install method" value={method} onChange={(v) => setMethod(v as Method)} options={[...METHODS]} />
              </div>
              <div className="relative">
                <pre className="overflow-x-auto rounded-lg border border-border bg-surface-1 p-3 pr-24 font-mono text-[11.5px] leading-5 text-fg" data-testid="join-command">
                  {cmd}
                </pre>
                <div className="absolute right-2 top-2">
                  <CopyButton text={cmd} />
                </div>
              </div>
              <p className="flex items-start gap-1.5 text-xs text-fg-muted">
                <ShieldCheck className="mt-px size-3.5 shrink-0 text-success" />
                The token is shown only now. {created.info.usesLeft < 0 ? "Any number of hosts can join with it" : "One host can join with it"}
                {new Date(created.info.expiresAt).getTime() > 0 ? `, until ${new Date(created.info.expiresAt).toLocaleString()}` : ""}.
              </p>
              <p className="-mt-2 text-xs text-fg-muted">{METHOD_NOTE[method]}</p>
              {MULTI.includes(method) && created.info.usesLeft >= 0 && (
                <p className="rounded-md bg-warn-soft px-3 py-2 text-xs text-warn">
                  This token lets one host join. For several servers, create a token for <b>Many</b>.
                </p>
              )}
              {created.hub.startsWith("http://") && (
                <p className="rounded-md bg-warn-soft px-3 py-2 text-xs text-warn">
                  This hub is reached over plain HTTP, so the command allows an unencrypted connection. Run <code className="font-mono">tailbee setup</code> on the hub to get HTTPS.
                </p>
              )}
              <div className="flex items-center gap-2 rounded-lg border border-border px-3 py-2.5 text-sm" aria-live="polite">
                {joined.length > 0 ? (
                  <>
                    <CheckCircle2 className="size-4 text-success" />
                    <span>
                      <b>{joined.map((j) => j.name).join(", ")}</b> joined with {joined.reduce((n, j) => n + j.containers, 0)} containers.
                    </span>
                  </>
                ) : (
                  <>
                    <LoaderCircle className="size-4 animate-spin text-fg-subtle" />
                    <span className="text-fg-muted">Waiting for a host to connect…</span>
                  </>
                )}
                <Button variant="ghost" size="sm" className="ml-auto" onClick={onClose}>
                  {joined.length ? "Done" : "Close"}
                </Button>
              </div>
            </>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
