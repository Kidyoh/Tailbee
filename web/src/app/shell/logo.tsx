/** The Tailbee mark: a bee whose body is log lines, with the anomaly dot. */
export function Logo({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" className={className} aria-hidden>
      <rect width="32" height="32" rx="8" fill="var(--accent)" />
      <ellipse cx="11.75" cy="9.25" rx="3.75" ry="3" fill="var(--accent-fg)" fillOpacity="0.5" transform="rotate(-24 11.75 9.25)" />
      <ellipse cx="20.25" cy="9.25" rx="3.75" ry="3" fill="var(--accent-fg)" fillOpacity="0.5" transform="rotate(24 20.25 9.25)" />
      <rect x="6.5" y="13.5" width="19" height="3" rx="1.5" fill="var(--accent-fg)" />
      <rect x="8.5" y="18.25" width="13" height="3" rx="1.5" fill="var(--accent-fg)" />
      <circle cx="24.25" cy="19.75" r="2" fill="#ff7a59" />
      <rect x="11" y="23" width="10" height="3" rx="1.5" fill="var(--accent-fg)" />
    </svg>
  );
}
