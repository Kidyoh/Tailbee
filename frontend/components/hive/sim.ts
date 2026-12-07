// A small simulated shop for the landing page: services, realistic log lines and the search
// syntax Tailbee uses, so visitors can play with the real ideas without installing anything.

export type Level = "debug" | "info" | "warn" | "error";
export const LEVELS: Level[] = ["debug", "info", "warn", "error"];

export interface Line {
  id: number;
  ts: number; // ms
  svc: string;
  level: Level;
  msg: string;
  status?: number;
  latency?: number;
}

/** The services in the hive, in honeycomb order. */
export const SERVICES = ["gateway", "api", "worker", "db", "cache", "auth", "search", "mailer", "billing", "cdn", "queue", "cron", "web", "admin"];

/** Which cells sit next to each other, so an incident spreads to neighbours. */
export const NEIGHBOURS: Record<string, string[]> = {
  gateway: ["api", "auth", "web"],
  api: ["db", "cache", "worker", "gateway"],
  worker: ["queue", "db", "mailer"],
  db: ["api", "worker", "billing"],
  cache: ["api", "search"],
  auth: ["gateway", "api", "db"],
  search: ["cache", "api"],
  mailer: ["worker", "queue"],
  billing: ["db", "api", "queue"],
  cdn: ["web", "gateway"],
  queue: ["worker", "billing", "cron"],
  cron: ["queue", "worker"],
  web: ["gateway", "cdn", "api"],
  admin: ["api", "auth"],
};

/** Deterministic random numbers, so every visitor sees the same sample data. */
export function rng(seed: number) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const ROUTES = ["/v1/cart", "/v1/products", "/v1/checkout", "/v1/orders", "/v1/users/me", "/v1/search"];
const JOBS = ["email.receipt", "payment.capture", "invoice.render", "search.reindex", "image.thumbnail"];

type Gen = (r: () => number) => Omit<Line, "id" | "ts" | "svc">;
const pick = <T,>(r: () => number, xs: T[]) => xs[Math.floor(r() * xs.length)]!;
const ip = (r: () => number) => `203.0.113.${Math.floor(r() * 250) + 2}`;
const rid = (r: () => number) => Math.floor(r() * 0xffffff).toString(16).padStart(6, "0");

const NORMAL: Record<string, Gen> = {
  gateway: (r) => {
    const status = r() < 0.03 ? 404 : 200;
    const latency = Math.round(8 + r() * 60);
    return { level: status >= 400 ? "warn" : "info", msg: `${ip(r)} "GET ${pick(r, ROUTES)}" ${status} ${latency}ms`, status, latency };
  },
  api: (r) => {
    const slow = r() < 0.08;
    const latency = Math.round(slow ? 400 + r() * 900 : 6 + r() * 40);
    return { level: slow ? "warn" : "info", msg: `${r() < 0.3 ? "POST" : "GET"} ${pick(r, ROUTES)} 200 ${latency}ms request_id=${rid(r)}`, status: 200, latency };
  },
  worker: (r) => (r() < 0.1 ? { level: "warn", msg: `retrying job ${pick(r, JOBS)} (${Math.floor(r() * 3) + 2}/5)` } : { level: "info", msg: `job ${pick(r, JOBS)} done in ${Math.round(80 + r() * 600)}ms` }),
  db: (r) =>
    r() < 0.12
      ? { level: "warn", msg: `duration: ${Math.round(900 + r() * 1500)} ms statement: SELECT * FROM orders WHERE user_id = $1`, latency: Math.round(900 + r() * 1500) }
      : { level: "info", msg: `checkpoint complete: wrote ${Math.floor(r() * 900) + 50} buffers` },
  cache: (r) => ({ level: "info", msg: `hit ratio 0.9${Math.floor(r() * 9)} · ${Math.floor(r() * 50) + 20}k keys` }),
  auth: (r) => (r() < 0.06 ? { level: "warn", msg: `login failed for user_${Math.floor(r() * 900) + 100}: bad password` } : { level: "info", msg: `session issued for user_${Math.floor(r() * 900) + 100}` }),
  search: (r) => ({ level: "info", msg: `query "${pick(r, ["shoes", "hoodie", "mug", "lamp"])}" ${Math.floor(r() * 40)} hits in ${Math.round(3 + r() * 30)}ms` }),
  mailer: (r) => ({ level: "info", msg: `sent receipt to user_${Math.floor(r() * 900) + 100}@example.com` }),
  billing: (r) => ({ level: "info", msg: `charged order #${Math.floor(r() * 90000) + 10000} €${(r() * 120 + 5).toFixed(2)}` }),
  cdn: (r) => ({ level: "debug", msg: `HIT /static/app.${rid(r)}.js` }),
  queue: (r) => ({ level: "debug", msg: `depth=${Math.floor(r() * 30)} consumers=4` }),
  cron: (r) => ({ level: "info", msg: `ran ${pick(r, ["cleanup.sessions", "report.daily", "sitemap.build"])} in ${Math.round(r() * 2000)}ms` }),
  web: (r) => ({ level: "info", msg: `rendered ${pick(r, ["/", "/shop", "/cart", "/account"])} in ${Math.round(20 + r() * 90)}ms` }),
  admin: (r) => ({ level: "info", msg: `admin ${pick(r, ["viewed orders", "exported report", "updated stock"])}` }),
};

