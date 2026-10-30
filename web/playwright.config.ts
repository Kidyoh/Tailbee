import { defineConfig, devices } from "@playwright/test";

// E2E tests run against the real Go binary (with the UI embedded): one instance in demo
// mode, one empty instance for first-run flows. Build first: `make build`.
const bin = process.env.TAILBEE_BIN ?? "../bin/tailbee";
// In CI, `npx playwright install chromium` provides the browser; locally an existing
// Chromium can be used via PLAYWRIGHT_CHROMIUM.
const chromium = process.env.PLAYWRIGHT_CHROMIUM ?? (process.env.CI ? undefined : process.env.PLAYWRIGHT_BROWSERS_PATH ? "/opt/pw-browsers/chromium-1194/chrome-linux/chrome" : undefined);

export default defineConfig({
  testDir: "e2e",
  timeout: 30_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  retries: process.env.CI ? 1 : 0,
  reporter: [["list"]],
  use: {
    trace: "retain-on-failure",
    ...devices["Desktop Chrome"],
    viewport: { width: 1440, height: 900 },
    launchOptions: chromium ? { executablePath: chromium } : {},
  },
  projects: [
    { name: "setup", testMatch: /auth\.setup\.ts/ },
    { name: "flows", dependencies: ["setup"], use: { storageState: "e2e/.auth/admin.json" } },
  ],
  webServer: [
    {
      command: `rm -rf /tmp/tailbee-e2e-demo && TAILBEE_ADDR=:7171 TAILBEE_DATA_DIR=/tmp/tailbee-e2e-demo TAILBEE_DEMO=1 TAILBEE_DEMO_BACKFILL=40m TAILBEE_DOCKER=false TAILBEE_ADMIN_PASSWORD=e2e-admin-password ${bin}`,
      url: "http://localhost:7171/healthz",
      reuseExistingServer: false,
    },
    {
      command: `rm -rf /tmp/tailbee-e2e-empty && TAILBEE_ADDR=:7172 TAILBEE_DATA_DIR=/tmp/tailbee-e2e-empty TAILBEE_DOCKER=false TAILBEE_SETUP_CODE=E2ESE-TUPCD ${bin}`,
      url: "http://localhost:7172/healthz",
      reuseExistingServer: false,
    },
  ],
});
