import { useNavigate, useSearch } from "@tanstack/react-router";
import { Columns2, Download, Eraser, Highlighter, ListFilter, Pause, Play, Plus, Rows3, Trash2 } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ContainerTag } from "@/components/log/container-tag";
import { LEVEL_VAR } from "@/components/log/level";
import { containerStatus, StatusDot } from "@/components/log/status-dot";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuCheckboxItem, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Kbd } from "@/components/ui/kbd";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Segmented } from "@/components/ui/segmented";
import { Tooltip } from "@/components/ui/tooltip";
import { EmptyState } from "@/features/overview/empty-state";
import { stripAnsi } from "@/lib/ansi";
import type { Entry } from "@/lib/api/client";
import { formatCompact, formatExact, formatRate } from "@/lib/format";
import { activeContainers, useLive } from "@/lib/live";
import { useUI, withHost } from "@/lib/ui-store";
import { cn, isTypingTarget } from "@/lib/utils";
import { compileRule, RULE_HUES, useCompiledHighlights, useHighlightRules } from "./highlight-rules";
import { LogList, type LogListHandle } from "./log-list";
import { MiniHistogram } from "./mini-histogram";
import { useLogStream } from "./use-log-stream";

const LEVEL_CHOICES = ["error", "warn", "info", "debug"] as const;
const MAX_PANES = 4;
const JUMP_EVENT = "tailbee:jump-live";

function buildQuery(containers: string[], levels: Set<string>, filter: string, host: string | null): string {
  const parts: string[] = [];
  if (containers.length) parts.push(`container:${containers.join(",")}`);
  if (levels.size && levels.size < LEVEL_CHOICES.length) {
    const ls = [...levels];
    if (levels.has("error")) ls.push("fatal");
    if (levels.has("debug")) ls.push("trace");
    if (levels.has("info")) ls.push("unknown");
    parts.push(`level:${ls.join(",")}`);
  }
  if (filter.trim()) parts.push(filter.trim());
  return withHost(parts.join(" "), host);
}