/** What a broken service says. */
const BROKEN: Record<string, string[]> = {
  api: ['pq: too many connections for role "shop"', "POST /v1/checkout 500 — upstream timeout after 5000ms", "panic: runtime error: index out of range [3] with length 3"],
  db: ["FATAL: remaining connection slots are reserved for superuser", "could not serialize access due to concurrent update", "out of shared memory"],
  worker: ["job payment.capture failed: context deadline exceeded", "fatal error: runtime: out of memory", "lost connection to queue, reconnecting"],
  cache: ["OOM command not allowed when used memory > 'maxmemory'", "MISCONF errors writing to disk", "connection reset by peer"],
  gateway: ["upstream timed out (110) while reading response header", "no live upstreams while connecting to upstream", "502 Bad Gateway"],
};
const brokenFor = (svc: string) => BROKEN[svc] ?? [`${svc}: unhandled exception — connection refused`, `${svc}: health check failed (3/3)`, `${svc}: request failed with status 500`];

/** One line from a service, broken or not. */
export function lineFor(svc: string, r: () => number, broken = false): Omit<Line, "id" | "ts"> {
  if (broken && r() < 0.75) return { svc, level: "error", msg: pick(r, brokenFor(svc)), status: 500 };
  return { svc, ...NORMAL[svc]!(r) };
}

/** A fixed half hour of history with one incident in it, for the query playground. */
export function sampleHistory(now: number, n = 300): Line[] {
  const r = rng(42);
  const span = 30 * 60_000;
  const out: Line[] = [];
  for (let i = 0; i < n; i++) {
    const ts = now - span + (span * i) / n;
    const t = i / n;
    const incident = t > 0.62 && t < 0.76; // db runs out of connections around minute 19-23; api and worker follow
    const svc = incident && r() < 0.8 ? pick(r, ["api", "api", "db", "worker"]) : pick(r, SERVICES.slice(0, 7));
    out.push({ id: i, ts, ...lineFor(svc, r, incident && (svc === "api" || svc === "db" || svc === "worker")) });
  }
  return out.reverse();
}

// ---- the query language (a subset of Tailbee's) ----

export interface Term {
  neg: boolean;
  field?: string;
  op?: ">=" | "<=" | ">" | "<" | "=";
  value: string;
}

const FIELDS: Record<string, string> = { level: "level", container: "svc", service: "svc", svc: "svc", status: "status", latency_ms: "latency", latency: "latency", ms: "latency" };

/** Splits a query into terms: field:value (with >=, >, <=, <), "phrases", words, -negations. */
export function parse(q: string): { terms: Term[]; error?: string } {
  const terms: Term[] = [];
  const re = /(-)?(?:([a-z_]+):(>=|<=|>|<|=)?("[^"]*"|\S+)|"([^"]*)"|(\S+))/gi;
  let m: RegExpExecArray | null;
  while ((m = re.exec(q))) {
    const neg = !!m[1];
    if (m[2]) {
      const key = m[2].toLowerCase();
      if (!(key in FIELDS)) return { terms, error: `Unknown field "${key}". Try level, container, status or latency_ms.` };
      terms.push({ neg, field: FIELDS[key], op: (m[3] as Term["op"]) || "=", value: m[4]!.replace(/^"|"$/g, "").toLowerCase() });
    } else if (m[5] !== undefined) {
      terms.push({ neg, value: m[5].toLowerCase() });
    } else if (m[6]) {
      terms.push({ neg, value: m[6].toLowerCase() });
    }
  }
  return { terms };
}

const LEVEL_RANK: Record<string, number> = { debug: 0, info: 1, warn: 2, warning: 2, error: 3, fatal: 4 };

function cmp(a: number, op: Term["op"], b: number) {
  switch (op) {
    case ">=":
      return a >= b;
    case "<=":
      return a <= b;
    case ">":
      return a > b;
    case "<":
      return a < b;
    default:
      return a === b;
  }
}

export function matches(l: Line, terms: Term[]): boolean {
  for (const t of terms) {
    let ok: boolean;
    if (!t.field) ok = l.msg.toLowerCase().includes(t.value) || l.svc.includes(t.value);
    else if (t.field === "level") ok = cmp(LEVEL_RANK[l.level]!, t.op, LEVEL_RANK[t.value] ?? -1);
    else if (t.field === "svc") ok = l.svc === t.value;
    else {
      const v = t.field === "status" ? l.status : l.latency;
      const want = Number(t.value);
      ok = v !== undefined && Number.isFinite(want) && cmp(v, t.op, want);
    }
    if (ok === t.neg) return false;
  }
  return true;
}

/** Words to highlight in a matching line. */
export function highlights(terms: Term[]): string[] {
  return terms.filter((t) => !t.neg && !t.field && t.value.length > 1).map((t) => t.value);
}

export const LEVEL_COLOR: Record<Level, string> = { debug: "#9a96b3", info: "#7cc4ff", warn: "#ffd43b", error: "#ff7a5c" };
