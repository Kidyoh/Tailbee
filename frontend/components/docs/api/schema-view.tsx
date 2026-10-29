import { refName, resolve, typeLabel, type Schema } from "@/lib/docs/openapi";

/** A property table for a JSON schema; nested objects open in place. */
export function SchemaView({ schema, depth = 0, seen = [] }: { schema: Schema | undefined; depth?: number; seen?: string[] }) {
  const s = resolve(schema);
  if (!s) return null;
  const t = Array.isArray(s.type) ? s.type.find((x) => x !== "null") : s.type;
  if (t === "array") {
    return (
      <div>
        <p className="!my-1 text-[13px] text-muted">
          Array of <code>{typeLabel(s.items)}</code>
        </p>
        <SchemaView schema={s.items} depth={depth} seen={seen} />
      </div>
    );
  }
  const props = Object.entries(s.properties ?? {}).filter(([k]) => k !== "$schema");
  if (!props.length) return null;
  const req = new Set(s.required ?? []);
  return (
    <ul className={`not-prose !my-2 !list-none divide-y divide-line !pl-0 ${depth ? "rounded-xl border border-line bg-white px-3" : ""}`}>
      {props.map(([name, raw]) => {
        const p = resolve(raw)!;
        const name2 = refName(raw) ?? refName(p.items);
        const inner = resolve(p.items) ?? p;
        const nested = Object.keys(inner.properties ?? {}).filter((k) => k !== "$schema").length > 0 && depth < 4 && !(name2 && seen.includes(name2));
        const row = (
          <span className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
            <code className="!border-0 !bg-transparent !p-0 font-mono text-[13px] font-semibold text-ink">{name}</code>
            <span className="font-mono text-[12px] text-violet-ink">{typeLabel(raw)}</span>
            {req.has(name) && <span className="text-[11px] font-semibold uppercase tracking-wide text-coral-ink">required</span>}
            {p.enum && <span className="font-mono text-[12px] text-muted">{p.enum.map((v) => JSON.stringify(v)).join(" · ")}</span>}
            {p.default !== undefined && <span className="text-[12px] text-muted">default {JSON.stringify(p.default)}</span>}
          </span>
        );
        const desc = (raw.description ?? p.description) && <span className="mt-0.5 block text-[13.5px] leading-relaxed text-muted">{raw.description ?? p.description}</span>;
        return (
          <li key={name} className="!my-0 py-2.5 !pl-0">
            {nested ? (
              <details className="group">
                <summary className="cursor-pointer list-none [&::-webkit-details-marker]:hidden">
                  {row}
                  {desc}
                  <span className="mt-1 inline-block text-[12px] font-medium text-violet-ink group-open:hidden">Show fields ▸</span>
                  <span className="mt-1 hidden text-[12px] font-medium text-violet-ink group-open:inline-block">Hide fields ▾</span>
                </summary>
                <div className="mt-2">
                  <SchemaView schema={p.items ?? raw} depth={depth + 1} seen={name2 ? [...seen, name2] : seen} />
                </div>
              </details>
            ) : (
              <>
                {row}
                {desc}
              </>
            )}
          </li>
        );
      })}
    </ul>
  );
}
