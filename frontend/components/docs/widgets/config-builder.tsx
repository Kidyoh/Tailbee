"use client";

import { Check, Copy, Dices, Wand2 } from "lucide-react";
import { useMemo, useState, type ReactNode } from "react";

type Auth = "local" | "proxy" | "none";
type Out = "run" | "compose" | "env" | "yaml";

function randomKey(): string {
  const b = new Uint8Array(32);
  crypto.getRandomValues(b);
  return btoa(String.fromCharCode(...b));
}
function randomPassword(): string {
  const a = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789";
  const b = new Uint8Array(20);
  crypto.getRandomValues(b);
  return Array.from(b, (x) => a[x % a.length]).join("");
}

function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="text-[13px] font-semibold text-ink">{label}</span>
      {children}
      {hint && <span className="text-[12px] leading-snug text-muted">{hint}</span>}
    </label>
  );
}

const input = "rounded-lg border border-line bg-white px-3 py-2 text-[13.5px] text-ink outline-none focus:border-violet";

/** Builds a docker run command, a Compose file, an env file or a config.yaml from a few choices. */
export function ConfigBuilder() {
  const [port, setPort] = useState("7070");
  const [age, setAge] = useState("7d");
  const [size, setSize] = useState("5GB");
  const [auth, setAuth] = useState<Auth>("local");
  const [adminPw, setAdminPw] = useState("");
  const [publicUrl, setPublicUrl] = useState("");
  const [secret, setSecret] = useState("");
  const [proxies, setProxies] = useState("172.16.0.0/12");
  const [admins, setAdmins] = useState("");
  const [demo, setDemo] = useState(false);
  const [json, setJson] = useState(false);
  const [metricsPublic, setMetricsPublic] = useState(false);
  const [out, setOut] = useState<Out>("compose");
  const [copied, setCopied] = useState(false);

  const env = useMemo(() => {
    const e: [string, string][] = [];
    if (age !== "7d") e.push(["TAILBEE_RETENTION", age]);
    if (size !== "5GB") e.push(["TAILBEE_RETENTION_SIZE", size]);
    if (publicUrl) e.push(["TAILBEE_PUBLIC_URL", publicUrl]);
    if (auth !== "local") e.push(["TAILBEE_AUTH", auth]);
    if (auth === "local" && adminPw) e.push(["TAILBEE_ADMIN_PASSWORD", adminPw]);
    if (auth === "proxy") {
      e.push(["TAILBEE_TRUSTED_PROXIES", proxies]);
      if (admins) e.push(["TAILBEE_AUTH_PROXY_ADMINS", admins]);
    }
    if (secret) e.push(["TAILBEE_SECRET_KEY", secret]);
    if (demo) e.push(["TAILBEE_DEMO", "true"]);
    if (metricsPublic) e.push(["TAILBEE_METRICS_PUBLIC", "true"]);
    if (json) e.push(["TAILBEE_LOG_FORMAT", "json"]);
    return e;
  }, [age, size, publicUrl, auth, adminPw, proxies, admins, secret, demo, metricsPublic, json]);

  const text = useMemo(() => {
    const img = "ghcr.io/kidyoh/tailbee:latest";
    if (out === "run") {
      return [
        `docker run -d --name tailbee --restart unless-stopped \\`,
        `  -p ${port}:7070 \\`,
        `  -v /var/run/docker.sock:/var/run/docker.sock:ro \\`,
        `  -v tailbee-data:/data \\`,
        ...env.map(([k, v]) => `  -e ${k}=${/[\s"'$`\\]/.test(v) ? `'${v}'` : v} \\`),
        `  ${img}`,
      ].join("\n");
    }
    if (out === "env") return env.length ? env.map(([k, v]) => `${k}=${v}`).join("\n") : "# Nothing to set: every default fits.";
    if (out === "compose") {
      return [
        "services:",
        "  tailbee:",
        `    image: ${img}`,
        "    restart: unless-stopped",
        `    ports: ["${port}:7070"]`,
        "    volumes:",
        "      - /var/run/docker.sock:/var/run/docker.sock:ro",
        "      - tailbee-data:/data",
        ...(env.length ? ["    environment:", ...env.map(([k, v]) => `      ${k}: ${/^[\w./:-]+$/.test(v) && !/^(true|false|\d+)$/.test(v) ? v : JSON.stringify(v)}`)] : []),
        "    labels:",
        '      tailbee.ignore: "true"',
        "volumes:",
        "  tailbee-data:",
      ].join("\n");
    }
    const y: string[] = [`addr: ":7070"`];
    if (publicUrl) y.push(`public_url: ${publicUrl}`);
    if (json) y.push("log_format: json");
    y.push("retention:", `  max_age: ${age}`, `  max_size: ${size}`);
    if (demo) y.push("demo:", "  enabled: true");
    y.push("auth:", `  mode: ${auth}`);
    if (auth === "local" && adminPw) y.push(`  admin_password: "${adminPw}"`);
    if (metricsPublic) y.push("  metrics_public: true");
    if (auth === "proxy") {
      y.push(`  trusted_proxies: [${proxies.split(",").map((p) => `"${p.trim()}"`).join(", ")}]`);
      y.push("  proxy:", "    header: Remote-User", "    default_role: viewer", `    admins: [${admins ? admins.split(",").map((a) => `"${a.trim()}"`).join(", ") : ""}]`);
    }
    if (secret) y.push(`secret_key: "${secret}"`);
    return y.join("\n");
  }, [out, port, env, publicUrl, json, age, size, demo, auth, adminPw, metricsPublic, proxies, admins, secret]);

  return (
    <div className="not-prose my-8 overflow-hidden rounded-3xl border border-line shadow-[0_20px_50px_rgb(25_21_54/0.07)]">
      <div className="flex items-center gap-2 border-b border-line bg-mint/70 px-5 py-3 text-[13px] font-semibold text-mint-ink">
        <Wand2 className="size-4" /> Configuration builder
        <span className="font-normal text-muted">· only settings that differ from the defaults are written</span>
      </div>
      <div className="grid grid-cols-1">
        <div className="grid grid-cols-1 gap-4 p-5 sm:grid-cols-2 md:grid-cols-3">
          <Field label="Port on the host">
            <input className={input} value={port} onChange={(e) => setPort(e.target.value.replace(/\D/g, "").slice(0, 5))} inputMode="numeric" />
          </Field>
          <Field label="Public URL" hint="For links in alerts, e.g. https://logs.example.com">
            <input className={input} value={publicUrl} onChange={(e) => setPublicUrl(e.target.value.trim())} placeholder="optional" />
          </Field>
          <Field label="Keep logs for">
            <select className={input} value={age} onChange={(e) => setAge(e.target.value)}>
              {["1d", "3d", "7d", "14d", "30d", "90d"].map((v) => (
                <option key={v}>{v}</option>
              ))}
            </select>
          </Field>
          <Field label="Disk cap">
            <select className={input} value={size} onChange={(e) => setSize(e.target.value)}>
              {["1GB", "5GB", "10GB", "25GB", "50GB", "100GB"].map((v) => (
                <option key={v}>{v}</option>
              ))}
            </select>
          </Field>
          <div className="sm:col-span-2 md:col-span-3">
            <span className="text-[13px] font-semibold text-ink">Sign-in</span>
            <div className="mt-1.5 grid grid-cols-3 gap-1 rounded-xl bg-soft p-1 text-[13px]">
              {(
                [
                  ["local", "Accounts"],
                  ["proxy", "Reverse proxy"],
                  ["none", "Off"],
                ] as const
              ).map(([v, l]) => (
                <button key={v} type="button" onClick={() => setAuth(v)} className={`rounded-lg py-1.5 font-medium ${auth === v ? "bg-white text-ink shadow-sm" : "text-muted"}`}>
                  {l}
                </button>
              ))}
            </div>
            <p className="mt-1.5 text-[12px] text-muted">
              {auth === "local" && "Accounts stored in Tailbee. Leave the password empty to claim the instance with the setup code from its log."}
              {auth === "proxy" && "Authelia, Authentik or oauth2-proxy signs users in and passes Remote-User."}
              {auth === "none" && "No sign-in at all. Only behind another gateway: anyone who reaches the port can use Tailbee."}
            </p>
          </div>
          {auth === "local" && (
            <Field label="Admin password" hint="Optional. Creates the admin account on first start.">
              <span className="flex gap-1.5">
                <input className={`${input} min-w-0 flex-1 font-mono`} value={adminPw} onChange={(e) => setAdminPw(e.target.value)} placeholder="use the setup code" />
                <button type="button" onClick={() => setAdminPw(randomPassword())} aria-label="Generate a password" className="flex size-10 items-center justify-center rounded-lg border border-line hover:bg-soft">
                  <Dices className="size-4" />
                </button>
              </span>
            </Field>
          )}
          {auth === "proxy" && (
            <>
              <Field label="Trusted proxy addresses" hint="The proxy's address or network (CIDR).">
                <input className={`${input} font-mono`} value={proxies} onChange={(e) => setProxies(e.target.value)} />
              </Field>
              <Field label="Always-admin users" hint="Comma-separated usernames.">
                <input className={input} value={admins} onChange={(e) => setAdmins(e.target.value)} placeholder="alice, bob" />
              </Field>
            </>
          )}
          <Field label="Secret key" hint="Keeps alert credentials' key out of the data volume.">
            <span className="flex gap-1.5">
              <input className={`${input} min-w-0 flex-1 font-mono text-[12px]`} value={secret} onChange={(e) => setSecret(e.target.value)} placeholder="generated secret.key" />
              <button type="button" onClick={() => setSecret(randomKey())} aria-label="Generate a key" className="flex size-10 items-center justify-center rounded-lg border border-line hover:bg-soft">
                <Dices className="size-4" />
              </button>
            </span>
          </Field>
          <div className="flex flex-col gap-2 sm:col-span-2 md:col-span-3">
            {(
              [
                [demo, setDemo, "Demo mode", "simulated services with an incident every 10 minutes"],
                [metricsPublic, setMetricsPublic, "Public /metrics", "Prometheus can scrape without a token"],
                [json, setJson, "JSON logs", "Tailbee's own logs as JSON"],
              ] as const
            ).map(([v, set, l, h]) => (
              <label key={l} className="flex cursor-pointer items-center gap-2.5 text-[13.5px]">
                <input type="checkbox" checked={v} onChange={(e) => set(e.target.checked)} className="size-4 accent-[#5b3df5]" />
                <span className="font-medium text-ink">{l}</span>
                <span className="text-muted">· {h}</span>
              </label>
            ))}
          </div>
        </div>
        <div className="flex min-w-0 flex-col border-t border-line bg-ink">
          <div className="flex items-center gap-1 border-b border-white/10 px-3 pt-2">
            {(
              [
                ["compose", "Compose"],
                ["run", "docker run"],
                ["env", ".env"],
                ["yaml", "config.yaml"],
              ] as const
            ).map(([v, l]) => (
              <button key={v} type="button" onClick={() => setOut(v)} className={`shrink-0 whitespace-nowrap rounded-t-md px-3 py-1.5 text-[12.5px] font-medium ${out === v ? "bg-white/10 text-white" : "text-[#b7b3cf] hover:text-white"}`}>
                {l}
              </button>
            ))}
            <button
              type="button"
              onClick={() => {
                void navigator.clipboard?.writeText(text);
                setCopied(true);
                setTimeout(() => setCopied(false), 1500);
              }}
              className="ml-auto inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-[12.5px] text-[#b7b3cf] hover:text-white"
            >
              {copied ? <Check className="size-3.5 text-[#8fe3a6]" /> : <Copy className="size-3.5" />} Copy
            </button>
          </div>
          <pre className="!my-0 max-h-[26rem] flex-1 overflow-auto !px-4 !py-4 font-mono text-[12.5px] leading-6 text-[#e9e7f5]">{text}</pre>
        </div>
      </div>
    </div>
  );
}
