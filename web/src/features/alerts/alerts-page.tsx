import { useNavigate, useSearch as useRouteSearch } from "@tanstack/react-router";
import { Bell, BellOff, Hash, Mail, MessageSquare, Pencil, Plus, Send, Siren, Trash2, Users, Webhook } from "lucide-react";
import { useMemo, useState } from "react";
import { TimeSeriesChart } from "@/components/charts/time-series";
import { SeverityBadge } from "@/components/intel/severity";
import { RelativeTime } from "@/components/log/relative-time";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Panel, PanelHeader } from "@/components/ui/panel";
import { Segmented } from "@/components/ui/segmented";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Tooltip } from "@/components/ui/tooltip";
import type { AlertEvent, AlertRule, Channel, ChannelSpec } from "@/lib/api/client";
import {
  useAlertHistory,
  useChannels,
  useChannelTypes,
  useDeleteChannel,
  useDeleteRule,
  useRules,
  useSaveChannel,
  useSaveRule,
  useTestChannel,
} from "@/lib/api/queries";
import { formatDuration, formatExact, formatNumber } from "@/lib/format";
import { useCanEdit, VIEWER_HINT } from "@/lib/auth";
import { toast } from "@/lib/toast";
import { rangeLabel, useResolvedRange } from "@/lib/time-range";
import { cn } from "@/lib/utils";
import { draftFromRule, newDraft, RuleBuilder, type RuleDraft } from "./rule-builder";

type Tab = "rules" | "channels" | "history";

const CHANNEL_ICON: Record<string, React.ReactNode> = {
  slack: <Hash />,
  teams: <Users />,
  discord: <MessageSquare />,
  telegram: <Send />,
  email: <Mail />,
  webhook: <Webhook />,
};

export function AlertsPage() {
  const search = useRouteSearch({ from: "/alerts" });
  const navigate = useNavigate({ from: "/alerts" });
  const tab: Tab = search.tab ?? "rules";
  const canEdit = useCanEdit();
  const [editing, setEditing] = useState<RuleDraft | null>(() =>
    !canEdit ? null : search.newQuery ? newDraft("query", search.newQuery) : search.newAnomaly ? newDraft("anomaly") : null,
  );
  const [channelForm, setChannelForm] = useState<Channel | "new" | null>(null);
  const rules = useRules();
  const channels = useChannels();

  const closeBuilder = () => {
    setEditing(null);
    if (search.newQuery || search.newAnomaly) void navigate({ search: { tab: "rules" }, replace: true });
  };

  return (
    <div className="mx-auto flex max-w-[1400px] flex-col gap-4 p-4 md:p-6">
      <header className="flex flex-wrap items-end gap-3">
        <div className="mr-auto">
          <h1 className="text-xl font-semibold tracking-tight">Alerts</h1>
          <p className="text-sm text-fg-muted">Notify Slack, Teams, Discord, Telegram, email or any webhook when a query crosses a threshold or an incident opens</p>
        </div>
        <Segmented<Tab>
          label="Section"
          value={tab}
          onChange={(t) => void navigate({ search: { tab: t } })}
          options={[
            { value: "rules", label: <>Rules <span className="tabular text-fg-subtle">{rules.data?.length ?? ""}</span></> },
            { value: "channels", label: <>Channels <span className="tabular text-fg-subtle">{channels.data?.length ?? ""}</span></> },
            { value: "history", label: "History" },
          ]}
        />
        {!canEdit ? (
          <span className="flex h-8 items-center rounded-md bg-surface-2 px-3 text-xs text-fg-muted">Read-only — {VIEWER_HINT.toLowerCase()}</span>
        ) : tab === "channels" ? (
          <Button variant="primary" onClick={() => setChannelForm("new")}>
            <Plus />
            New channel
          </Button>
        ) : (
          <Button variant="primary" onClick={() => setEditing(newDraft("query"))}>
            <Plus />
            New rule
          </Button>
        )}
      </header>

      {tab === "rules" && <RulesTab rules={rules.data} channels={channels.data ?? []} loading={rules.isLoading} onEdit={(r) => setEditing(draftFromRule(r))} onNew={(k) => setEditing(newDraft(k))} />}
      {tab === "channels" && <ChannelsTab channels={channels.data} loading={channels.isLoading} onEdit={setChannelForm} />}
      {tab === "history" && <HistoryTab rules={rules.data ?? []} />}

      {editing && <RuleBuilder initial={editing} onClose={closeBuilder} />}
      {channelForm && <ChannelForm channel={channelForm === "new" ? null : channelForm} onClose={() => setChannelForm(null)} />}
    </div>
  );
}

