import type { ReactNode } from "react";
import { hexPath, hexSpiral, hexToPixel } from "@/components/charts/hex";
import { Logo } from "@/app/shell/logo";

const SIZE = 26;
const CELLS = hexSpiral(61).map(({ q, r }, i) => ({ i, p: hexToPixel(q, r, SIZE), ring: Math.max(Math.abs(q), Math.abs(r), Math.abs(-q - r)) }));
const HEX = hexPath(SIZE - 2.5, 4);
// a few cells light up like containers logging errors
const HOT: Record<number, string> = { 3: "var(--error)", 11: "var(--warn)", 17: "var(--accent)", 26: "var(--success)", 38: "var(--critical)", 44: "var(--info)" };

/** Full-screen frame for sign-in and first-run setup: brand panel plus a form card. */
export function AuthLayout({ title, subtitle, children, footer }: { title: string; subtitle: ReactNode; children: ReactNode; footer?: ReactNode }) {
  return (
    <div className="grid min-h-full bg-bg lg:grid-cols-[1.1fr_1fr]">
      <aside className="relative hidden overflow-hidden border-r border-border bg-surface-1 lg:flex lg:flex-col lg:justify-between lg:p-10" aria-hidden>
        <div className="flex items-center gap-2.5">
          <Logo className="size-7" />
          <span className="text-lg font-semibold tracking-tight">Tailbee</span>
        </div>
        <svg viewBox="-260 -240 520 480" className="absolute inset-0 m-auto h-[min(80vh,640px)] w-auto opacity-90">
          {CELLS.map(({ i, p, ring }) => (
            <g key={i} transform={`translate(${p[0]},${p[1]})`}>
              <path d={HEX} fill={HOT[i] ?? "var(--fg-subtle)"} fillOpacity={HOT[i] ? 0.55 : Math.max(0.03, 0.14 - ring * 0.025)} />
              {HOT[i] && <path d={HEX} fill="none" stroke={HOT[i]} strokeWidth={1.5} className="animate-ping-soft" style={{ animationDelay: `${(i % 7) * 0.4}s`, animationDuration: "3.2s" }} />}
            </g>
          ))}
        </svg>
        <div className="relative max-w-md">
          <p className="text-2xl font-semibold leading-tight tracking-tight">Every container's logs, searchable, with the incidents already found.</p>
          <p className="mt-3 text-sm text-fg-muted">Live tail, full-text search, pattern mining, anomaly detection and alerting in one self-hosted binary.</p>
        </div>
      </aside>
      <main className="flex items-center justify-center px-4 py-10">
        <div className="w-full max-w-sm animate-fade-in">
          <div className="mb-8 flex items-center gap-2.5 lg:hidden">
            <Logo className="size-7" />
            <span className="text-lg font-semibold tracking-tight">Tailbee</span>
          </div>
          <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
          <p className="mt-1 text-sm text-fg-muted">{subtitle}</p>
          <div className="mt-6">{children}</div>
          {footer && <div className="mt-6 text-xs text-fg-subtle">{footer}</div>}
        </div>
      </main>
    </div>
  );
}

export function Field({ label, hint, children }: { label: string; hint?: ReactNode; children: ReactNode }) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="flex items-baseline justify-between text-xs font-medium text-fg-muted">
        {label}
        {hint && <span className="font-normal text-fg-subtle">{hint}</span>}
      </span>
      {children}
    </label>
  );
}
