import { useNavigate, useRouterState } from "@tanstack/react-router";
import { Menu, Moon, Search, Server, Sparkles, Sun } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Kbd } from "@/components/ui/kbd";
import { Tooltip } from "@/components/ui/tooltip";
import { useLive } from "@/lib/live";
import { cycleTheme, useIsDark } from "@/lib/theme";
import { FOCUS_SEARCH_EVENT, useUI } from "@/lib/ui-store";
import { isMac } from "@/lib/utils";
import { TimeRangePicker } from "./time-range-picker";

const TITLES: Record<string, string> = { "/": "Overview", "/logs": "Live logs", "/explore": "Explore" };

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
      <h1 className="mr-2 hidden text-sm font-medium sm:block">{TITLES[path] ?? "Koozle"}</h1>
      {path !== "/explore" && <GlobalSearch />}
      <div className="ml-auto flex items-center gap-1">
        <Button variant="ghost" size="sm" className="hidden gap-1.5 text-fg-subtle lg:inline-flex" onClick={() => setPalette(true)} aria-label="Open command palette">
          <Kbd>{isMac ? "⌘" : "Ctrl"}</Kbd>
          <Kbd>K</Kbd>
        </Button>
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
      </div>
    </header>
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
        <Button variant="ghost" size="sm" className="hidden gap-1.5 sm:inline-flex" aria-label="Filter by host">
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