// ---- rules ----

function RulesTab({ rules, channels, loading, onEdit, onNew }: { rules: AlertRule[] | undefined; channels: Channel[]; loading: boolean; onEdit: (r: AlertRule) => void; onNew: (k: "query" | "anomaly") => void }) {
  const save = useSaveRule();
  const del = useDeleteRule();
  const canEdit = useCanEdit();
  const [now] = useState(() => Date.now());
  const history = useAlertHistory({ from: now - 86400_000, to: now });
  const fired = useMemo(() => {
    const m: Record<number, number[]> = {};
    for (const e of history.data ?? []) {
      if (e.status !== "firing") continue;
      const h = Math.floor((now - new Date(e.ts).getTime()) / 3600_000);
      const arr = (m[e.ruleId] ??= new Array<number>(24).fill(0));
      if (h >= 0 && h < 24) arr[23 - h]!++;
    }
    return m;
  }, [history.data, now]);
  const channelName = (id: number) => channels.find((c) => c.id === id)?.name;

  if (loading) return <Skeleton className="h-48 w-full" />;
  if (!rules?.length) {
    return (
      <div className="surface flex flex-col items-center gap-4 px-6 py-14 text-center">
        <span className="flex size-12 items-center justify-center rounded-xl bg-accent-soft text-accent">
          <Bell className="size-6" />
        </span>
        <div>
          <h2 className="text-base font-medium">No alert rules yet</h2>
          <p className="mt-1 max-w-md text-sm text-fg-muted">Start with incidents — Tailbee already detects error spikes, crash loops and OOM kills. Or alert on any log query with a threshold.</p>
        </div>
        <div className={cn("flex gap-2", !canEdit && "hidden")}>
          <Button variant="primary" onClick={() => onNew("anomaly")}>
            <Siren />
            Alert on incidents
          </Button>
          <Button onClick={() => onNew("query")}>
            <Plus />
            Query rule
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="grid gap-3 lg:grid-cols-2">
      {rules.map((r) => {
        const spark = fired[r.id] ?? new Array<number>(24).fill(0);
        const count = spark.reduce((a, b) => a + b, 0);
        return (
          <article key={r.id} className={cn("surface flex flex-col gap-3 p-4 transition-opacity", !r.enabled && "opacity-60")}>
            <div className="flex items-start gap-3">
              <span className={cn("mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg [&_svg]:size-4", r.kind === "anomaly" ? "bg-error-soft text-error" : "bg-accent-soft text-accent")}>
                {r.kind === "anomaly" ? <Siren /> : <Bell />}
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <h3 className="truncate font-medium">{r.name}</h3>
                  <SeverityBadge severity={r.severity || "medium"} />
                </div>
                <p className="mt-0.5 text-xs text-fg-muted">
                  {r.kind === "anomaly" ? (
                    <>
                      When an incident at or above <span className="font-medium capitalize text-fg">{r.minSeverity || "high"}</span> opens
                    </>
                  ) : (
                    <>
                      When <code className="rounded bg-surface-2 px-1 font-mono text-[11px] text-fg">{r.query || "*"}</code> count {r.comparator}{" "}
                      <span className="tabular font-medium text-fg">{formatNumber(r.threshold)}</span> in {formatDuration(r.windowSec * 1000)}
                    </>
                  )}
                </p>
              </div>
              <Switch
                disabled={!canEdit}
                checked={r.enabled}
                aria-label={r.enabled ? "Disable rule" : "Enable rule"}
                onCheckedChange={(enabled) => save.mutate({ ...ruleToInput(r), enabled, id: r.id })}
              />
            </div>
            <div className="flex items-end gap-3">
              <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5 text-xs">
                {(r.channelIds ?? []).length === 0 ? (
                  <span className="flex items-center gap-1 text-fg-subtle">
                    <BellOff className="size-3.5" />
                    History only
                  </span>
                ) : (
                  (r.channelIds ?? []).map((id) => (
                    <span key={id} className="rounded-full border border-border px-2 py-0.5 text-fg-muted">
                      {channelName(id) ?? `#${id}`}
                    </span>
                  ))
                )}
                {r.quietStart && (
                  <span className="text-fg-subtle">
                    · quiet {r.quietStart}–{r.quietEnd}
                  </span>
                )}
              </div>
              <Tooltip content={`${count} notifications in the last 24 hours`}>
                <div className="flex shrink-0 flex-col items-end gap-0.5">
                  <FireStrip values={spark} />
                  <span className="text-2xs text-fg-subtle">{r.lastFired && new Date(r.lastFired).getTime() > 0 ? <>fired <RelativeTime date={r.lastFired} /></> : "never fired"}</span>
                </div>
              </Tooltip>
            </div>
            <div className={cn("-mb-1 flex justify-end gap-1 border-t border-border pt-2", !canEdit && "hidden")}>
              <Button variant="ghost" size="sm" onClick={() => onEdit(r)}>
                <Pencil />
                Edit
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  if (confirm(`Delete rule "${r.name}"?`)) del.mutate(r.id);
                }}
              >
                <Trash2 />
                Delete
              </Button>
            </div>
          </article>
        );
      })}
    </div>
  );
}

