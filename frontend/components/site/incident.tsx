// The demo's incident as the app shows it: what happened in order, and how it spread.
const EVENTS = [
  { t: "22:07:05", what: "Deploy", where: "api", text: "redeployed with 2.4.12", first: true },
  { t: "22:08:00", what: "Error spike", where: "api, gateway, db", text: "457 errors in a minute, normally about 4" },
  { t: "22:08:00", what: "Error spike", where: "cache, worker", text: "" },
  { t: "22:09:09", what: "OOM kill", where: "worker", text: "memory limit 512 MiB exceeded" },
  { t: "22:09:12", what: "Restart loop", where: "worker", text: "four restarts in a minute" },
];
// Start and end of each service's trouble, in percent of 22:06 to 22:11.
const SPREAD = [
  ["api", 21, 80],
  ["gateway", 40, 80],
  ["db", 40, 60],
  ["cache", 40, 60],
  ["worker", 40, 80],
] as const;

export function Incident() {
  return (
    <div className="w-full max-w-[36rem] overflow-hidden rounded-2xl bg-hull text-[14px] shadow-[0_40px_120px_-20px_rgb(255_84_51/0.28)] ring-1 ring-paper/12">
      <div className="px-5 pb-4 pt-5 sm:px-6">
        <p className="flex items-center gap-2 text-[13px] text-ember">
          <span className="size-2 rounded-full bg-ember" /> Critical <span className="text-dust">for 3 minutes</span>
        </p>
        <h3 className="mt-2 text-[19px] font-semibold tracking-[-0.01em] sm:text-[21px]">Error spike in gateway, 5 services affected</h3>
      </div>
      <ol className="border-t border-paper/10">
        {EVENTS.map((e, i) => (
          <li key={i} className={`grid grid-cols-[4.6rem_1fr] gap-3 px-5 py-2.5 sm:px-6 ${e.first ? "bg-honey/12" : ""}`}>
            <time className="font-mono text-[12.5px] leading-[1.65] text-dust">{e.t}</time>
            <span className="leading-snug">
              <b className={`font-semibold ${e.first ? "text-honey" : "text-paper"}`}>{e.what}</b> <span className="text-paper/80">in {e.where}</span>
              {e.text && <span className="block text-[13px] text-dust">{e.text}</span>}
            </span>
          </li>
        ))}
      </ol>
      <div className="grid grid-cols-[4.6rem_1fr] gap-x-3 gap-y-2 border-t border-paper/10 px-5 py-4 max-sm:hidden sm:px-6" aria-label="How the incident spread across services" role="img">
        {SPREAD.map(([svc, from, to]) => (
          <div key={svc} className="contents">
            <span className="font-mono text-[12px] leading-none text-dust">{svc}</span>
            <span className="relative h-2.5 self-center">
              <span className="absolute inset-y-0 rounded-full bg-ember/80" style={{ left: `${from}%`, right: `${100 - to}%` }} />
              {svc === "api" && <span className="absolute -inset-y-0.5 w-1 rounded-full bg-honey" style={{ left: "21%" }} />}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}
