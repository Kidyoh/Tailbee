import { Link, useNavigate, useRouterState } from "@tanstack/react-router";
import { Bell, ChevronRight, LayoutDashboard, PanelLeftClose, PanelLeftOpen, Puzzle, ScrollText, Search, Server, Siren, type LucideIcon } from "lucide-react";
import { useMemo, useState } from "react";
import { ContainerTag } from "@/components/log/container-tag";
import { containerStatus, StatusDot } from "@/components/log/status-dot";
import { Input } from "@/components/ui/input";
import { Kbd } from "@/components/ui/kbd";
import { Tooltip } from "@/components/ui/tooltip";
import type { Container } from "@/lib/api/client";
import { useIncidents } from "@/lib/api/queries";
import { formatRate } from "@/lib/format";
import { activeContainers, useLive } from "@/lib/live";
import { useUI } from "@/lib/ui-store";
import { cn } from "@/lib/utils";
import { Logo } from "./logo";

const NAV: { to: "/" | "/logs" | "/explore" | "/patterns" | "/anomalies" | "/alerts" | "/hosts"; label: string; icon: LucideIcon; keys: string; match?: string[] }[] = [
  { to: "/", label: "Overview", icon: LayoutDashboard, keys: "G O" },
  { to: "/logs", label: "Live logs", icon: ScrollText, keys: "G L" },
  { to: "/explore", label: "Explore", icon: Search, keys: "G E" },
  { to: "/patterns", label: "Patterns", icon: Puzzle, keys: "G P" },
  { to: "/anomalies", label: "Anomalies", icon: Siren, keys: "G A", match: ["/incidents"] },
  { to: "/alerts", label: "Alerts", icon: Bell, keys: "G R" },
  { to: "/hosts", label: "Hosts", icon: Server, keys: "G H" },
];

/** Ongoing incidents: seeded from the API, kept fresh by the live stream. */
function useOpenIncidentCount(): number {
  const [now] = useState(() => Date.now());
  const res = useIncidents({ from: now - 7 * 86400_000, to: now + 365 * 86400_000 }, "open", 30_000);
  const live = useLive((s) => s.incidents);
  return useMemo(() => {
    const ids = new Set((res.data ?? []).filter((i) => i.ongoing && i.title).map((i) => i.id));
    for (const id of Object.keys(live)) ids.add(Number(id));
    return ids.size;
  }, [res.data, live]);
}

function groupContainers(cs: Container[]): [string, Container[]][] {
  const groups = new Map<string, Container[]>();
  for (const c of cs) {
    const key = c.project || (c.host === "demo" ? "demo" : "standalone");
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key)!.push(c);
  }
  return [...groups.entries()].sort(([a], [b]) => (a === "standalone" ? 1 : b === "standalone" ? -1 : a.localeCompare(b)));
}

