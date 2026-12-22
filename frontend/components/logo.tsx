/**
 * The Tailbee mark: a bee whose body is log lines (three, tapering like `tail -f`
 * output) with a coral dot for the anomaly Tailbee found.
 */
export function Mark({ className, id = "tb" }: { className?: string; id?: string }) {
  return (
    <svg viewBox="0 0 64 64" className={className} aria-hidden>
      <defs>
        <linearGradient id={`${id}-bg`} x1="8" y1="4" x2="56" y2="60" gradientUnits="userSpaceOnUse">
          <stop offset="0" stopColor="#8b6cff" />
          <stop offset="1" stopColor="#4f2fd8" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="16" fill={`url(#${id}-bg)`} />
      <ellipse cx="23.5" cy="18.5" rx="7.5" ry="6" fill="#fff" fillOpacity="0.5" transform="rotate(-24 23.5 18.5)" />
      <ellipse cx="40.5" cy="18.5" rx="7.5" ry="6" fill="#fff" fillOpacity="0.5" transform="rotate(24 40.5 18.5)" />
      <rect x="13" y="27" width="38" height="6" rx="3" fill="#fff" />
      <rect x="17" y="36.5" width="26" height="6" rx="3" fill="#fff" />
      <circle cx="48.5" cy="39.5" r="4" fill="#ff7a59" />
      <rect x="22" y="46" width="20" height="6" rx="3" fill="#fff" />
    </svg>
  );
}

export function Wordmark({ className, id }: { className?: string; id?: string }) {
  return (
    <span className={`inline-flex items-center gap-2.5 ${className ?? ""}`}>
      <Mark className="size-8" {...(id ? { id } : {})} />
      <span className="text-[19px] font-semibold tracking-[-0.03em]">tailbee</span>
    </span>
  );
}

/** The same bee in one colour, for dark pages: honey on nothing. */
export function HoneyMark({ className }: { className?: string }) {
  return (
    <svg viewBox="8 9 48 46" className={className} aria-hidden fill="var(--color-honey)">
      <ellipse cx="23.5" cy="18.5" rx="7.5" ry="6" fillOpacity="0.5" transform="rotate(-24 23.5 18.5)" />
      <ellipse cx="40.5" cy="18.5" rx="7.5" ry="6" fillOpacity="0.5" transform="rotate(24 40.5 18.5)" />
      <rect x="13" y="27" width="38" height="6" rx="3" />
      <rect x="17" y="36.5" width="26" height="6" rx="3" />
      <circle cx="48.5" cy="39.5" r="4" fill="var(--color-ember)" />
      <rect x="22" y="46" width="20" height="6" rx="3" />
    </svg>
  );
}
