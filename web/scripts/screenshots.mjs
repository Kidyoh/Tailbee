// Captures every page in dark and light themes into docs/screenshots.
// Usage: node scripts/screenshots.mjs [baseURL] [only-name-filter]
// Set EMPTY_URL to a fresh instance with no containers (started with
// TAILBEE_SETUP_CODE=SCREE-NSHOT) to capture the setup page and the empty state too.
// TAILBEE_USER / TAILBEE_PASSWORD sign in to the main instance (default admin / demo-password).
import { chromium } from "@playwright/test";
import { mkdirSync } from "node:fs";

const base = process.argv[2] ?? "http://localhost:7070";
const only = process.argv[3];
const out = new URL("../../docs/screenshots/", import.meta.url).pathname;
mkdirSync(out, { recursive: true });

const pages = [
  { name: "overview", path: "/", wait: "Fleet" },
  { name: "patterns", path: "/patterns?view=treemap", wait: "Pattern map" },
  { name: "patterns-sunburst", path: "/patterns?view=sunburst", wait: "Pattern sunburst" },
  { name: "patterns-compare", path: "/patterns?compare=true", wait: "What changed" },
  { name: "anomalies", path: "/anomalies", wait: "Timeline" },
  { name: "incident", path: "/incidents/{incident}", wait: "What happened" },
  { name: "alerts-rules", path: "/alerts?tab=rules", wait: "Alerts" },
  { name: "alerts-builder", path: "/alerts?tab=rules&newQuery=container%3Aapi%20level%3A%3E%3Derror", wait: "Would" },
  { name: "alerts-channels", path: "/alerts?tab=channels", wait: "Alerts" },
  { name: "alerts-history", path: "/alerts?tab=history", wait: "Notifications" },
  { name: "explore", path: "/explore?q=level%3A%3E%3Dwarn", wait: "Explore" },
  { name: "live-logs", path: "/logs", wait: "Live" },
  { name: "live-logs-split", path: "/logs?c=api,worker&split=true", wait: "Live" },
  { name: "command-palette", path: "/", wait: "Fleet", act: async (page) => page.keyboard.press("Control+K"), viewportOnly: true },
  {
    name: "context-drawer",
    path: "/explore?q=level%3Aerror",
    wait: "matching lines",
    act: async (page) => page.getByRole("grid", { name: "Search results" }).getByRole("row").nth(2).click(),
    viewportOnly: true,
  },
  { name: "settings-account", path: "/settings?tab=account", wait: "Sessions" },
  { name: "settings-tokens", path: "/settings?tab=tokens", wait: "Your tokens" },
  { name: "settings-users", path: "/settings?tab=users", wait: "Add user" },
  { name: "login", path: "/", wait: "Sign in", anonymous: true, viewportOnly: true },
  ...(process.env.EMPTY_URL
    ? [
        { name: "empty-state", path: "/", base: process.env.EMPTY_URL, wait: "Connect Tailbee", viewportOnly: true },
      ]
    : []),
];
const USER = process.env.TAILBEE_USER ?? "admin";
const PASSWORD = process.env.TAILBEE_PASSWORD ?? "demo-password";

const MOBILE = ["overview", "anomalies", "patterns", "live-logs", "incident", "login"];

const login = await fetch(`${base}/api/v1/auth/login`, {
  method: "POST",
  headers: { "content-type": "application/json" },
  body: JSON.stringify({ username: USER, password: PASSWORD }),
});
if (!login.ok) throw new Error(`login failed (${login.status}); set TAILBEE_USER / TAILBEE_PASSWORD`);
const cookie = login.headers.get("set-cookie").split(";")[0];
const incidents = await (await fetch(`${base}/api/v1/incidents`, { headers: { cookie } })).json();
const incident = (incidents ?? []).find((i) => i.title && i.anomalies > 3) ?? incidents?.[0];

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || undefined });

