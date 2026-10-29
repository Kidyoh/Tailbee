import { useNavigate, useRouterState } from "@tanstack/react-router";
import { FlaskConical, KeyRound, LogOut, Menu, Moon, Search, Server, Settings, Sparkles, Sun, Users } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { Avatar } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Kbd } from "@/components/ui/kbd";
import { Tooltip } from "@/components/ui/tooltip";
import { useInfo, useSetDemo } from "@/lib/api/queries";
import { useAuthStatus, useCanEdit, useLogout } from "@/lib/auth";
import { useLive } from "@/lib/live";
import { cycleTheme, useIsDark } from "@/lib/theme";
import { FOCUS_SEARCH_EVENT, useUI } from "@/lib/ui-store";
import { isMac } from "@/lib/utils";
import { TimeRangePicker } from "./time-range-picker";

const TITLES: Record<string, string> = {
  "/": "Overview",
  "/logs": "Live logs",
  "/explore": "Explore",
  "/patterns": "Patterns",
  "/anomalies": "Anomalies",
  "/alerts": "Alerts",
  "/hosts": "Hosts",
  "/settings": "Settings",
};

function titleFor(path: string): string {
  if (path.startsWith("/incidents/")) return "Incident";
  return TITLES[path] ?? "Tailbee";
}

export function TopBar() {
  const path = useRouterState({ select: (s) => s.location.pathname });
  const setMobileNav = useUI((s) => s.setMobileNav);
  const setPalette = useUI((s) => s.setPalette);
  const dark = useIsDark();

  return (
    <header className="flex h-12 shrink-0 items-center gap-2 border-b border-border bg-bg/80 px-3 backdrop-blur md:px-4">
      <Button variant="ghost" size="icon" className="md:hidden" onClick={() => setMobileNav(true)} aria-label="Open navigation">
        <Menu />
      </Button>
      <h1 className="mr-2 hidden text-sm font-medium sm:block">{titleFor(path)}</h1>
      {path !== "/explore" && <GlobalSearch />}
      <div className="ml-auto flex items-center gap-1">
        <Button variant="ghost" size="sm" className="hidden gap-1.5 text-fg-subtle lg:inline-flex" onClick={() => setPalette(true)} title="Command palette">
          <Kbd>{isMac ? "⌘" : "Ctrl"}</Kbd> <Kbd>K</Kbd>
          <span className="sr-only">open command palette</span>
        </Button>
        <DemoPill />
        <HostSwitcher />
        <TimeRangePicker />
        <Tooltip content="AI copilot arrives in milestone 3">
          <span tabIndex={0} className="hidden sm:inline-flex">
            <Button variant="ghost" size="icon" disabled aria-label="AI copilot (coming in milestone 3)">
              <Sparkles />
            </Button>
          </span>
        </Tooltip>
        <Tooltip content={dark ? "Switch to light theme" : "Switch to dark theme"}>
          <Button variant="ghost" size="icon" onClick={cycleTheme} aria-label="Toggle theme">
            {dark ? <Sun /> : <Moon />}
          </Button>
        </Tooltip>
        <UserMenu />
      </div>
    </header>
  );
}