export function SidebarContent({ collapsed, onNavigate }: { collapsed: boolean; onNavigate?: () => void }) {
  const path = useRouterState({ select: (s) => s.location.pathname });
  const toggle = useUI((s) => s.toggleSidebar);
  const openIncidents = useOpenIncidentCount();

  return (
    <div className="flex h-full flex-col">
      <div className={cn("flex h-12 shrink-0 items-center gap-2 px-3", collapsed && "justify-center px-0")}>
        <Logo className="size-6 shrink-0" />
        {!collapsed && <span className="flex-1 text-[15px] font-semibold tracking-tight">Tailbee</span>}
        {!collapsed && (
          <Tooltip content={<span className="flex items-center gap-1.5">Collapse sidebar <Kbd>[</Kbd></span>}>
            <button onClick={toggle} aria-label="Collapse sidebar" className="hidden rounded-md p-1 text-fg-subtle hover:bg-surface-2 hover:text-fg lg:inline-flex">
              <PanelLeftClose className="size-4" />
            </button>
          </Tooltip>
        )}
      </div>

      <nav aria-label="Main" className={cn("flex flex-col gap-0.5 px-2 pb-2", collapsed && "items-center")}>
        {NAV.map((item) => {
          const active = item.to === "/" ? path === "/" : path.startsWith(item.to) || !!item.match?.some((m) => path.startsWith(m));
          const badge = item.to === "/anomalies" && openIncidents > 0 ? openIncidents : 0;
          const link = (
            <Link
              to={item.to}
              onClick={onNavigate}
              aria-current={active ? "page" : undefined}
              className={cn(
                "group flex h-8 items-center gap-2.5 rounded-md px-2 text-sm text-fg-muted transition-colors hover:bg-surface-2 hover:text-fg",
                active && "bg-surface-2 font-medium text-fg",
                collapsed && "w-8 justify-center px-0",
              )}
            >
              <span className="relative">
                <item.icon className={cn("size-4 shrink-0", active && "text-accent")} />
                {collapsed && badge > 0 && <span className="absolute -right-1 -top-1 size-2 rounded-full bg-error ring-2 ring-surface-1" />}
              </span>
              {!collapsed && <span className="flex-1">{item.label}</span>}
              {!collapsed && badge > 0 && (
                <span aria-label={`${badge} ongoing incidents`} className="flex h-4 min-w-4 items-center justify-center rounded-full bg-error px-1 text-[10px] font-semibold tabular text-white group-hover:hidden dark:text-[oklch(0.16_0.02_25)]">
                  {badge}
                </span>
              )}
              {!collapsed && <span className="hidden text-2xs text-fg-subtle group-hover:inline">{item.keys}</span>}
            </Link>
          );
          return collapsed ? (
            <Tooltip key={item.to} side="right" content={item.label}>
              {link}
            </Tooltip>
          ) : (
            <div key={item.to}>{link}</div>
          );
        })}
      </nav>

      <ContainerTree collapsed={collapsed} {...(onNavigate ? { onNavigate } : {})} />

      <SidebarFooter collapsed={collapsed} />
    </div>
  );
}

function ContainerTree({ collapsed, onNavigate }: { collapsed: boolean; onNavigate?: () => void }) {
  const containers = useLive((s) => s.containers);
  const perSource = useLive((s) => s.perSource);
  const host = useUI((s) => s.host);
  const [filter, setFilter] = useState("");
  const [closed, setClosed] = useState<Record<string, boolean>>({});
  const navigate = useNavigate();

  const visible = useMemo(() => {
    const f = filter.toLowerCase();
    return activeContainers(containers).filter((c) => (!host || c.host === host) && (!f || c.name.toLowerCase().includes(f)));
  }, [containers, filter, host]);
  // With containers from several hosts, show which host each one is on.
  const manyHosts = useMemo(() => new Set(visible.map((c) => c.host)).size > 1, [visible]);
  const groups = useMemo(() => groupContainers(visible), [visible]);

  const open = (name: string) => {
    void navigate({ to: "/logs", search: { c: name } });
    onNavigate?.();
  };

  if (containers === null) {
    return (
      <div className="flex flex-col gap-2 px-4 py-3">
        {Array.from({ length: 5 }, (_, i) => (
          <div key={i} className="skeleton h-4" style={{ width: `${60 + ((i * 17) % 35)}%` }} />
        ))}
      </div>
    );
  }

  if (collapsed) {
    return (
      <div className="flex min-h-0 flex-1 flex-col items-center gap-1 overflow-y-auto border-t border-border py-2">
        {visible.map((c) => (
          <Tooltip key={c.sourceId} side="right" content={`${c.name} · ${c.state}`}>
            <button onClick={() => open(c.name)} className="relative flex size-8 items-center justify-center rounded-md hover:bg-surface-2" aria-label={`Tail ${c.name}`}>
              <ContainerTag name={c.name} dotOnly />
              <StatusDot status={containerStatus(c)} className="absolute bottom-1.5 right-1.5 size-1.5" />
            </button>
          </Tooltip>
        ))}
      </div>
    );
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col border-t border-border">
      <div className="flex items-center justify-between px-4 pb-1 pt-3">
        <span className="text-2xs font-medium uppercase tracking-wider text-fg-subtle">Containers</span>
        <span className="tabular text-2xs text-fg-subtle">{visible.length}</span>
      </div>
      {activeContainers(containers).length > 8 && (
        <div className="px-3 pb-1">
          <Input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder="Filter…" className="h-7 text-xs" aria-label="Filter containers" />
        </div>
      )}
      <nav className="min-h-0 flex-1 overflow-y-auto px-2 pb-2" aria-label="Containers">
        {visible.length === 0 && <p className="px-2 py-2 text-xs text-fg-subtle">{filter ? "No matches" : "No containers running"}</p>}
        {groups.map(([group, items]) => (
          <div key={group}>
            <button
              onClick={() => setClosed((s) => ({ ...s, [group]: !s[group] }))}
              className="flex h-7 w-full items-center gap-1 rounded-md px-1 text-xs text-fg-muted hover:text-fg"
              aria-expanded={!closed[group]}
            >
              <ChevronRight className={cn("size-3.5 transition-transform", !closed[group] && "rotate-90")} />
              <span className="truncate font-medium">{group}</span>
              <span className="ml-auto tabular text-2xs text-fg-subtle">{items.length}</span>
            </button>
            {!closed[group] && (
              <ul aria-label={`${group} containers`}>
                {items.map((c) => {
                const rate = perSource[String(c.sourceId)] ?? 0;
                return (
                  <li key={c.sourceId}>
                  <button
                    onClick={() => open(c.name)}
                    className="group flex h-7 w-full items-center gap-2 rounded-md pl-6 pr-2 text-left text-xs hover:bg-surface-2"
                    title={`${c.name} — ${c.image}${manyHosts ? ` on ${c.host}` : ""}`}
                  >
                    <StatusDot status={containerStatus(c)} pulse={c.health === "unhealthy" || c.state === "restarting"} />
                    <ContainerTag name={c.name} className="min-w-0 flex-1" />
                    {manyHosts && <span className="max-w-16 truncate text-2xs text-fg-subtle">{c.host}</span>}
                    <span className="tabular text-2xs text-fg-subtle">{rate > 0 ? `${formatRate(rate)}/s` : ""}</span>
                  </button>
                  </li>
                );
              })}
              </ul>
            )}
          </div>
        ))}
      </nav>
    </div>
  );
}

function SidebarFooter({ collapsed }: { collapsed: boolean }) {
  const status = useLive((s) => s.status);
  const toggle = useUI((s) => s.toggleSidebar);
  const label = status === "open" ? "Connected" : status === "connecting" ? "Connecting…" : "Reconnecting…";
  if (collapsed) {
    return (
      <div className="flex flex-col items-center gap-2 border-t border-border py-2">
        <Tooltip side="right" content={label}>
          <span className={cn("size-2 rounded-full", status === "open" ? "bg-success" : "bg-warn animate-pulse-dot text-warn")} />
        </Tooltip>
        <Tooltip side="right" content="Expand sidebar">
          <button onClick={toggle} aria-label="Expand sidebar" className="rounded-md p-1.5 text-fg-subtle hover:bg-surface-2 hover:text-fg">
            <PanelLeftOpen className="size-4" />
          </button>
        </Tooltip>
      </div>
    );
  }
  return (
    <div className="flex h-10 items-center gap-2 border-t border-border px-4 text-xs text-fg-subtle">
      <span className={cn("size-1.5 rounded-full", status === "open" ? "bg-success" : "bg-warn animate-pulse-dot text-warn")} />
      <span>{label}</span>
    </div>
  );
}
