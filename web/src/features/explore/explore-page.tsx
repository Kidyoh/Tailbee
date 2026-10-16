import { useNavigate, useSearch as useRouteSearch } from "@tanstack/react-router";
import { AlertTriangle, BellPlus, Bookmark, BookmarkPlus, PanelLeft, Trash2 } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { TimeSeriesChart } from "@/components/charts/time-series";
import { levelTimeData } from "@/lib/intel";
import { escapeRegExp, type Highlight } from "@/components/log/message";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Tooltip } from "@/components/ui/tooltip";
import { useCompiledHighlights } from "@/features/logs/highlight-rules";
import { LogList } from "@/features/logs/log-list";
import { ApiError, type Entry } from "@/lib/api/client";
import { useCreateSavedSearch, useDeleteSavedSearch, useFields, useHistogram, useSavedSearches, useSearch } from "@/lib/api/queries";
import { useCanEdit, VIEWER_HINT } from "@/lib/auth";
import { formatNumber } from "@/lib/format";
import { useLive } from "@/lib/live";
import { addFilter, textTerms } from "@/lib/query-syntax";
import { rangeLabel, useResolvedRange, useTimeRange } from "@/lib/time-range";
import { FOCUS_SEARCH_EVENT, useUI, withHost } from "@/lib/ui-store";
import { cn } from "@/lib/utils";
import { FieldSidebar } from "./field-sidebar";
import { QueryBar, useQueryHistory, type QueryBarHandle } from "./query-bar";

