import { memo, type ReactNode } from "react";
import { parseAnsi } from "@/lib/ansi";

export interface Highlight {
  re: RegExp;
  className?: string;
  color?: string;
}

/** Wraps regex matches of any highlight rule in <mark>. */
function highlightText(text: string, highlights: Highlight[], keyBase: string): ReactNode[] {
  if (highlights.length === 0 || text.length === 0) return [text];
  type Range = { start: number; end: number; h: Highlight };
  const ranges: Range[] = [];
  for (const h of highlights) {
    const re = new RegExp(h.re.source, h.re.flags.includes("g") ? h.re.flags : h.re.flags + "g");
    let m: RegExpExecArray | null;
    let guard = 0;
    while ((m = re.exec(text)) && guard++ < 200) {
      if (m[0].length === 0) {
        re.lastIndex++;
        continue;
      }
      ranges.push({ start: m.index, end: m.index + m[0].length, h });
    }
  }
  if (ranges.length === 0) return [text];
  ranges.sort((a, b) => a.start - b.start || b.end - a.end);
  const out: ReactNode[] = [];
  let pos = 0;
  ranges.forEach((r, i) => {
    if (r.start < pos) return; // overlapping: first rule wins
    if (r.start > pos) out.push(text.slice(pos, r.start));
    out.push(
      <mark
        key={`${keyBase}-${i}`}
        className={r.h.className ?? "rounded-[2px] px-px text-inherit"}
        style={r.h.color ? { background: `color-mix(in oklch, ${r.h.color} 28%, transparent)`, boxShadow: `inset 0 -1px 0 ${r.h.color}` } : undefined}
      >
        {text.slice(r.start, r.end)}
      </mark>,
    );
    pos = r.end;
  });
  if (pos < text.length) out.push(text.slice(pos));
  return out;
}

/** Renders a raw log message with ANSI colors and highlight rules. */
export const Message = memo(function Message({ text, highlights = [] }: { text: string; highlights?: Highlight[] }) {
  const spans = parseAnsi(text);
  if (spans.length === 1 && spans[0]!.classes.length === 0 && !spans[0]!.style) {
    return <>{highlightText(text, highlights, "h")}</>;
  }
  return (
    <>
      {spans.map((s, i) => (
        <span key={i} className={s.classes.join(" ") || undefined} style={s.style}>
          {highlightText(s.text, highlights, `s${i}`)}
        </span>
      ))}
    </>
  );
});

/** Escapes a literal string for use in a RegExp. */
export function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}
