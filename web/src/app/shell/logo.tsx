/** The Koozle mark: a "K" drawn by log lines, with the anomaly dot. */
export function Logo({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" className={className} aria-hidden>
      <rect width="32" height="32" rx="8" fill="var(--accent)" />
      <rect x="7" y="6.5" width="3.5" height="19" rx="1.75" fill="var(--accent-fg)" />
      <rect x="17" y="6.5" width="8.5" height="3.5" rx="1.75" fill="var(--accent-fg)" />
      <rect x="12.75" y="14.25" width="5.5" height="3.5" rx="1.75" fill="var(--accent-fg)" />
      <circle cx="22.75" cy="16" r="2.4" fill="#ff7a59" />
      <rect x="17" y="22" width="8.5" height="3.5" rx="1.75" fill="var(--accent-fg)" />
    </svg>
  );
}