export function ExplorePage() {
  const { q = "" } = useRouteSearch({ from: "/explore" });
  const navigate = useNavigate({ from: "/explore" });
  const [draft, setDraft] = useState(q);
  const [showFields, setShowFields] = useState(true);
  const bar = useRef<QueryBarHandle>(null);
  const pushHistory = useQueryHistory((s) => s.push);
  const containers = useLive((s) => s.containers) ?? [];
  const host = useUI((s) => s.host);
  const { from, to, range } = useResolvedRange();
  const setAbsolute = useTimeRange((s) => s.setAbsolute);
  const full = withHost(q, host);
  const canEdit = useCanEdit();

  useEffect(() => setDraft(q), [q]);
  useEffect(() => {
    const focus = () => bar.current?.focus();
    window.addEventListener(FOCUS_SEARCH_EVENT, focus);
    return () => window.removeEventListener(FOCUS_SEARCH_EVENT, focus);
  }, []);

  const results = useSearch({ q: full, from, to });
  const hist = useHistogram({ q: full, from, to, buckets: 100 });
  const sources = useHistogram({ q: full, from, to, buckets: 1, groupBy: "source" });
  const fields = useFields({ q: full, from, to });
  const saved = useSavedSearches();

  const submit = useCallback(
    (next: string) => {
      pushHistory(next);
      void navigate({ search: next.trim() ? { q: next.trim() } : {} });
    },
    [navigate, pushHistory],
  );

  const pick = (key: string, value: string, negate: boolean) => submit(addFilter(q, key, value, negate));

  // Results arrive newest-first; flattened across pages.
  const entries = useMemo<Entry[]>(() => results.data?.pages.flatMap((p) => p.entries ?? []) ?? [], [results.data]);
  const version = entries.length;
  const total = useMemo(() => (hist.data?.total ?? []).reduce((a, b) => a + b, 0), [hist.data]);
  const firstPage = results.data?.pages[0];
  const truncated = results.data?.pages.some((p) => p.truncated);

  const queryError = results.error instanceof ApiError ? results.error.queryError ?? null : null;
  const otherError = results.error && !queryError ? (results.error as Error).message : null;

  const ruleHighlights = useCompiledHighlights();
  const highlights = useMemo<Highlight[]>(() => {
    const terms = textTerms(q);
    const termHl: Highlight[] = terms.length
      ? [{ re: new RegExp(terms.map(escapeRegExp).join("|"), "gi"), className: "rounded-[2px] bg-warn-soft text-inherit ring-1 ring-warn/40" }]
      : [];
    return [...termHl, ...ruleHighlights];
  }, [q, ruleHighlights]);

  const loadMore = useCallback(() => {
    if (results.hasNextPage && !results.isFetchingNextPage) void results.fetchNextPage();
  }, [results]);

  return (
    <div className="flex h-full flex-col">
      <div className="flex flex-col gap-3 border-b border-border px-3 py-3 md:px-4">
        <div className="flex items-start gap-2">
          <Tooltip content={showFields ? "Hide fields" : "Show fields"}>
            <Button variant="ghost" size="icon" className="mt-1 hidden md:inline-flex" onClick={() => setShowFields((s) => !s)} aria-label="Toggle field sidebar" aria-pressed={showFields}>
              <PanelLeft />
            </Button>
          </Tooltip>
          <div className="min-w-0 flex-1">
            <QueryBar
              ref={bar}
              value={draft}
              onChange={setDraft}
              onSubmit={submit}
              containers={containers}
              fields={fields.data?.fields ?? []}
              saved={saved.data ?? []}
              error={queryError}
            />
          </div>
          <SavedSearchMenu current={q} onLoad={submit} />
          <SaveSearchButton query={q} />
          <Tooltip content={canEdit ? "Alert when this query matches too many (or too few) lines" : VIEWER_HINT}>
            <Button variant="ghost" className="mt-1 hidden lg:inline-flex" disabled={!canEdit} onClick={() => void navigate({ to: "/alerts", search: { tab: "rules", newQuery: q || "level:>=error" } })}>
              <BellPlus />
              Create alert
            </Button>
          </Tooltip>
        </div>
        <div className="h-[132px]">
          {hist.data ? (
            <TimeSeriesChart
              data={levelTimeData(hist.data)}
              mode="bar"
              height={132}
              onRangeSelect={setAbsolute}
              onBucketClick={(ts, step) => setAbsolute(ts, ts + step)}
              ariaLabel="Matching lines over time"
              tooltipExtra={() => (hist.data && hist.data.sampleRate > 1 ? <div className="text-fg-subtle">Estimated from a 1/{hist.data.sampleRate} sample</div> : null)}
            />
          ) : hist.isError ? (
            <div className="flex h-full items-center justify-center text-xs text-fg-subtle">No histogram for this query</div>
          ) : (
            <Skeleton className="h-full w-full" />
          )}
        </div>
      </div>

      <div className="flex min-h-0 flex-1">
        {showFields && (
          <div className="hidden w-64 shrink-0 border-r border-border md:flex md:flex-col xl:w-72">
            <FieldSidebar levels={hist.data} sources={sources.data} fields={fields.data?.fields ?? []} sampled={fields.data?.sampled ?? 0} loading={fields.isLoading} onPick={pick} />
          </div>
        )}
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex h-9 shrink-0 items-center gap-3 border-b border-border px-3 text-xs text-fg-muted md:px-4">
            {results.isLoading ? (
              <Skeleton className="h-3 w-48" />
            ) : (
              <>
                <span>
                  <span className="tabular font-medium text-fg">{formatNumber(total)}</span> matching lines · {rangeLabel(range)}
                </span>
                {firstPage && <span className="tabular text-fg-subtle">{firstPage.tookMs.toFixed(1)} ms</span>}
                {truncated && (
                  <Tooltip content="Regex queries scan up to 200k lines per page. Narrow the time range or add a keyword to search everything.">
                    <span className="flex items-center gap-1 text-warn">
                      <AlertTriangle className="size-3.5" /> partial scan
                    </span>
                  </Tooltip>
                )}
                <span className="ml-auto hidden text-fg-subtle sm:inline">Newest first · click a line for context</span>
              </>
            )}
          </div>
          {otherError ? (
            <div className="p-8 text-center text-sm text-error">{otherError}</div>
          ) : (
            <LogList
              entries={entries}
              version={version}
              showContainer
              highlights={highlights}
              mode="results"
              onReachEnd={loadMore}
              ariaLabel="Search results"
              className={cn(results.isFetching && !results.isFetchingNextPage && "opacity-70 transition-opacity")}
              empty={
                !results.isLoading && (
                  <div className="flex flex-col items-center gap-2 px-6 py-16 text-center">
                    <p className="text-sm text-fg-muted">{queryError ? "Fix the query to see results" : "No lines match in this range"}</p>
                    {!queryError && (
                      <p className="max-w-md text-xs text-fg-subtle">
                        Try a wider time range, remove a filter, or use a prefix like <code className="font-mono">time*</code>. Field filters such as{" "}
                        <code className="font-mono">status:&gt;=500</code> work on JSON and logfmt lines.
                      </p>
                    )}
                  </div>
                )
              }
              footer={
                results.isFetchingNextPage ? (
                  <div className="px-4 py-3 text-center text-xs text-fg-subtle">Loading more…</div>
                ) : !results.hasNextPage && entries.length > 0 ? (
                  <div className="px-4 py-3 text-center text-xs text-fg-subtle">End of results</div>
                ) : null
              }
            />
          )}
        </div>
      </div>
    </div>
  );
}

