/**
 * The Koozle mark: a "K" drawn by log lines (the stem, and lines whose starting points
 * trace the arms) with a coral dot for the anomaly Koozle found.
 */
export function Mark({ className, id = "kz" }: { className?: string; id?: string }) {
  return (
    <svg viewBox="0 0 64 64" className={className} aria-hidden>
      <defs>
        <linearGradient id={`${id}-bg`} x1="8" y1="4" x2="56" y2="60" gradientUnits="userSpaceOnUse">
          <stop offset="0" stopColor="#8b6cff" />
          <stop offset="1" stopColor="#4f2fd8" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="16" fill={`url(#${id}-bg)`} />
      <rect x="14" y="13" width="6.5" height="38" rx="3.25" fill="#fff" />
      <rect x="38" y="13" width="13" height="5" rx="2.5" fill="#fff" />
      <rect x="32" y="21.25" width="19" height="5" rx="2.5" fill="#fff" />
      <rect x="25" y="29.5" width="12" height="5" rx="2.5" fill="#fff" />
      <circle cx="45.5" cy="32" r="4" fill="#ff7a59" />
      <rect x="32" y="37.75" width="19" height="5" rx="2.5" fill="#fff" />
      <rect x="38" y="46" width="13" height="5" rx="2.5" fill="#fff" />
    </svg>
  );
}

export function Wordmark({ className, id }: { className?: string; id?: string }) {
  return (
    <span className={`inline-flex items-center gap-2.5 ${className ?? ""}`}>
      <Mark className="size-8" {...(id ? { id } : {})} />
      <span className="text-[19px] font-semibold tracking-[-0.03em]">koozle</span>
    </span>
  );
}
