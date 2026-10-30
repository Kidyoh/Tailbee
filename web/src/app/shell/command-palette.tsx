import { useNavigate } from "@tanstack/react-router";
import { Command } from "cmdk";
import { Bell, BellPlus, Bookmark, KeyRound, LogOut, Settings, Clock, FlaskConical, Keyboard, LayoutDashboard, Moon, Puzzle, ScrollText, Search, Server, Siren, type LucideIcon } from "lucide-react";
import { useState, type ReactNode } from "react";
import { ContainerTag } from "@/components/log/container-tag";
import { containerStatus, StatusDot } from "@/components/log/status-dot";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { Kbd } from "@/components/ui/kbd";
import { useInfo, useSavedSearches, useSetDemo } from "@/lib/api/queries";
import { useAuthStatus, useCanEdit, useLogout } from "@/lib/auth";
import { activeContainers, useLive } from "@/lib/live";
import { cycleTheme } from "@/lib/theme";
import { PRESET_LABEL, PRESETS, useTimeRange } from "@/lib/time-range";
import { useUI } from "@/lib/ui-store";

function Item({ icon: Icon, children, onSelect, value, hint }: { icon?: LucideIcon; children: ReactNode; onSelect: () => void; value: string; hint?: ReactNode }) {
  return (
    <Command.Item
      value={value}
      onSelect={onSelect}
      className="flex h-9 cursor-default select-none items-center gap-2.5 rounded-md px-2.5 text-sm text-fg data-[selected=true]:bg-surface-2 [&_svg]:size-4 [&_svg]:text-fg-muted"
    >
      {Icon && <Icon />}
      <span className="flex min-w-0 flex-1 items-center gap-2">{children}</span>
      {hint && <span className="text-xs text-fg-subtle">{hint}</span>}
    </Command.Item>
  );
}

function Group({ heading, children }: { heading: string; children: ReactNode }) {
  return (
    <Command.Group heading={heading} className="px-1.5 pb-1 [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:pt-2 [&_[cmdk-group-heading]]:text-2xs [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-wider [&_[cmdk-group-heading]]:text-fg-subtle">
      {children}
    </Command.Group>
  );
}

