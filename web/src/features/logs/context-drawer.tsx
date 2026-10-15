import * as D from "@radix-ui/react-dialog";
import { useNavigate } from "@tanstack/react-router";
import { Check, Copy, ExternalLink, Sparkles, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { ContainerTag } from "@/components/log/container-tag";
import { JsonTree, looksLikeJson } from "@/components/log/json-tree";
import { LevelBadge } from "@/components/log/level";
import { Message } from "@/components/log/message";
import { RelativeTime } from "@/components/log/relative-time";
import { Button } from "@/components/ui/button";
import { Segmented } from "@/components/ui/segmented";
import { Skeleton } from "@/components/ui/skeleton";
import { Tooltip } from "@/components/ui/tooltip";
import { stripAnsi } from "@/lib/ansi";
import type { Entry } from "@/lib/api/client";
import { useLogContext } from "@/lib/api/queries";
import { formatClock, formatExact } from "@/lib/format";
import { addFilter } from "@/lib/query-syntax";
import { useTimeRange } from "@/lib/time-range";
import { useUI } from "@/lib/ui-store";
import { cn } from "@/lib/utils";

function ContextLine({ e, anchor, showContainer }: { e: Entry; anchor?: boolean; showContainer: boolean }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (anchor) ref.current?.scrollIntoView({ block: "center" });
  }, [anchor]);
  return (
    <div
      ref={ref}
      className={cn(
        "flex items-start gap-2 border-l-2 border-transparent px-3 py-0.5 font-mono text-xs leading-5",
        anchor && "border-l-accent bg-accent-soft",
      )}
    >
      <span className="w-[92px] shrink-0 tabular text-fg-subtle" title={formatExact(new Date(e.ts))}>
        {formatClock(new Date(e.ts))}
      </span>
      {showContainer && <ContainerTag name={e.container} className="w-24 shrink-0 font-sans" />}
      <LevelBadge level={e.level} className="mt-0.5" />
      <span className="min-w-0 flex-1 whitespace-pre-wrap break-all text-fg/90">
        <Message text={e.message} />
      </span>
    </div>
  );
}

function CopyButton({ text }: { text: string }) {
  const [done, setDone] = useState(false);
  return (
    <Button
      variant="ghost"
      size="sm"
      onClick={() => {
        void navigator.clipboard?.writeText(text).then(() => {
          setDone(true);
          setTimeout(() => setDone(false), 1200);
        });
      }}
    >
      {done ? <Check /> : <Copy />}
      {done ? "Copied" : "Copy line"}
    </Button>
  );
}