function UserMenu() {
  const status = useAuthStatus().data;
  const logout = useLogout();
  const navigate = useNavigate();
  const me = status?.user;
  if (!me || status?.mode === "none") return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button className="ml-1 rounded-full focus-visible:outline-2">
          <Avatar name={me.username} className="size-7 text-[11px] transition-shadow hover:ring-2 hover:ring-accent/40" />
          <span className="sr-only">Account: {me.username}</span>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-60">
        <div className="flex items-center gap-2.5 px-2 py-2">
          <Avatar name={me.username} />
          <div className="min-w-0">
            <div className="truncate text-sm font-medium">{me.username}</div>
            <div className="text-xs capitalize text-fg-subtle">{me.role}{me.via === "proxy" ? " · via proxy" : ""}</div>
          </div>
        </div>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={() => void navigate({ to: "/settings", search: { tab: "account" } })}>
          <Settings />
          Account settings
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => void navigate({ to: "/settings", search: { tab: "tokens" } })}>
          <KeyRound />
          API tokens
        </DropdownMenuItem>
        {me.role === "admin" && (
          <DropdownMenuItem onSelect={() => void navigate({ to: "/settings", search: { tab: "users" } })}>
            <Users />
            Users
          </DropdownMenuItem>
        )}
        {status?.mode === "local" && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => logout.mutate()}>
              <LogOut />
              Sign out
            </DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function GlobalSearch() {
  const navigate = useNavigate();
  const [value, setValue] = useState("");
  const ref = useRef<HTMLInputElement>(null);

  useEffect(() => {
    const focus = () => ref.current?.focus();
    window.addEventListener(FOCUS_SEARCH_EVENT, focus);
    return () => window.removeEventListener(FOCUS_SEARCH_EVENT, focus);
  }, []);

  return (
    <form
      role="search"
      className="relative hidden max-w-md flex-1 md:block"
      onSubmit={(e) => {
        e.preventDefault();
        void navigate({ to: "/explore", search: value.trim() ? { q: value.trim() } : {} });
        setValue("");
        ref.current?.blur();
      }}
    >
      <Search className="pointer-events-none absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-fg-subtle" />
      <input
        ref={ref}
        value={value}
        onChange={(e) => setValue(e.target.value)}
        placeholder='Search logs — level:error "timeout"'
        aria-label="Search logs"
        className="h-8 w-full rounded-md border border-border bg-surface-1 pl-8 pr-8 font-mono text-xs text-fg placeholder:font-sans placeholder:text-fg-subtle hover:border-border-strong focus:border-accent focus:outline-none focus:ring-2 focus:ring-ring/30"
      />
      <Kbd className="pointer-events-none absolute right-2 top-1/2 -translate-y-1/2">/</Kbd>
    </form>
  );
}

/** Shown while demo mode runs; lives in the fixed-height bar so it never shifts content. */
function DemoPill() {
  const info = useInfo();
  const setDemo = useSetDemo();
  const canEdit = useCanEdit();
  if (!info.data?.demo) return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="sm" className="gap-1.5 bg-accent-soft text-fg hover:bg-accent-soft hover:text-fg [&_svg]:text-accent" title="Demo mode options">
          <FlaskConical aria-hidden />
          <span className="hidden sm:inline">Demo</span>
          <span className="sr-only sm:hidden">Demo mode</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-72">
        <div className="px-2 py-1.5">
          <p className="text-sm font-medium">Demo mode is on</p>
          <p className="mt-0.5 text-xs text-fg-muted">Five simulated services. An incident (latency → errors → restart loop) runs every few minutes.</p>
        </div>
        <DropdownMenuSeparator />
        <DropdownMenuItem disabled={!canEdit} onSelect={() => setDemo.mutate(false)}>
          {canEdit ? "Stop demo mode" : "Only admins can stop demo mode"}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function HostSwitcher() {
  const containers = useLive((s) => s.containers);
  const host = useUI((s) => s.host);
  const setHost = useUI((s) => s.setHost);
  const hosts = useMemo(() => {
    const counts = new Map<string, number>();
    for (const c of containers ?? []) if (c.state !== "removed") counts.set(c.host || "local", (counts.get(c.host || "local") ?? 0) + 1);
    return [...counts.entries()].sort();
  }, [containers]);
  if (hosts.length === 0) return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="sm" className="hidden gap-1.5 sm:inline-flex" title="Filter by host">
          <Server />
          <span className="max-w-28 truncate">{host ?? "All hosts"}</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuLabel>Hosts</DropdownMenuLabel>
        <DropdownMenuItem onSelect={() => setHost(null)}>
          All hosts
          <span className="ml-auto tabular text-xs text-fg-subtle">{hosts.reduce((n, [, c]) => n + c, 0)}</span>
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        {hosts.map(([h, n]) => (
          <DropdownMenuItem key={h} onSelect={() => setHost(h)}>
            <Server />
            {h}
            <span className="ml-auto tabular text-xs text-fg-subtle">{n}</span>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