export function CommandPalette() {
  const open = useUI((s) => s.paletteOpen);
  const setOpen = useUI((s) => s.setPalette);
  const setShortcuts = useUI((s) => s.setShortcuts);
  const navigate = useNavigate();
  const [search, setSearch] = useState("");
  const containers = activeContainers(useLive((s) => s.containers));
  const saved = useSavedSearches();
  const info = useInfo();
  const setDemo = useSetDemo();
  const setRange = useTimeRange((s) => s.setRange);
  const incidents = Object.values(useLive((s) => s.incidents));
  const authMode = useAuthStatus().data?.mode;
  const canEdit = useCanEdit();
  const logout = useLogout();

  const run = (fn: () => void) => {
    setOpen(false);
    setSearch("");
    fn();
  };

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogContent title="Command palette" hideTitle className="top-[14vh] max-w-xl overflow-hidden p-0">
        <Command label="Command palette" loop className="flex flex-col">
          <div className="flex items-center gap-2 border-b border-border px-3">
            <Search className="size-4 text-fg-subtle" />
            <Command.Input
              value={search}
              onValueChange={setSearch}
              placeholder="Search logs, jump to a container, run a command…"
              className="h-12 flex-1 bg-transparent text-sm text-fg placeholder:text-fg-subtle focus:outline-none"
            />
            <Kbd>Esc</Kbd>
          </div>
          <Command.List className="max-h-[min(60vh,420px)] overflow-y-auto py-1">
            <Command.Empty className="px-4 py-6 text-center text-sm text-fg-subtle">No results</Command.Empty>
            {search.trim() && (
              <Group heading="Search">
                <Item icon={Search} value={`search-logs ${search}`} onSelect={() => run(() => void navigate({ to: "/explore", search: { q: search.trim() } }))} hint="Enter">
                  Search logs for <span className="truncate font-mono text-xs text-accent">{search.trim()}</span>
                </Item>
              </Group>
            )}
            <Group heading="Navigate">
              <Item icon={LayoutDashboard} value="go overview" onSelect={() => run(() => void navigate({ to: "/" }))} hint="G O">
                Overview
              </Item>
              <Item icon={ScrollText} value="go live logs tail" onSelect={() => run(() => void navigate({ to: "/logs" }))} hint="G L">
                Live logs
              </Item>
              <Item icon={Search} value="go explore search" onSelect={() => run(() => void navigate({ to: "/explore" }))} hint="G E">
                Explore
              </Item>
              <Item icon={Puzzle} value="go patterns templates" onSelect={() => run(() => void navigate({ to: "/patterns" }))} hint="G P">
                Patterns
              </Item>
              <Item icon={Siren} value="go anomalies incidents" onSelect={() => run(() => void navigate({ to: "/anomalies" }))} hint="G A">
                Anomalies & incidents
              </Item>
              <Item icon={Server} value="go hosts agents fleet add host" onSelect={() => run(() => void navigate({ to: "/hosts" }))} hint="G H">
                Hosts
              </Item>
              <Item icon={Bell} value="go alerts rules channels" onSelect={() => run(() => void navigate({ to: "/alerts" }))} hint="G R">
                Alerts
              </Item>
            </Group>
            {incidents.length > 0 && (
              <Group heading="Ongoing incidents">
                {incidents.map((i) => (
                  <Item key={i.id} icon={Siren} value={`incident ${i.id} ${i.title}`} onSelect={() => run(() => void navigate({ to: "/incidents/$id", params: { id: String(i.id) } }))}>
                    <span className="truncate">{i.title}</span>
                  </Item>
                ))}
              </Group>
            )}
            {containers.length > 0 && (
              <Group heading="Tail container">
                {containers.slice(0, 50).map((c) => (
                  <Item key={c.sourceId} value={`tail ${c.name} ${c.project ?? ""} ${c.image}`} onSelect={() => run(() => void navigate({ to: "/logs", search: { c: c.name } }))}>
                    <StatusDot status={containerStatus(c)} />
                    <ContainerTag name={c.name} />
                    <span className="truncate text-xs text-fg-subtle">{c.image}</span>
                  </Item>
                ))}
              </Group>
            )}
            {(saved.data?.length ?? 0) > 0 && (
              <Group heading="Saved searches">
                {saved.data!.map((s) => (
                  <Item key={s.id} icon={Bookmark} value={`saved ${s.name} ${s.query}`} onSelect={() => run(() => void navigate({ to: "/explore", search: { q: s.query } }))}>
                    {s.name}
                    <span className="truncate font-mono text-xs text-fg-subtle">{s.query}</span>
                  </Item>
                ))}
              </Group>
            )}
            <Group heading="Time range">
              <Item icon={Clock} value="time live" onSelect={() => run(() => setRange({ kind: "live" }))}>
                Live
              </Item>
              {PRESETS.map((p) => (
                <Item key={p} icon={Clock} value={`time ${p} ${PRESET_LABEL[p]}`} onSelect={() => run(() => setRange({ kind: "relative", preset: p }))}>
                  {PRESET_LABEL[p]}
                </Item>
              ))}
            </Group>
            <Group heading="Actions">
              <Item icon={Moon} value="toggle theme dark light" onSelect={() => run(cycleTheme)}>
                Toggle theme
              </Item>
              <Item icon={BellPlus} value="new alert rule create" onSelect={() => run(() => void navigate({ to: "/alerts", search: { tab: "rules", newQuery: search.trim() || "level:>=error" } }))}>
                Create alert rule{search.trim() && <span className="truncate font-mono text-xs text-accent">{search.trim()}</span>}
              </Item>
              {canEdit && (
                <Item icon={FlaskConical} value="demo mode toggle" onSelect={() => run(() => setDemo.mutate(!info.data?.demo))}>
                  {info.data?.demo ? "Stop demo mode" : "Start demo mode"}
                </Item>
              )}
              {authMode !== "none" && (
                <>
                  <Item icon={Settings} value="settings account password sessions" onSelect={() => run(() => void navigate({ to: "/settings", search: { tab: "account" } }))}>
                    Account settings
                  </Item>
                  <Item icon={KeyRound} value="api tokens create token" onSelect={() => run(() => void navigate({ to: "/settings", search: { tab: "tokens" } }))}>
                    API tokens
                  </Item>
                </>
              )}
              {authMode === "local" && (
                <Item icon={LogOut} value="sign out log out logout" onSelect={() => run(() => logout.mutate())}>
                  Sign out
                </Item>
              )}
              <Item icon={Keyboard} value="keyboard shortcuts help" onSelect={() => run(() => setShortcuts(true))} hint="?">
                Keyboard shortcuts
              </Item>
            </Group>
          </Command.List>
        </Command>
      </DialogContent>
    </Dialog>
  );
}
