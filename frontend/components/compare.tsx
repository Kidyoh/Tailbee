import { Check, Minus } from "lucide-react";
import { SectionHeader } from "./section";

type Cell = true | false | string;
const ROWS: [string, Cell, Cell, Cell][] = [
  ["Live tail of every container", true, true, true],
  ["History that survives restarts, searchable", false, true, true],
  ["Structured fields, levels and request IDs", "Some", true, true],
  ["Pattern mining and “what changed”", false, "Add-ons", true],
  ["Anomaly detection and incidents", false, "Add-ons", true],
  ["Alerts with a replay of past data", false, "Varies", true],
  ["Services to run", "1", "3–6+", "1"],
  ["Time to first log", "Seconds", "Hours", "Seconds"],
];

function Value({ v, strong }: { v: Cell; strong?: boolean }) {
  if (v === true) return <Check className={`mx-auto size-5 ${strong ? "text-violet-bright" : "text-fg-muted"}`} aria-label="Yes" />;
  if (v === false) return <Minus className="mx-auto size-5 text-fg-subtle/60" aria-label="No" />;
  return <span className={strong ? "font-medium text-fg" : "text-fg-muted"}>{v}</span>;
}

export function Compare() {
  return (
    <section className="mx-auto max-w-6xl px-4 py-28 sm:px-6">
      <SectionHeader eyebrow="Why Koozle" title="The simplicity of a log viewer. The answers of a log platform." center />
      <div className="mt-12 overflow-x-auto">
        <table className="mx-auto w-full min-w-[640px] max-w-4xl text-sm">
          <thead>
            <tr className="text-left">
              <th className="w-[44%] py-4 font-medium text-fg-subtle" />
              <th className="py-4 text-center font-medium text-fg-muted">Live log viewers</th>
              <th className="py-4 text-center font-medium text-fg-muted">Self-hosted log stacks</th>
              <th className="rounded-t-xl bg-violet/10 py-4 text-center font-semibold text-fg">Koozle</th>
            </tr>
          </thead>
          <tbody>
            {ROWS.map(([label, a, b, k], i) => (
              <tr key={label} className="border-t border-line-soft">
                <td className="py-4 pr-4 text-fg-muted">{label}</td>
                <td className="py-4 text-center">
                  <Value v={a} />
                </td>
                <td className="py-4 text-center">
                  <Value v={b} />
                </td>
                <td className={`bg-violet/10 py-4 text-center ${i === ROWS.length - 1 ? "rounded-b-xl" : ""}`}>
                  <Value v={k} strong />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        <p className="mx-auto mt-4 max-w-4xl text-xs text-fg-subtle">
          Typical capabilities of each category out of the box; individual tools vary and many can be extended.
        </p>
      </div>
    </section>
  );
}