function SaveSearchButton({ query }: { query: string }) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const create = useCreateSavedSearch();
  return (
    <>
      <Tooltip content="Save search">
        <Button variant="ghost" size="icon" className="mt-1" onClick={() => setOpen(true)} disabled={!query} aria-label="Save search">
          <BookmarkPlus />
        </Button>
      </Tooltip>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent title="Save search" description="Saved searches appear in the query bar history and the command palette.">
          <form
            className="flex flex-col gap-3 px-5 pb-5 pt-4"
            onSubmit={(e) => {
              e.preventDefault();
              if (!name.trim()) return;
              create.mutate(
                { name: name.trim(), query },
                {
                  onSuccess: () => {
                    setOpen(false);
                    setName("");
                  },
                },
              );
            }}
          >
            <Input autoFocus value={name} onChange={(e) => setName(e.target.value)} placeholder="Name, e.g. API 5xx" aria-label="Search name" />
            <code className="rounded-md bg-surface-2 px-2.5 py-2 font-mono text-xs text-fg-muted">{query}</code>
            {create.error && <p className="text-xs text-error">{create.error.message}</p>}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" variant="primary" disabled={!name.trim() || create.isPending}>
                Save
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}

function SavedSearchMenu({ current, onLoad }: { current: string; onLoad: (q: string) => void }) {
  const saved = useSavedSearches();
  const del = useDeleteSavedSearch();
  const items = saved.data ?? [];
  return (
    <DropdownMenu>
      <Tooltip content="Saved searches">
        <DropdownMenuTrigger asChild>
          <Button variant="ghost" size="icon" className="mt-1" aria-label="Saved searches">
            <Bookmark className={cn(items.some((s) => s.query === current) && "fill-accent text-accent")} />
          </Button>
        </DropdownMenuTrigger>
      </Tooltip>
      <DropdownMenuContent align="end" className="w-80">
        <DropdownMenuLabel>Saved searches</DropdownMenuLabel>
        {items.length === 0 && <p className="px-2 pb-2 text-xs text-fg-subtle">Nothing saved yet. Run a query and press the bookmark-plus button.</p>}
        {items.map((s) => (
          <DropdownMenuItem key={s.id} onSelect={() => onLoad(s.query)} className="group h-auto py-1.5">
            <div className="min-w-0 flex-1">
              <div className="truncate">{s.name}</div>
              <div className="truncate font-mono text-2xs text-fg-subtle">{s.query}</div>
            </div>
            <button
              onClick={(e) => {
                e.stopPropagation();
                e.preventDefault();
                del.mutate(s.id);
              }}
              aria-label={`Delete ${s.name}`}
              className="rounded-sm p-1 opacity-0 hover:text-error group-hover:opacity-100"
            >
              <Trash2 className="size-3.5" />
            </button>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
