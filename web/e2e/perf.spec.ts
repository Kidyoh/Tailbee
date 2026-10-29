import { expect, test } from "@playwright/test";

// Performance checks (run with: npx playwright test perf). Not part of the default CI flow
// because timings depend on the machine.
test.skip(!process.env.TAILBEE_PERF, "set TAILBEE_PERF=1 to run performance checks");

const DEMO = "http://localhost:7171";
const LINES = 100_000;

function syntheticStream(): string {
  const entries = [];
  const t0 = Date.now() - LINES * 10;
  const containers = ["api", "worker", "db", "cache", "gateway"];
  const levels = ["info", "info", "info", "debug", "warn", "error"];
  for (let i = 0; i < LINES; i++) {
    const json = i % 3 === 0;
    const message = json
      ? `{"level":"info","msg":"request completed","route":"/api/orders/${i}","status":200,"duration_ms":${(i % 97) + 0.5},"request_id":"r${i}"}`
      : `\u001b[36mINFO\u001b[0m line ${i} worker processed job id=job_${i} in ${i % 300}ms`;
    entries.push({
      id: i + 1,
      ts: new Date(t0 + i * 10).toISOString(),
      sourceId: (i % 5) + 1,
      container: containers[i % 5],
      stream: "stdout",
      level: levels[i % levels.length],
      message,
      ...(json ? { fields: { level: "info", msg: "request completed", route: `/api/orders/${i}`, status: "200" } } : {}),
    });
  }
  return `event: logs\ndata: ${JSON.stringify({ entries, backfill: true })}\n\n`;
}

test("live view scrolls 100k lines at 60fps", async ({ page }) => {
  test.setTimeout(120_000);
  const body = syntheticStream();
  await page.route("**/api/v1/stream/logs**", (route) =>
    route.fulfill({ status: 200, headers: { "content-type": "text/event-stream", "cache-control": "no-cache" }, body }),
  );
  await page.goto(DEMO + "/logs");
  const grid = page.getByRole("grid", { name: "Live log stream" });
  await expect(grid).toHaveAttribute("aria-rowcount", String(LINES), { timeout: 30_000 });

  const stats = await grid.evaluate(async (el) => {
    const frames: number[] = [];
    let last = performance.now();
    const start = last;
    el.scrollTop = 0;
    await new Promise<void>((resolve) => {
      const step = (now: number) => {
        frames.push(now - last);
        last = now;
        el.scrollTop += 120; // ~5 rows per frame, continuous scrolling
        if (now - start < 4000) requestAnimationFrame(step);
        else resolve();
      };
      requestAnimationFrame(step);
    });
    frames.shift();
    frames.sort((a, b) => a - b);
    const p = (q: number) => frames[Math.min(frames.length - 1, Math.floor(frames.length * q))]!;
    return { frames: frames.length, p50: p(0.5), p95: p(0.95), avgFps: 1000 / (frames.reduce((a, b) => a + b, 0) / frames.length), domRows: el.querySelectorAll("[role=row]").length };
  });
  console.log(`100k-line scroll: ${stats.frames} frames, avg ${stats.avgFps.toFixed(1)} fps, p50 ${stats.p50.toFixed(1)} ms, p95 ${stats.p95.toFixed(1)} ms, ${stats.domRows} rows in DOM`);
  expect(stats.domRows).toBeLessThan(150);
  expect(stats.p95).toBeLessThan(20);
});