// The setup page exists only until the instance is claimed: capture it in both themes,
// then create the account so the empty state can be captured signed in.
if (process.env.EMPTY_URL && (!only || "setup-dark setup-light".includes(only))) {
  for (const theme of ["dark", "light"]) {
    const ctx = await browser.newContext({ viewport: { width: 1600, height: 1000 }, colorScheme: theme });
    await ctx.addInitScript((t) => localStorage.setItem("tailbee-theme", t), theme);
    const pg = await ctx.newPage();
    await pg.goto(process.env.EMPTY_URL + "/");
    await pg.getByText("Welcome to Tailbee").first().waitFor({ timeout: 15000 }).catch(() => {});
    await pg.waitForTimeout(1500);
    await pg.screenshot({ path: `${out}setup-${theme}.png` });
    console.log("saved", `setup-${theme}`);
    await ctx.close();
  }
}
if (process.env.EMPTY_URL) {
  const res = await fetch(`${process.env.EMPTY_URL}/api/v1/auth/setup`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ code: "SCREE-NSHOT", username: USER, password: PASSWORD }),
  });
  if (!res.ok && res.status !== 409) throw new Error(`setup failed: ${res.status}`);
}
for (const theme of ["dark", "light"]) {
  for (const mobile of [false, true]) {
    const ctx = await browser.newContext({
      viewport: mobile ? { width: 390, height: 844 } : { width: 1600, height: 1000 },
      deviceScaleFactor: mobile ? 2 : 1,
      colorScheme: theme,
    });
    await ctx.addInitScript((t) => {
      localStorage.setItem("tailbee-theme", t);
      localStorage.setItem("tailbee-time-range", JSON.stringify({ state: { range: { kind: "relative", preset: "1h" } }, version: 0 }));
    }, theme);
    const anonCtx = await browser.newContext({ viewport: mobile ? { width: 390, height: 844 } : { width: 1600, height: 1000 }, deviceScaleFactor: mobile ? 2 : 1, colorScheme: theme });
    await anonCtx.addInitScript((t) => localStorage.setItem("tailbee-theme", t), theme);
    const signIn = async (url) => {
      const r = await ctx.request.post(`${url}/api/v1/auth/login`, { data: { username: USER, password: PASSWORD } });
      if (!r.ok()) throw new Error(`login to ${url} failed: ${r.status()}`);
    };
    await signIn(base);
    const page = await ctx.newPage();
    const anonPage = await anonCtx.newPage();
    for (const p of mobile ? pages.filter((p) => MOBILE.includes(p.name)) : pages) {
      const name = `${mobile ? "mobile-" : ""}${p.name}-${theme}`;
      if (only && !name.includes(only)) continue;
      if (p.name === "empty-state") await signIn(p.base);
      const pg = p.anonymous ? anonPage : page;
      await pg.goto((p.base ?? base) + p.path.replace("{incident}", String(incident?.id ?? 1)));
      await pg.getByText(p.wait, { exact: false }).first().waitFor({ timeout: 15000 }).catch(() => {});
      await pg.waitForTimeout(1500);
      if (p.act) {
        await p.act(pg);
        await pg.waitForTimeout(800);
      }
      if (!mobile && !p.viewportOnly) {
        // The app scrolls inside <main>: scroll through it so lazy panels mount, then grow
        // the viewport to the content height so the capture shows the whole page.
        const h = await pg.evaluate(async () => {
          const main = document.querySelector("main");
          if (!main) return 0;
          for (let y = 0; y < main.scrollHeight; y += 500) {
            main.scrollTo(0, y);
            await new Promise((r) => setTimeout(r, 120));
          }
          main.scrollTo(0, 0);
          return main.scrollHeight + 48;
        });
        if (h > 1000) await pg.setViewportSize({ width: 1600, height: Math.min(h, 4000) });
      }
      await pg.waitForTimeout(1500);
      await pg.screenshot({ path: `${out}${name}.png` });
      if (!mobile) await pg.setViewportSize({ width: 1600, height: 1000 });
      console.log("saved", name);
    }
    await ctx.close();
    await anonCtx.close();
  }
}
await browser.close();