function ruleToInput(r: AlertRule) {
  return {
    name: r.name,
    kind: r.kind,
    query: r.query,
    comparator: r.comparator,
    threshold: r.threshold,
    windowSec: r.windowSec,
    ...(r.minSeverity ? { minSeverity: r.minSeverity as "low" } : {}),
    ...(r.severity ? { severity: r.severity as "low" } : {}),
    channelIds: r.channelIds ?? [],
    cooldownSec: r.cooldownSec,
    ...(r.quietStart ? { quietStart: r.quietStart, quietEnd: r.quietEnd, quietTz: r.quietTz } : {}),
  };
}

/** 24 hourly cells, darker when the rule fired more often in that hour. */
function FireStrip({ values }: { values: number[] }) {
  const max = Math.max(1, ...values);
  return (
    <svg width={24 * 5} height={12} role="img" aria-label="Notifications per hour, last 24 hours">
      {values.map((v, i) => (
        <rect key={i} x={i * 5} width={4} height={12} rx={1} fill={v ? "var(--error)" : "var(--surface-3)"} fillOpacity={v ? 0.35 + (0.65 * v) / max : 1} />
      ))}
    </svg>
  );
}

// ---- channels ----

function ChannelsTab({ channels, loading, onEdit }: { channels: Channel[] | undefined; loading: boolean; onEdit: (c: Channel | "new") => void }) {
  const test = useTestChannel();
  const del = useDeleteChannel();
  const types = useChannelTypes();
  const canEdit = useCanEdit();
  if (loading) return <Skeleton className="h-40 w-full" />;
  if (!channels?.length) {
    return (
      <div className="surface flex flex-col items-center gap-4 px-6 py-14 text-center">
        <div className="flex gap-2 text-fg-muted [&_svg]:size-5">
          {Object.entries(CHANNEL_ICON).map(([k, icon]) => (
            <span key={k} className="flex size-10 items-center justify-center rounded-xl bg-surface-2">
              {icon}
            </span>
          ))}
        </div>
        <div>
          <h2 className="text-base font-medium">Where should alerts go?</h2>
          <p className="mt-1 text-sm text-fg-muted">Add a channel, send a test, then point rules at it.</p>
        </div>
        {canEdit && (
          <Button variant="primary" onClick={() => onEdit("new")}>
            <Plus />
            Add channel
          </Button>
        )}
      </div>
    );
  }
  return (
    <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
      {channels.map((c) => {
        const spec = types.data?.find((t) => t.type === c.type);
        const summary = Object.entries(c.config ?? {})
          .filter(([k]) => !spec?.secret?.includes(k))
          .map(([k, v]) => `${k}: ${v}`)
          .join(" · ");
        return (
          <article key={c.id} className={cn("surface flex flex-col gap-3 p-4", !c.enabled && "opacity-60")}>
            <div className="flex items-center gap-3">
              <span className="flex size-9 items-center justify-center rounded-lg bg-surface-2 text-fg-muted [&_svg]:size-4">{CHANNEL_ICON[c.type]}</span>
              <div className="min-w-0 flex-1">
                <h3 className="truncate font-medium">{c.name}</h3>
                <p className="text-xs text-fg-subtle">{spec?.label ?? c.type}</p>
              </div>
              {!c.enabled && <span className="rounded-full bg-surface-3 px-2 py-0.5 text-2xs text-fg-muted">Disabled</span>}
            </div>
            <p className="min-h-4 truncate font-mono text-2xs text-fg-subtle">{summary || "Credentials stored"}</p>
            <div className={cn("-mb-1 flex gap-1 border-t border-border pt-2", !canEdit && "hidden")}>
              <Button
                variant="ghost"
                size="sm"
                disabled={test.isPending}
                onClick={() =>
                  test.mutate(c.id, {
                    onSuccess: (r) => toast(r.ok ? { title: "Test sent", description: `Check ${c.name}`, tone: "success" } : { title: "Test failed", description: r.error ?? "Unknown error", tone: "error" }),
                    onError: (e) => toast({ title: "Test failed", description: e.message, tone: "error" }),
                  })
                }
              >
                <Send />
                Send test
              </Button>
              <Button variant="ghost" size="sm" className="ml-auto" onClick={() => onEdit(c)}>
                <Pencil />
                Edit
              </Button>
              <Button
                variant="ghost"
                size="sm"
                aria-label={`Delete ${c.name}`}
                onClick={() => {
                  if (confirm(`Delete channel "${c.name}"? Rules using it will stop sending there.`)) del.mutate(c.id);
                }}
              >
                <Trash2 />
              </Button>
            </div>
          </article>
        );
      })}
    </div>
  );
}

