import { useEffect, useMemo, useState } from "react";
import { TimeSeriesChart } from "@/components/charts/time-series";
import { SeverityBadge } from "@/components/intel/severity";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Segmented } from "@/components/ui/segmented";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { ApiError, type AlertRule, type RuleInput } from "@/lib/api/client";
import { useChannels, useIncidents, useRulePreview, useSaveRule } from "@/lib/api/queries";
import { formatDuration, formatExact, formatNumber } from "@/lib/format";
import { SEVERITIES, severityRank, type Severity } from "@/lib/intel";
import { toast } from "@/lib/toast";
import { cn } from "@/lib/utils";

type Comparator = ">" | ">=" | "<" | "<=";

const WINDOWS = [
  { value: "60", label: "1m" },
  { value: "300", label: "5m" },
  { value: "900", label: "15m" },
  { value: "3600", label: "1h" },
];
const COOLDOWNS = [
  { value: "300", label: "5m" },
  { value: "900", label: "15m" },
  { value: "3600", label: "1h" },
  { value: "14400", label: "4h" },
];

export interface RuleDraft {
  id?: number;
  name: string;
  kind: "query" | "anomaly";
  query: string;
  comparator: Comparator;
  threshold: number;
  windowSec: number;
  severity: Severity;
  minSeverity: Severity;
  channelIds: number[];
  cooldownSec: number;
  quietStart: string;
  quietEnd: string;
  enabled: boolean;
}

export function draftFromRule(r: AlertRule): RuleDraft {
  return {
    id: r.id,
    name: r.name,
    kind: r.kind,
    query: r.query,
    comparator: r.comparator,
    threshold: r.threshold,
    windowSec: r.windowSec || 300,
    severity: (r.severity || "medium") as Severity,
    minSeverity: (r.minSeverity || "high") as Severity,
    channelIds: r.channelIds ?? [],
    cooldownSec: r.cooldownSec || 900,
    quietStart: r.quietStart,
    quietEnd: r.quietEnd,
    enabled: r.enabled,
  };
}

export function newDraft(kind: "query" | "anomaly", query = ""): RuleDraft {
  return {
    name: kind === "anomaly" ? "Incidents" : query ? `Too many: ${query}`.slice(0, 80) : "",
    kind,
    query: query || "level:>=error",
    comparator: ">",
    threshold: 50,
    windowSec: 300,
    severity: "medium",
    minSeverity: "high",
    channelIds: [],
    cooldownSec: 900,
    quietStart: "",
    quietEnd: "",
    enabled: true,
  };
}

function toInput(d: RuleDraft): RuleInput {
  return {
    name: d.name.trim() || "Untitled rule",
    kind: d.kind,
    ...(d.kind === "query" ? { query: d.query, comparator: d.comparator, threshold: d.threshold, windowSec: d.windowSec } : { minSeverity: d.minSeverity }),
    severity: d.severity,
    channelIds: d.channelIds,
    cooldownSec: d.cooldownSec,
    ...(d.quietStart && d.quietEnd ? { quietStart: d.quietStart, quietEnd: d.quietEnd, quietTz: Intl.DateTimeFormat().resolvedOptions().timeZone } : {}),
    enabled: d.enabled,
  };
}

function useDebounced<T>(value: T, ms: number): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const id = setTimeout(() => setV(value), ms);
    return () => clearTimeout(id);
  }, [value, ms]);
  return v;
}

function Field({ label, hint, children, className }: { label: string; hint?: string; children: React.ReactNode; className?: string }) {
  return (
    <div role="group" aria-label={label} className={cn("flex flex-col items-start gap-1.5", className)}>
      <span className="text-xs font-medium text-fg-muted">
        {label}
        {hint && <span className="ml-1.5 font-normal text-fg-subtle">{hint}</span>}
      </span>
      {children}
    </div>
  );
}

