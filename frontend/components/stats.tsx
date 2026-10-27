const STATS = [
  { value: "20 MB", label: "single static binary, UI included" },
  { value: "10k/s", label: "lines ingested on 2 vCPU" },
  { value: "21 MB", label: "of memory when idle" },
  { value: "< 30 ms", label: "typical search across 7 days" },
];

export function Stats() {
  return (
    <section aria-label="Koozle in numbers" className="border-y border-line-soft bg-ink-2/40">
      <dl className="mx-auto grid max-w-6xl grid-cols-2 gap-px px-4 sm:px-6 lg:grid-cols-4">
        {STATS.map((s) => (
          <div key={s.label} className="px-2 py-8 text-center sm:px-6">
            <dt className="sr-only">{s.label}</dt>
            <dd className="text-3xl font-semibold tracking-[-0.03em] tabular-nums">{s.value}</dd>
            <dd className="mt-1 text-sm text-fg-subtle">{s.label}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