// Where to find the address each channel needs.
const CHANNEL_HELP: Record<string, string> = {
  slack: "In Slack: create an app with Incoming Webhooks, add one to the channel and paste its URL.",
  teams:
    "In Teams: open the channel's ⋯ menu → Workflows → \"Post to a channel when a webhook request is received\", pick the team and channel, then paste the URL it gives you.",
  discord: "In Discord: channel settings → Integrations → Webhooks → New Webhook → Copy Webhook URL.",
  telegram: "Create a bot with @BotFather for the token; the chat ID is the group or user it should write to.",
};

const FIELD_LABEL: Record<string, string> = {
  webhook_url: "Webhook URL",
  bot_token: "Bot token",
  chat_id: "Chat ID",
  api_url: "API URL",
  host: "SMTP host",
  port: "Port",
  from: "From",
  to: "To (comma-separated)",
  username: "Username",
  password: "Password",
  tls: "TLS (none, tls, starttls)",
  url: "URL",
  secret: "HMAC secret",
  header_name: "Extra header name",
  header_value: "Extra header value",
};

function ChannelForm({ channel, onClose }: { channel: Channel | null; onClose: () => void }) {
  const types = useChannelTypes();
  const save = useSaveChannel();
  const [type, setType] = useState<Channel["type"]>(channel?.type ?? "slack");
  const [name, setName] = useState(channel?.name ?? "");
  const [config, setConfig] = useState<Record<string, string>>(channel?.config ?? {});
  const [enabled, setEnabled] = useState(channel?.enabled ?? true);
  const [error, setError] = useState<string | null>(null);
  const spec: ChannelSpec | undefined = types.data?.find((t) => t.type === type);
  const fields = [...(spec?.required ?? []).map((f) => [f, true] as const), ...(spec?.optional ?? []).map((f) => [f, false] as const)];

  const submit = () => {
    setError(null);
    const clean = Object.fromEntries(Object.entries(config).filter(([k, v]) => v !== "" && fields.some(([f]) => f === k)));
    save.mutate(
      { name: name.trim() || spec?.label || type, type, config: clean, enabled, ...(channel ? { id: channel.id } : {}) },
      {
        onSuccess: () => {
          toast({ title: channel ? "Channel updated" : "Channel added", tone: "success" });
          onClose();
        },
        onError: (e) => setError(e.message),
      },
    );
  };

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent title={channel ? "Edit channel" : "New channel"} description="Secrets are stored on the server and never sent back to the browser." className="max-w-xl">
        <div className="flex flex-col gap-4 px-5 pb-5 pt-4">
          {!channel && (
            <div className="grid grid-cols-3 gap-2 sm:grid-cols-6">
              {(types.data ?? []).map((t) => (
                <button
                  key={t.type}
                  type="button"
                  aria-pressed={type === t.type}
                  onClick={() => {
                    setType(t.type as Channel["type"]);
                    setConfig({});
                  }}
                  className={cn(
                    "flex flex-col items-center gap-1.5 rounded-lg border p-2.5 text-xs transition-colors [&_svg]:size-4",
                    type === t.type ? "border-accent bg-accent-soft text-accent" : "border-border text-fg-muted hover:border-border-strong",
                  )}
                >
                  {CHANNEL_ICON[t.type]}
                  {t.label.replace(" (SMTP)", "").replace("Microsoft ", "")}
                </button>
              ))}
            </div>
          )}
          {CHANNEL_HELP[type] && <p className="rounded-md bg-surface-2 px-3 py-2 text-xs leading-relaxed text-fg-muted">{CHANNEL_HELP[type]}</p>}
          <label className="flex flex-col gap-1.5">
            <span className="text-xs font-medium text-fg-muted">Name</span>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={`#alerts on ${spec?.label ?? type}`} />
          </label>
          {fields.map(([f, required]) => {
            const secret = spec?.secret?.includes(f);
            return (
              <label key={f} className="flex flex-col gap-1.5">
                <span className="text-xs font-medium text-fg-muted">
                  {FIELD_LABEL[f] ?? f}
                  {!required && <span className="ml-1.5 font-normal text-fg-subtle">optional</span>}
                </span>
                <Input
                  type={secret ? "password" : "text"}
                  value={config[f] ?? ""}
                  onChange={(e) => setConfig((c) => ({ ...c, [f]: e.target.value }))}
                  className="font-mono text-xs"
                  autoComplete="off"
                  spellCheck={false}
                />
              </label>
            );
          })}
          <label className="flex items-center gap-2 text-sm">
            <Switch checked={enabled} onCheckedChange={setEnabled} aria-label="Enabled" />
            Enabled
          </label>
          {error && <p className="rounded-md bg-error-soft px-3 py-2 text-sm text-error">{error}</p>}
          <div className="flex justify-end gap-2 border-t border-border pt-4">
            <Button variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button variant="primary" onClick={submit} disabled={save.isPending}>
              {channel ? "Save" : "Add channel"}
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}