/** Rule editor with a live replay of the last seven days against the draft. */
export function RuleBuilder({ initial, onClose }: { initial: RuleDraft; onClose: () => void }) {
  const [d, setD] = useState(initial);
  const set = (patch: Partial<RuleDraft>) => setD((s) => ({ ...s, ...patch }));
  const channels = useChannels();
  const save = useSaveRule();
  const [error, setError] = useState<string | null>(null);

  const debounced = useDebounced(d, 400);
  const previewBody = useMemo(() => (debounced.kind === "query" && debounced.query.trim() ? toInput(debounced) : null), [debounced]);
  const preview = useRulePreview(previewBody);
  const [now] = useState(() => Date.now());
  const incidents = useIncidents({ from: now - 7 * 86400_000, to: now }, "", 0);
  const matching = useMemo(
    () => (incidents.data ?? []).filter((i) => i.title && severityRank(i.severity) >= severityRank(d.minSeverity)),
    [incidents.data, d.minSeverity],
  );

  // The replay covers seven days; crop leading empty buckets so a young install still gets a readable chart.
  const chart = useMemo(() => {
    const p = preview.data;
    if (!p) return undefined;
    const counts = p.counts ?? [];
    const first = counts.findIndex((c) => c > 0);
    const start = first < 0 ? Math.max(0, counts.length - 60) : Math.max(0, first - 3);
    return {
      from: new Date(p.from).getTime() + start * p.stepMs,
      stepMs: p.stepMs,
      series: [{ key: "count", label: `lines per ${formatDuration(p.stepMs)}`, color: "var(--accent)", values: counts.slice(start) }],
    };
  }, [preview.data]);
  const spanLabel = chart ? (Date.now() - chart.from > 6 * 86400_000 ? "Last 7 days" : `Last ${formatDuration(Date.now() - chart.from)} (all history)`) : "Last 7 days";
  const fires = useMemo(() => (preview.data?.fires ?? []).map((f) => new Date(f).getTime()), [preview.data]);
  const previewError = preview.error instanceof ApiError ? preview.error.message : preview.error ? "Preview failed" : null;

  const submit = () => {
    setError(null);
    save.mutate(
      { ...toInput(d), ...(d.id ? { id: d.id } : {}) },
      {
        onSuccess: () => {
          toast({ title: d.id ? "Rule updated" : "Rule created", description: d.name, tone: "success" });
          onClose();
        },
        onError: (e) => setError(e.message),
      },
    );
  };

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent title={d.id ? "Edit alert rule" : "New alert rule"} description="Rules are evaluated every 30 seconds; notifications respect cooldown and quiet hours." className="top-[6vh] max-w-3xl">
        <div className="flex max-h-[78vh] flex-col gap-4 overflow-y-auto px-5 pb-5 pt-4">
          <div className="grid gap-3 sm:grid-cols-[1fr_auto]">
            <Field label="Name">
              <Input value={d.name} onChange={(e) => set({ name: e.target.value })} placeholder="API error rate" autoFocus aria-label="Rule name" />
            </Field>
            <Field label="Type">
              <Segmented
                label="Rule type"
                value={d.kind}
                onChange={(kind) => set({ kind })}
                options={[
                  { value: "query", label: "Log query" },
                  { value: "anomaly", label: "Incidents" },
                ]}
              />
            </Field>
          </div>

          {d.kind === "query" ? (
            <>
              <Field label="When lines matching" hint="query syntax, e.g. container:api level:>=error">
                <Input value={d.query} onChange={(e) => set({ query: e.target.value })} className="font-mono text-xs" spellCheck={false} aria-label="Rule query" />
              </Field>
              <div className="flex flex-wrap items-end gap-3">
                <Field label="Count is">
                  <Segmented<Comparator>
                    label="Comparator"
                    value={d.comparator}
                    onChange={(comparator) => set({ comparator })}
                    options={([">", ">=", "<", "<="] as const).map((c) => ({ value: c, label: <span className="font-mono">{c}</span> }))}
                  />
                </Field>
                <Field label="Threshold">
                  <Input type="number" min={0} value={d.threshold} onChange={(e) => set({ threshold: Math.max(0, Number(e.target.value) || 0) })} className="w-28 tabular" aria-label="Threshold" />
                </Field>
                <Field label="In a window of">
                  <Segmented label="Window" value={String(d.windowSec)} onChange={(v) => set({ windowSec: Number(v) })} options={WINDOWS} />
                </Field>
              </div>

              <div className="rounded-lg border border-border bg-surface-2/50 p-3">
                <div className="mb-1 flex flex-wrap items-center gap-2 text-sm">
                  <span className="font-medium">{spanLabel}</span>
                  {preview.isFetching && <span className="text-xs text-fg-subtle">replaying…</span>}
                  {preview.data && !previewError && (
                    <span className={cn("ml-auto rounded-full px-2 py-0.5 text-xs font-medium", fires.length ? "bg-error-soft text-error" : "bg-success-soft text-success")}>
                      {fires.length ? `Would have fired ${formatNumber(fires.length)}×` : "Would not have fired"}
                    </span>
                  )}
                </div>
                {previewError ? (
                  <div className="flex h-[180px] items-center justify-center text-center text-xs text-error">{previewError}</div>
                ) : !preview.data ? (
                  <Skeleton className="h-[180px] w-full" />
                ) : (
                  <TimeSeriesChart
                    data={chart}
                    mode="bar"
                    height={180}
                    ariaLabel="Rule preview over the last seven days"
                    threshold={{ value: d.threshold, label: `${d.comparator} ${formatNumber(d.threshold)}` }}
                    fires={fires}
                    hidePartial={false}
                  />
                )}
                {fires.length > 0 && (
                  <p className="mt-1 truncate text-2xs text-fg-subtle">
                    Last: {formatExact(new Date(fires[fires.length - 1]!))}
                    {preview.data?.sampled && " · counts estimated from a sample"}
                  </p>
                )}
              </div>
            </>
          ) : (
            <div className="flex flex-col gap-3">
              <Field label="Notify on incidents at or above">
                <Segmented<Severity> label="Minimum severity" value={d.minSeverity} onChange={(minSeverity) => set({ minSeverity })} options={SEVERITIES.map((s) => ({ value: s, label: <span className="capitalize">{s}</span> }))} />
              </Field>
              <div className="rounded-lg border border-border bg-surface-2/50 p-3 text-sm">
                <div className="mb-2 flex items-center">
                  <span className="font-medium">Last 7 days</span>
                  <span className={cn("ml-auto rounded-full px-2 py-0.5 text-xs font-medium", matching.length ? "bg-error-soft text-error" : "bg-success-soft text-success")}>
                    {matching.length ? `Would have fired ${matching.length}×` : "Would not have fired"}
                  </span>
                </div>
                <ul className="flex max-h-40 flex-col gap-1 overflow-y-auto">
                  {matching.slice(0, 20).map((i) => (
                    <li key={i.id} className="flex items-center gap-2 text-xs">
                      <SeverityBadge severity={i.severity} />
                      <span className="truncate text-fg-muted">{i.title}</span>
                      <span className="ml-auto shrink-0 tabular text-fg-subtle">{formatExact(new Date(i.start)).slice(5, 16)}</span>
                    </li>
                  ))}
                </ul>
              </div>
            </div>
          )}

          <div className="grid gap-3 sm:grid-cols-2">
            <Field label="Severity" hint="shown in notifications">
              <Segmented<Severity> label="Severity" value={d.severity} onChange={(severity) => set({ severity })} options={SEVERITIES.map((s) => ({ value: s, label: <span className="capitalize">{s}</span> }))} />
            </Field>
            <Field label="Cooldown" hint="between repeats">
              <Segmented label="Cooldown" value={String(d.cooldownSec)} onChange={(v) => set({ cooldownSec: Number(v) })} options={COOLDOWNS} />
            </Field>
          </div>

          <Field label="Send to">
            <div className="flex flex-wrap gap-2">
              {(channels.data ?? []).length === 0 && <span className="text-xs text-fg-subtle">No channels yet — add one on the Channels tab. Alerts are still recorded in history.</span>}
              {(channels.data ?? []).map((c) => {
                const on = d.channelIds.includes(c.id);
                return (
                  <button
                    key={c.id}
                    type="button"
                    aria-pressed={on}
                    onClick={() => set({ channelIds: on ? d.channelIds.filter((x) => x !== c.id) : [...d.channelIds, c.id] })}
                    className={cn("h-7 rounded-full border px-3 text-xs transition-colors", on ? "border-accent bg-accent-soft text-accent" : "border-border text-fg-muted hover:border-border-strong")}
                  >
                    {c.name} <span className="text-fg-subtle">· {c.type}</span>
                  </button>
                );
              })}
            </div>
          </Field>

          <div className="flex flex-wrap items-end gap-3">
            <Field label="Quiet hours" hint="critical alerts still go out">
              <div className="flex items-center gap-2">
                <Input type="time" value={d.quietStart} onChange={(e) => set({ quietStart: e.target.value })} className="w-28" aria-label="Quiet hours start" />
                <span className="text-fg-subtle">–</span>
                <Input type="time" value={d.quietEnd} onChange={(e) => set({ quietEnd: e.target.value })} className="w-28" aria-label="Quiet hours end" />
              </div>
            </Field>
            <label className="ml-auto flex h-8 items-center gap-2 text-sm">
              <Switch checked={d.enabled} onCheckedChange={(enabled) => set({ enabled })} aria-label="Enabled" />
              Enabled
            </label>
          </div>

          {error && <p className="rounded-md bg-error-soft px-3 py-2 text-sm text-error">{error}</p>}
          <div className="flex justify-end gap-2 border-t border-border pt-4">
            <Button variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button variant="primary" onClick={submit} disabled={save.isPending || !d.name.trim()}>
              {d.id ? "Save rule" : "Create rule"}
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
