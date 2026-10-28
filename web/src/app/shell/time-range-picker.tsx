import { CalendarClock, Clock, Undo2 } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { PRESET_LABEL, PRESETS, rangeLabel, resolveRange, useTimeRange } from "@/lib/time-range";
import { cn } from "@/lib/utils";

function toLocalInput(ms: number): string {
  const d = new Date(ms - new Date(ms).getTimezoneOffset() * 60_000);
  return d.toISOString().slice(0, 16);
}

export function TimeRangePicker() {
  const { range, setRange, setAbsolute, back, history } = useTimeRange();
  const [open, setOpen] = useState(false);
  const resolved = resolveRange(range, Date.now());
  const [from, setFrom] = useState(toLocalInput(resolved.from));
  const [to, setTo] = useState(toLocalInput(resolved.to));
  const live = range.kind === "live";

  const apply = () => {
    const f = new Date(from).getTime();
    const t = new Date(to).getTime();
    if (isFinite(f) && isFinite(t) && t > f) {
      setAbsolute(f, t);
      setOpen(false);
    }
  };

  return (
    <div className="flex items-center gap-1">
      {range.kind === "absolute" && history.length > 0 && (
        <Button variant="ghost" size="icon" onClick={back} aria-label="Previous time range" title="Previous time range">
          <Undo2 />
        </Button>
      )}
      <Popover
        open={open}
        onOpenChange={(o) => {
          setOpen(o);
          if (o) {
            const r = resolveRange(range, Date.now());
            setFrom(toLocalInput(r.from));
            setTo(toLocalInput(r.to));
          }
        }}
      >
        <PopoverTrigger asChild>
          <Button variant="outline" className="gap-2 px-2.5" aria-label={`Time range: ${rangeLabel(range)}`}>
            {live ? <span className="size-2 rounded-full bg-success text-success animate-pulse-dot" /> : <Clock className="text-fg-subtle" />}
            <span className="max-w-56 truncate tabular">{rangeLabel(range)}</span>
          </Button>
        </PopoverTrigger>
        <PopoverContent align="end" className="w-72 p-1.5">
          <button
            onClick={() => {
              setRange({ kind: "live" });
              setOpen(false);
            }}
            className={cn("flex h-8 w-full items-center gap-2 rounded-md px-2 text-sm hover:bg-surface-2", live && "bg-accent-soft text-fg")}
          >
            <span className="size-2 rounded-full bg-success" />
            Live
            <span className="ml-auto text-xs text-fg-subtle">rolling 15m · 5s refresh</span>
          </button>
          <div className="my-1 h-px bg-border" />
          {PRESETS.map((p) => (
            <button
              key={p}
              onClick={() => {
                setRange({ kind: "relative", preset: p });
                setOpen(false);
              }}
              className={cn(
                "flex h-8 w-full items-center rounded-md px-2 text-sm hover:bg-surface-2",
                range.kind === "relative" && range.preset === p && "bg-accent-soft",
              )}
            >
              {PRESET_LABEL[p]}
              <span className="ml-auto font-mono text-xs text-fg-subtle">{p}</span>
            </button>
          ))}
          <div className="my-1 h-px bg-border" />
          <div className="flex flex-col gap-2 p-2">
            <div className="flex items-center gap-1.5 text-xs font-medium text-fg-muted">
              <CalendarClock className="size-3.5" /> Custom range
            </div>
            <label className="flex flex-col gap-1 text-xs text-fg-subtle">
              From
              <Input type="datetime-local" value={from} onChange={(e) => setFrom(e.target.value)} className="tabular" />
            </label>
            <label className="flex flex-col gap-1 text-xs text-fg-subtle">
              To
              <Input type="datetime-local" value={to} onChange={(e) => setTo(e.target.value)} className="tabular" />
            </label>
            <Button variant="primary" size="sm" onClick={apply}>
              Apply
            </Button>
            <p className="text-2xs text-fg-subtle">Tip: drag across any chart to zoom in.</p>
          </div>
        </PopoverContent>
      </Popover>
    </div>
  );
}