function download(entries: Entry[], name: string) {
  const text = entries.map((e) => `${e.ts} ${e.container} ${e.level.toUpperCase()} ${stripAnsi(e.message)}`).join("\n");
  const url = URL.createObjectURL(new Blob([text + "\n"], { type: "text/plain" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = `${name}-${new Date().toISOString().replace(/[:.]/g, "-")}.log`;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function LiveLogsPage() {
  const search = useSearch({ from: "/logs" });
  const navigate = useNavigate({ from: "/logs" });
  const all = useLive((s) => s.containers);
  const containers = useMemo(() => activeContainers(all), [all]);
  const host = useUI((s) => s.host);
  const selected = useMemo(() => (search.c ? search.c.split(",").filter(Boolean) : []), [search.c]);
  const [levels, setLevels] = useState<Set<string>>(() => new Set(LEVEL_CHOICES));
  const [filterDraft, setFilterDraft] = useState(search.q ?? "");
  const [paused, setPaused] = useState(false);
  const split = !!search.split && selected.length > 1;
  const highlights = useCompiledHighlights();
  const panesRef = useRef(new Map<string, () => Entry[]>());

  useEffect(() => setFilterDraft(search.q ?? ""), [search.q]);

  const setSelected = (names: string[]) =>
    void navigate({ search: (s) => ({ ...s, c: names.length ? names.join(",") : undefined, split: names.length > 1 ? s.split : undefined }), replace: true });

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (isTypingTarget(e.target) || e.metaKey || e.ctrlKey || document.querySelector("[role=dialog]")) return;
      if (e.key === " ") {
        e.preventDefault();
        setPaused((p) => !p);
      } else if (e.key === "End") {
        e.preventDefault();
        window.dispatchEvent(new Event(JUMP_EVENT));
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  if (all !== null && containers.length === 0) {
    return (
      <div className="p-4 md:p-6">
        <EmptyState />
      </div>
    );
  }

  const panes = split ? selected.slice(0, MAX_PANES).map((c) => [c]) : [selected];
  const registerPane = (key: string, get: (() => Entry[]) | null) => {
    if (get) panesRef.current.set(key, get);
    else panesRef.current.delete(key);
  };

  return (
    <div className="flex h-full flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b border-border px-3 py-2 md:px-4">
        <ContainerPicker containers={containers.map((c) => c.name)} selected={selected} onChange={setSelected} />
        <div role="group" aria-label="Levels" className="flex h-8 items-center gap-0.5 rounded-md border border-border bg-surface-2 p-0.5">
          {LEVEL_CHOICES.map((l) => {
            const on = levels.has(l);
            return (
              <button
                key={l}
                aria-pressed={on}
                onClick={() =>
                  setLevels((s) => {
                    const n = new Set(s);
                    if (n.has(l) && n.size > 1) n.delete(l);
                    else n.add(l);
                    return n;
                  })
                }
                className={cn("flex h-full items-center gap-1.5 rounded-[5px] px-2 text-xs capitalize transition-colors", on ? "bg-surface-1 text-fg shadow-sm dark:bg-surface-3" : "text-fg-subtle hover:text-fg-muted")}
              >
                <span className="size-1.5 rounded-full" style={{ background: on ? LEVEL_VAR[l] : "var(--border-strong)" }} />
                {l}
              </button>
            );
          })}
        </div>
        <form
          className="relative min-w-48 flex-1"
          onSubmit={(e) => {
            e.preventDefault();
            void navigate({ search: (s) => ({ ...s, q: filterDraft.trim() || undefined }), replace: true });
          }}
        >
          <ListFilter className="pointer-events-none absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-fg-subtle" />
          <Input
            value={filterDraft}
            onChange={(e) => setFilterDraft(e.target.value)}
            onBlur={() => filterDraft !== (search.q ?? "") && void navigate({ search: (s) => ({ ...s, q: filterDraft.trim() || undefined }), replace: true })}
            placeholder='Filter — "timeout" -healthz status:>=500'
            aria-label="Filter live logs"
            className="pl-8 font-mono text-xs placeholder:font-sans"
          />
        </form>
        <div className="flex items-center gap-1">
          {selected.length > 1 && (
            <Segmented
              label="Layout"
              value={split ? "split" : "merged"}
              onChange={(v) => void navigate({ search: (s) => ({ ...s, split: v === "split" ? true : undefined }), replace: true })}
              options={[
                { value: "merged", label: <Rows3 />, title: "Merged" },
                { value: "split", label: <Columns2 />, title: `Side by side (up to ${MAX_PANES})` },
              ]}
            />
          )}
          <HighlightRulesButton />
          <Tooltip content={<span className="flex items-center gap-1.5">{paused ? "Resume" : "Pause"} <Kbd>Space</Kbd></span>}>
            <Button variant={paused ? "primary" : "outline"} size="icon" onClick={() => setPaused((p) => !p)} aria-label={paused ? "Resume" : "Pause"}>
              {paused ? <Play /> : <Pause />}
            </Button>
          </Tooltip>
          <Tooltip content="Download visible lines">
            <Button
              variant="ghost"
              size="icon"
              aria-label="Download"
              onClick={() => {
                const merged = [...panesRef.current.values()].flatMap((g) => g());
                merged.sort((a, b) => a.ts.localeCompare(b.ts));
                download(merged, selected.length === 1 ? selected[0]! : "tailbee");
              }}
            >
              <Download />
            </Button>
          </Tooltip>
        </div>
      </div>

      <div className={cn("grid min-h-0 flex-1", split && (panes.length === 2 ? "md:grid-cols-2" : panes.length === 3 ? "md:grid-cols-3" : "md:grid-cols-2 md:grid-rows-2"))}>
        {panes.map((names) => {
          const key = names.join(",") || "all";
          return (
            <Pane
              key={key}
              paneKey={key}
              names={names}
              query={buildQuery(names, levels, search.q ?? "", host)}
              paused={paused}
              highlights={highlights}
              showContainer={names.length !== 1}
              register={registerPane}
              bordered={split}
            />
          );
        })}
      </div>
    </div>
  );
}

function Pane({
  paneKey,
  names,
  query,
  paused,
  highlights,
  showContainer,
  register,
  bordered,
}: {
  paneKey: string;
  names: string[];
  query: string;
  paused: boolean;
  highlights: ReturnType<typeof useCompiledHighlights>;
  showContainer: boolean;
  register: (key: string, get: (() => Entry[]) | null) => void;
  bordered: boolean;
}) {
  const [following, setFollowing] = useState(true);
  const stream = useLogStream(query, { paused, following });
  const list = useRef<LogListHandle>(null);
  const all = useLive((s) => s.containers);
  const perSource = useLive((s) => s.perSource);
  const single = names.length === 1 ? all?.find((c) => c.name === names[0]) : undefined;
  const entriesRef = useRef(stream.entries);
  entriesRef.current = stream.entries;

  useEffect(() => {
    register(paneKey, () => entriesRef.current);
    return () => register(paneKey, null);
  }, [paneKey, register]);

  useEffect(() => {
    const jump = () => list.current?.scrollToEnd();
    window.addEventListener(JUMP_EVENT, jump);
    return () => window.removeEventListener(JUMP_EVENT, jump);
  }, []);

  const markSeen = stream.markSeen;
  const onFollowChange = useCallback(
    (f: boolean) => {
      setFollowing(f);
      if (f) markSeen();
    },
    [markSeen],
  );

  const last = stream.entries[stream.entries.length - 1];

  return (
    <section className={cn("flex min-h-0 min-w-0 flex-col", bordered && "border-b border-border md:border-r")} aria-label={names.length ? `Logs: ${names.join(", ")}` : "All logs"}>
      <div className="flex items-center gap-3 border-b border-border px-3 pt-1.5 md:px-4">
        <div className="flex min-w-0 shrink-0 items-center gap-2 py-1 text-xs">
          {single ? (
            <>
              <StatusDot status={containerStatus(single)} pulse={single.state === "restarting"} />
              <ContainerTag name={single.name} className="text-sm" />
              <span className="hidden truncate text-fg-subtle xl:inline">{single.image}</span>
              <span className="tabular text-fg-subtle">{formatRate(perSource[String(single.sourceId)] ?? 0)}/s</span>
            </>
          ) : (
            <span className="font-medium text-fg-muted">{names.length ? `${names.length} containers` : "All containers"}</span>
          )}
        </div>
        <div className="min-w-0 flex-1">
          <MiniHistogram entries={stream.entries} paused={paused} />
        </div>
      </div>
      <LogList
        ref={list}
        ariaLabel="Live log stream"
        entries={stream.entries}
        version={stream.version}
        showContainer={showContainer}
        highlights={highlights}
        mode="tail"
        freshAfter={stream.freshAfter}
        onFollowChange={onFollowChange}
        newCount={stream.unseen}
        className="bg-bg"
        empty={
          <div className="flex h-full flex-col items-center justify-center gap-1 p-8 text-center">
            <span className="size-2 rounded-full bg-success text-success animate-pulse-dot" />
            <p className="mt-2 text-sm text-fg-muted">Waiting for log lines…</p>
            <p className="max-w-sm font-mono text-xs text-fg-subtle">{query || "all containers"}</p>
          </div>
        }
      />
      <footer className="flex h-7 shrink-0 items-center gap-3 border-t border-border px-3 text-2xs text-fg-subtle md:px-4">
        <span className="flex items-center gap-1.5">
          <span
            className={cn(
              "size-1.5 rounded-full",
              paused ? "bg-warn" : stream.status === "open" ? "bg-success" : "bg-fg-subtle animate-pulse-dot",
            )}
          />
          {paused ? `Paused${stream.pending ? ` · ${formatCompact(stream.pending)} buffered` : ""}` : stream.status === "open" ? "Live" : "Connecting…"}
        </span>
        <span className="tabular">{formatCompact(stream.entries.length)} lines</span>
        {stream.dropped > 0 && (
          <Tooltip content="This browser fell behind; the server skipped these lines for the live view. They are still stored and searchable.">
            <span className="tabular text-warn">{formatCompact(stream.dropped)} skipped</span>
          </Tooltip>
        )}
        {last && <span className="ml-auto hidden tabular sm:inline">last line {formatExact(new Date(last.ts))}</span>}
        <button onClick={stream.clear} className="flex items-center gap-1 hover:text-fg" aria-label="Clear view">
          <Eraser className="size-3" />
          Clear
        </button>
      </footer>
    </section>
  );
}

function ContainerPicker({ containers, selected, onChange }: { containers: string[]; selected: string[]; onChange: (names: string[]) => void }) {
  const [filter, setFilter] = useState("");
  const shown = containers.filter((c) => c.toLowerCase().includes(filter.toLowerCase()));
  const label =
    selected.length === 0 ? "All containers" : selected.length === 1 ? selected[0]! : `${selected.length} containers`;
  return (
    <DropdownMenu onOpenChange={(o) => !o && setFilter("")}>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" className="max-w-60 justify-start gap-2" aria-label="Choose containers">
          {selected.length === 1 ? <ContainerTag name={selected[0]!} /> : <span className="truncate">{label}</span>}
          {selected.length > 1 && (
            <span className="flex -space-x-0.5">
              {selected.slice(0, 4).map((n) => (
                <ContainerTag key={n} name={n} dotOnly />
              ))}
            </span>
          )}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent className="w-64">
        <div className="p-1">
          <Input autoFocus value={filter} onChange={(e) => setFilter(e.target.value)} onKeyDown={(e) => e.stopPropagation()} placeholder="Find container…" className="h-7 text-xs" />
        </div>
        <DropdownMenuItem onSelect={() => onChange([])}>
          All containers
          {selected.length === 0 && <span className="ml-auto text-xs text-accent">●</span>}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuLabel>Select up to {MAX_PANES} to split</DropdownMenuLabel>
        <div className="max-h-72 overflow-y-auto">
          {shown.map((name) => (
            <DropdownMenuCheckboxItem
              key={name}
              checked={selected.includes(name)}
              onSelect={(e) => e.preventDefault()}
              onCheckedChange={(on) => onChange(on ? [...selected, name] : selected.filter((s) => s !== name))}
            >
              <ContainerTag name={name} />
            </DropdownMenuCheckboxItem>
          ))}
        </div>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function HighlightRulesButton() {
  const { rules, add, remove, toggle } = useHighlightRules();
  const [pattern, setPattern] = useState("");
  const [hue, setHue] = useState(RULE_HUES[0]!);
  const valid = pattern.length > 0 && compileRule(pattern) !== null;
  const active = rules.filter((r) => r.enabled).length;
  return (
    <Popover>
      <Tooltip content="Highlight rules">
        <PopoverTrigger asChild>
          <Button variant="ghost" size="icon" aria-label="Highlight rules" className="relative">
            <Highlighter />
            {active > 0 && <span className="absolute right-1 top-1 size-1.5 rounded-full bg-accent" />}
          </Button>
        </PopoverTrigger>
      </Tooltip>
      <PopoverContent align="end" className="w-80">
        <h3 className="text-sm font-medium">Highlight rules</h3>
        <p className="mb-3 text-xs text-fg-subtle">Color every match of a regex in the stream. Saved in this browser.</p>
        <ul className="mb-3 flex flex-col gap-1">
          {rules.length === 0 && <li className="text-xs text-fg-subtle">No rules yet — try <code className="font-mono">timeout|refused</code>.</li>}
          {rules.map((r) => (
            <li key={r.id} className="flex items-center gap-2">
              <input type="checkbox" checked={r.enabled} onChange={() => toggle(r.id)} aria-label={`Enable ${r.pattern}`} className="accent-[var(--accent)]" />
              <span className="size-3 rounded-sm" style={{ background: `oklch(0.72 0.16 ${r.hue})` }} />
              <code className="min-w-0 flex-1 truncate font-mono text-xs">{r.pattern}</code>
              <button onClick={() => remove(r.id)} aria-label={`Remove ${r.pattern}`} className="rounded-sm p-0.5 text-fg-subtle hover:text-error">
                <Trash2 className="size-3.5" />
              </button>
            </li>
          ))}
        </ul>
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (!valid) return;
            add(pattern, hue);
            setPattern("");
          }}
        >
          <Input value={pattern} onChange={(e) => setPattern(e.target.value)} placeholder="regex, e.g. user_id=\d+" className={cn("font-mono text-xs", pattern && !valid && "border-error")} aria-label="New highlight pattern" />
          <div className="flex items-center gap-1.5">
            {RULE_HUES.map((h) => (
              <button
                type="button"
                key={h}
                onClick={() => setHue(h)}
                aria-label={`Color ${h}`}
                className={cn("size-5 rounded-full border-2", hue === h ? "border-fg" : "border-transparent")}
                style={{ background: `oklch(0.72 0.16 ${h})` }}
              />
            ))}
            <Button type="submit" size="sm" variant="primary" className="ml-auto" disabled={!valid}>
              <Plus />
              Add
            </Button>
          </div>
        </form>
      </PopoverContent>
    </Popover>
  );
}