/** Slide-over showing one entry, its fields and surrounding lines across containers. */
export function LogContextDrawer() {
  const id = useUI((s) => s.contextEntryId);
  const close = useUI((s) => s.openContext);
  const [scope, setScope] = useState<"all" | "container">("all");
  const ctx = useLogContext(id, scope);
  const navigate = useNavigate();
  const setAbsolute = useTimeRange((s) => s.setAbsolute);
  const anchor = ctx.data?.anchor;

  const explore = (q: string) => {
    close(null);
    void navigate({ to: "/explore", search: { q } });
  };

  const openAround = () => {
    if (!anchor) return;
    const t = new Date(anchor.ts).getTime();
    setAbsolute(t - 5 * 60_000, t + 5 * 60_000);
    explore(`container:${anchor.container}`);
  };

  return (
    <D.Root open={id !== null} onOpenChange={(o) => !o && close(null)}>
      <D.Portal>
        <D.Overlay className="fixed inset-0 z-40 bg-black/25 animate-fade-in" />
        <D.Content
          aria-describedby={undefined}
          className="fixed inset-y-0 right-0 z-50 flex w-full max-w-[760px] flex-col border-l border-border bg-surface-1 shadow-pop animate-fade-in focus:outline-none"
        >
          <header className="flex items-center gap-3 border-b border-border px-4 py-3">
            <D.Title className="sr-only">Log line details</D.Title>
            {anchor ? (
              <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-1">
                <LevelBadge level={anchor.level} />
                <ContainerTag name={anchor.container} className="text-sm" />
                <span className="tabular text-sm text-fg-muted">{formatExact(new Date(anchor.ts))}</span>
                <RelativeTime date={anchor.ts} className="text-xs text-fg-subtle" />
                <span className="rounded-sm bg-surface-2 px-1.5 text-2xs text-fg-subtle">{anchor.stream}</span>
              </div>
            ) : (
              <Skeleton className="h-5 w-72" />
            )}
            <D.Close className="ml-auto rounded-md p-1.5 text-fg-subtle hover:bg-surface-2 hover:text-fg" aria-label="Close">
              <X className="size-4" />
            </D.Close>
          </header>

          {ctx.isError && <p className="px-4 py-6 text-sm text-fg-muted">This line could not be loaded. It may have been removed by retention.</p>}

          {anchor && (
            <div className="max-h-[42vh] shrink-0 overflow-y-auto border-b border-border px-4 py-3">
              {looksLikeJson(anchor.message) ? (
                <JsonTree text={anchor.message} onPick={(k, v) => explore(addFilter(`container:${anchor.container}`, k, v))} />
              ) : (
                <pre className="whitespace-pre-wrap break-all font-mono text-xs leading-5">
                  <Message text={anchor.message} />
                </pre>
              )}
              {!looksLikeJson(anchor.message) && anchor.fields && Object.keys(anchor.fields).length > 0 && (
                <dl className="mt-3 grid grid-cols-[max-content_1fr] gap-x-4 gap-y-0.5 font-mono text-xs">
                  {Object.entries(anchor.fields).map(([k, v]) => (
                    <div key={k} className="contents">
                      <dt className="text-fg-subtle">{k}</dt>
                      <dd>
                        <button className="break-all text-left text-fg-muted hover:text-fg hover:underline" onClick={() => explore(addFilter(`container:${anchor.container}`, k, v))}>
                          {v}
                        </button>
                      </dd>
                    </div>
                  ))}
                </dl>
              )}
              <div className="mt-3 flex flex-wrap items-center gap-1.5">
                {anchor.requestId && (
                  <Button variant="outline" size="sm" onClick={() => explore(`request_id:${anchor.requestId}`)} title="Every line carrying this request ID, across containers">
                    <span className="text-fg-subtle">request</span>
                    <span className="font-mono">{anchor.requestId}</span>
                  </Button>
                )}
                <Button variant="ghost" size="sm" onClick={openAround}>
                  <ExternalLink />
                  Open in Explore
                </Button>
                <CopyButton text={stripAnsi(anchor.message)} />
                <Tooltip content="The AI copilot arrives in milestone 3">
                  <span tabIndex={0}>
                    <Button variant="ghost" size="sm" disabled>
                      <Sparkles />
                      Ask AI about this
                    </Button>
                  </span>
                </Tooltip>
              </div>
            </div>
          )}

          <div className="flex items-center gap-2 px-4 py-2">
            <span className="text-xs font-medium text-fg-muted">Surrounding lines</span>
            <Segmented
              label="Context scope"
              className="ml-auto h-7"
              value={scope}
              onChange={setScope}
              options={[
                { value: "all", label: "All containers" },
                { value: "container", label: "This container" },
              ]}
            />
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto pb-4">
            {ctx.isLoading &&
              Array.from({ length: 14 }, (_, i) => (
                <div key={i} className="flex gap-2 px-3 py-1">
                  <Skeleton className="h-4 w-20" />
                  <Skeleton className="h-4" style={{ width: `${40 + ((i * 23) % 50)}%` }} />
                </div>
              ))}
            {ctx.data && (
              <>
                {(ctx.data.before ?? []).map((e) => (
                  <ContextLine key={e.id} e={e} showContainer={scope === "all"} />
                ))}
                <ContextLine e={ctx.data.anchor} anchor showContainer={scope === "all"} />
                {(ctx.data.after ?? []).map((e) => (
                  <ContextLine key={e.id} e={e} showContainer={scope === "all"} />
                ))}
              </>
            )}
          </div>
        </D.Content>
      </D.Portal>
    </D.Root>
  );
}
