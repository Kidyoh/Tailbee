const LINES: [string, string, string][] = [
  ["14:02:07", "gateway", "GET /api/products 200 18ms"],
  ["14:02:08", "api", "request completed route=/api/cart 11ms"],
  ["14:02:09", "worker", "job completed send_confirmation 84ms"],
  ["14:02:11", "api", "deploy koozle-demo/api:2.5.0-rc.3"],
  ["14:04:31", "api", "unhandled exception: assignment to entry in nil map"],
  ["14:04:31", "gateway", "POST /api/orders 500 12ms"],
  ["14:05:12", "koozle", "INCIDENT OPENED · error spike in api"],
  ["14:05:14", "koozle", "alert delivered → #incidents"],
  ["14:10:58", "api", "deploy koozle-demo/api:2.4.9 (rollback)"],
  ["14:11:40", "koozle", "RESOLVED · back to 4 errors/min"],
];

/** "The wire": a ticker of log lines crossing the page, like a stock tape. */
export function Wire() {
  const items = [...LINES, ...LINES];
  return (
    <div className="mt-8 flex items-stretch border-y-2 border-ink" aria-label="Recent log lines">
      <span className="kicker flex shrink-0 items-center bg-ink px-3 text-paper">The wire</span>
      <div className="relative overflow-hidden">
        <ul className="flex w-max animate-ticker gap-10 py-2 pl-6 font-mono text-[12.5px] hover:[animation-play-state:paused]">
          {items.map(([t, svc, msg], i) => (
            <li key={i} className={`whitespace-nowrap ${svc === "koozle" ? "font-semibold text-coral-ink" : msg.includes("exception") || msg.includes(" 500 ") ? "text-ink" : "text-ink-muted"}`}>
              <span className="text-ink-faint">{t}</span> <span className="uppercase">{svc}</span> {msg}
              <span aria-hidden className="ml-10 text-ink/30">
                ◆
              </span>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