// ---- history ----

const STATUS_COLOR: Record<string, string> = { firing: "var(--error)", resolved: "var(--success)", suppressed: "var(--debug)" };

function HistoryTab({ rules }: { rules: AlertRule[] }) {
  const channels = useChannels();
  const channelName = (id: number) => channels.data?.find((c) => c.id === id)?.name ?? `Channel #${id}`;
  const { from, to, range } = useResolvedRange();
  const [rule, setRule] = useState<number | undefined>(undefined);
  const history = useAlertHistory({ from, to }, rule);
  const events = useMemo(() => history.data ?? [], [history.data]);
  const buckets = 60;
  const step = Math.max(60_000, Math.ceil((to - from) / buckets / 60_000) * 60_000);
  const chart = useMemo(() => {
    const keys = ["firing", "resolved", "suppressed"];
    const n = Math.ceil((to - from) / step);
    const series = keys.map((k) => ({ key: k, label: k, color: STATUS_COLOR[k]!, values: new Array<number>(n).fill(0) }));
    for (const e of events) {
      const i = Math.floor((new Date(e.ts).getTime() - from) / step);
      const s = series.find((x) => x.key === e.status);
      if (s && i >= 0 && i < n) s.values[i]!++;
    }
    return { from, stepMs: step, series: series.filter((s) => s.values.some((v) => v > 0)) };
  }, [events, from, to, step]);
  const name = (id: number) => rules.find((r) => r.id === id)?.name ?? `Rule #${id}`;

  return (
    <div className="flex flex-col gap-4">
      <Panel>
        <PanelHeader
          title="Notifications"
          description={`${rangeLabel(range)} · ${formatNumber(events.length)} events`}
          actions={
            <select
              value={rule ?? ""}
              onChange={(e) => setRule(e.target.value ? Number(e.target.value) : undefined)}
              className="h-7 rounded-md border border-border bg-surface-1 px-2 text-xs text-fg"
              aria-label="Filter by rule"
            >
              <option value="">All rules</option>
              {rules.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
          }
        />
        <div className="px-2 pb-2 pt-1">
          <TimeSeriesChart data={chart.series.length ? chart : { ...chart, series: [{ key: "none", label: "alerts", color: "var(--border-strong)", values: new Array<number>(Math.ceil((to - from) / step)).fill(0) }] }} mode="bar" height={150} ariaLabel="Alerts over time" />
        </div>
      </Panel>
      <Panel>
        <div className="overflow-x-auto">
          <table className="w-full table-fixed text-sm">
            <thead>
              <tr className="text-left text-2xs uppercase tracking-wider text-fg-subtle">
                <th className="w-24 px-4 py-2 font-medium">Time</th>
                <th className="w-24 px-2 py-2 font-medium">Status</th>
                <th className="px-2 py-2 font-medium">Alert</th>
                <th className="hidden w-48 px-2 py-2 font-medium md:table-cell">Rule</th>
                <th className="w-24 px-4 py-2 text-right font-medium">Delivered</th>
              </tr>
            </thead>
            <tbody>
              {history.isLoading && (
                <tr>
                  <td colSpan={5} className="p-4">
                    <Skeleton className="h-24 w-full" />
                  </td>
                </tr>
              )}
              {!history.isLoading && events.length === 0 && (
                <tr>
                  <td colSpan={5} className="px-4 py-12 text-center text-sm text-fg-subtle">
                    No notifications in this range.
                  </td>
                </tr>
              )}
              {events.map((e: AlertEvent) => (
                <tr key={e.id} className="border-t border-border align-top">
                  <td className="whitespace-nowrap px-4 py-2 tabular text-xs text-fg-muted" title={formatExact(new Date(e.ts))}>
                    <RelativeTime date={e.ts} />
                  </td>
                  <td className="px-2 py-2">
                    <span className="inline-flex items-center gap-1.5 text-xs capitalize">
                      <span className="size-2 rounded-full" style={{ background: STATUS_COLOR[e.status] }} />
                      {e.status}
                    </span>
                  </td>
                  <td className="px-2 py-2">
                    <div className="flex min-w-0 items-center gap-2">
                      <SeverityBadge severity={e.severity} className="shrink-0" />
                      <span className="truncate font-medium">{e.title}</span>
                    </div>
                    {e.body && <p className="mt-0.5 line-clamp-2 whitespace-pre-line text-xs text-fg-muted">{e.body}</p>}
                  </td>
                  <td className="hidden truncate px-2 py-2 text-xs text-fg-muted md:table-cell">{name(e.ruleId)}</td>
                  <td className="px-4 py-2">
                    <div className="flex justify-end gap-1">
                      {(e.deliveries ?? []).length === 0 && <span className="text-xs text-fg-subtle">–</span>}
                      {(e.deliveries ?? []).map((d, i) => (
                        <Tooltip key={i} content={d.ok ? `${channelName(d.channelId)}: delivered` : `${channelName(d.channelId)}: ${d.error ?? "failed"}`}>
                          <span className={cn("size-2.5 rounded-full", d.ok ? "bg-success" : "bg-error")} />
                        </Tooltip>
                      ))}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Panel>
    </div>
  );
}
