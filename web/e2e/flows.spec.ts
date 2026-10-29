import { expect, test, type Page } from "@playwright/test";

const DEMO = "http://localhost:7171";
const EMPTY = "http://localhost:7172";

/** Waits until the app shell has rendered (the router mounts it after the first route loads). */
async function ready(page: Page) {
  await expect(page.getByRole("navigation", { name: "Main" }).first()).toBeVisible();
}

test.describe("demo instance", () => {
  test("overview shows KPIs, volume chart and containers", async ({ page }) => {
    await page.goto(DEMO + "/");
    const kpis = page.getByLabel("Key metrics");
    await expect(kpis.getByText("Containers", { exact: true })).toBeVisible();
    await expect(kpis.getByText("lines/s")).toBeVisible();
    await expect(page.getByRole("figure", { name: "Log volume by level over time" })).toBeVisible();
    for (const name of ["api", "worker", "db", "cache", "gateway"]) {
      await expect(page.getByRole("navigation", { name: "Containers" }).getByText(name, { exact: true })).toBeVisible();
    }
  });

  test("live tail streams, pauses and opens context", async ({ page }) => {
    await page.goto(DEMO + "/logs?c=api");
    const grid = page.getByRole("grid", { name: "Live log stream" });
    const rows = grid.getByRole("row");
    await expect(rows.first()).toBeVisible();

    // new lines arrive while live
    const footer = page.locator("footer").filter({ hasText: "lines" });
    const count = async () => Number((await footer.getByText(/lines$/).first().innerText()).replace(/[^\d]/g, ""));
    const before = await count();
    await expect.poll(count, { timeout: 8000 }).toBeGreaterThan(before);

    // pause stops the view from growing
    await page.getByRole("button", { name: "Pause" }).click();
    await expect(footer.getByText(/Paused/)).toBeVisible();
    const paused = await count();
    await page.waitForTimeout(1500);
    expect(await count()).toBe(paused);
    await page.keyboard.press("Space");
    await expect(footer.getByText("Live", { exact: true })).toBeVisible();

    // context drawer
    await rows.nth(3).click();
    const drawer = page.getByRole("dialog");
    await expect(drawer.getByText("Surrounding lines")).toBeVisible();
    await expect(drawer.getByRole("radio", { name: "All containers" })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(drawer).toBeHidden();
  });

  test("explore search, field filter and query errors", async ({ page }) => {
    await page.goto(DEMO + "/explore");
    const input = page.getByLabel("Search query");
    await input.fill('container:api "request completed"');
    await input.press("Enter");
    await expect(page).toHaveURL(/q=container/);
    const results = page.getByRole("grid", { name: "Search results" });
    await expect(results.getByRole("row").first()).toContainText("request completed");
    await expect(page.getByText(/matching lines/)).toBeVisible();

    // clicking a field value adds a filter
    const fields = page.getByRole("complementary", { name: "Fields" });
    const method = fields.getByRole("button", { name: "method", exact: true });
    if ((await method.getAttribute("aria-expanded")) !== "true") await method.click();
    await fields.getByRole("button", { name: /^GET/ }).first().click();
    await expect(page).toHaveURL(/method%3AGET|method:GET/);

    // syntax errors are reported inline
    await input.fill("level:nope");
    await input.press("Enter");
    await expect(page.getByText(/unknown level/)).toBeVisible();
  });

  test("autocomplete suggests containers", async ({ page }) => {
    await page.goto(DEMO + "/explore");
    const input = page.getByLabel("Search query");
    await input.click();
    await input.pressSequentially("container:wo");
    const list = page.getByRole("listbox");
    await expect(list.getByRole("option", { name: /worker/ })).toBeVisible();
    await input.press("Tab");
    await expect(input).toHaveValue("container:worker ");
  });

  test("command palette navigates", async ({ page }) => {
    await page.goto(DEMO + "/");
    await ready(page);
    await page.keyboard.press("Control+K");
    const palette = page.getByRole("dialog");
    await palette.getByPlaceholder(/Search logs/).fill("level:error");
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/explore\?q=level%3Aerror|\/explore\?q=level:error/);
  });

  test("keyboard shortcuts and theme toggle", async ({ page }) => {
    await page.goto(DEMO + "/");
    await ready(page);
    await page.keyboard.press("g");
    await page.keyboard.press("l");
    await expect(page).toHaveURL(/\/logs/);
    await page.keyboard.press("?");
    await expect(page.getByRole("dialog", { name: "Keyboard shortcuts" })).toBeVisible();
    await page.keyboard.press("Escape");
    const dark = await page.evaluate(() => document.documentElement.classList.contains("dark"));
    await page.keyboard.press("t");
    await expect.poll(() => page.evaluate(() => document.documentElement.classList.contains("dark"))).toBe(!dark);
  });
});

test.describe("intelligence", () => {
  test("patterns map, table and drill-down", async ({ page }) => {
    await page.goto(DEMO + "/patterns");
    await expect(page.getByRole("figure", { name: "Pattern treemap" })).toBeVisible();
    const row = page.getByRole("row").filter({ hasText: "request completed" }).first();
    await expect(row).toBeVisible();
    await row.click();
    const detail = page.getByLabel("Pattern detail");
    await expect(detail.getByRole("button", { name: "View lines" })).toBeVisible();
    await detail.getByRole("button", { name: "View lines" }).click();
    await expect(page).toHaveURL(/q=template%3A\d+|q=template:\d+/);
    await expect(page.getByRole("grid", { name: "Search results" }).getByRole("row").first()).toBeVisible();

    await page.goto(DEMO + "/patterns?view=sunburst");
    await expect(page.getByRole("figure", { name: "Pattern sunburst" })).toBeVisible();
    await page.getByRole("button", { name: "Compare" }).click();
    await expect(page.getByText("What changed")).toBeVisible();
  });

  test("anomalies timeline and incident detail", async ({ page }) => {
    await page.goto(DEMO + "/anomalies");
    await expect(page.getByRole("figure", { name: "Anomaly timeline by container" })).toBeVisible();
    const card = page.locator('a[href^="/incidents/"]').first();
    await expect(card).toBeVisible();
    await card.click();
    await expect(page.getByText("What happened")).toBeVisible();
    await expect(page.getByRole("figure", { name: "Incident log volume" })).toBeVisible();
    await expect(page.getByText(/Error spike|Restart loop|OOM kill/).first()).toBeVisible();
  });

  test("channels and query rules with preview", async ({ page }) => {
    await page.goto(DEMO + "/alerts?tab=channels");
    await page.getByRole("button", { name: "New channel" }).click();
    const form = page.getByRole("dialog", { name: "New channel" });
    await form.getByRole("button", { name: "Webhook" }).click();
    await form.getByPlaceholder(/alerts on/).fill("e2e hook");
    await form.getByRole("textbox", { name: "URL", exact: true }).fill("http://127.0.0.1:9/hook");
    await form.getByRole("button", { name: "Add channel" }).click();
    await expect(page.getByRole("heading", { name: "e2e hook" })).toBeVisible();

    // a rule started from Explore carries its query and shows a replay of history
    await page.goto(DEMO + "/explore?q=container%3Aapi%20level%3A%3E%3Derror");
    await page.getByRole("button", { name: "Create alert" }).click();
    const builder = page.getByRole("dialog", { name: "New alert rule" });
    await expect(builder.getByLabel("Rule query")).toHaveValue("container:api level:>=error");
    await expect(builder.getByRole("figure", { name: "Rule preview over the last seven days" })).toBeVisible();
    await expect(builder.getByText(/Would (not )?have fired/)).toBeVisible();
    await builder.getByLabel("Rule name").fill("e2e api errors");
    await builder.getByRole("button", { name: /e2e hook/ }).click();
    await builder.getByRole("button", { name: "Create rule" }).click();
    await expect(page.getByRole("heading", { name: "e2e api errors" })).toBeVisible();
  });

  test("navigation shortcuts reach the new pages", async ({ page }) => {
    await page.goto(DEMO + "/");
    await ready(page);
    await page.keyboard.press("g");
    await page.keyboard.press("p");
    await expect(page).toHaveURL(/\/patterns/);
    await page.keyboard.press("g");
    await page.keyboard.press("a");
    await expect(page).toHaveURL(/\/anomalies/);
    await page.keyboard.press("g");
    await page.keyboard.press("r");
    await expect(page).toHaveURL(/\/alerts/);
  });
});

test.describe("accounts", () => {
  test("sign out, wrong password, sign back in", async ({ browser }) => {
    // a separate context so signing out does not end the shared session
    const ctx = await browser.newContext({ storageState: { cookies: [], origins: [] } });
    const page = await ctx.newPage();
    await page.goto(DEMO + "/");
    await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
    await page.getByLabel("Username").fill("admin");
    await page.getByLabel("Password", { exact: true }).fill("not the password");
    await page.getByRole("button", { name: "Sign in" }).click();
    await expect(page.getByRole("alert")).toContainText("Wrong username or password");
    await page.getByLabel("Password", { exact: true }).fill("e2e-admin-password");
    await page.getByRole("button", { name: "Sign in" }).click();
    await expect(page.getByLabel("Key metrics")).toBeVisible();
    await page.getByRole("button", { name: "Account: admin" }).click();
    await page.getByRole("menuitem", { name: "Sign out" }).click();
    await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
    await ctx.close();
  });

  test("admin adds a viewer, who gets read-only access", async ({ page, browser }) => {
    const name = `viewer${Date.now() % 100000}`;
    await page.goto(DEMO + "/settings?tab=users");
    await page.getByRole("button", { name: "Add user" }).click();
    const dialog = page.getByRole("dialog", { name: "Add user" });
    await dialog.getByLabel("Username").fill(name);
    await dialog.getByLabel("Initial password").fill("viewer-password-1");
    await dialog.getByRole("button", { name: "Add user" }).click();
    await expect(page.getByRole("dialog", { name: "User added" })).toBeVisible();
    await page.getByRole("button", { name: "Done" }).click();
    await expect(page.getByRole("row").filter({ hasText: name })).toBeVisible();

    const ctx = await browser.newContext({ storageState: { cookies: [], origins: [] } });
    const vp = await ctx.newPage();
    await vp.goto(DEMO + "/alerts");
    await vp.getByLabel("Username").fill(name);
    await vp.getByLabel("Password", { exact: true }).fill("viewer-password-1");
    await vp.getByRole("button", { name: "Sign in" }).click();
    await expect(vp.getByText(/Read-only/)).toBeVisible();
    await expect(vp.getByRole("button", { name: "New rule" })).toHaveCount(0);
    // the server enforces it too
    const res = await vp.request.post(DEMO + "/api/v1/alerts/rules", { data: { name: "x", kind: "anomaly" } });
    expect(res.status()).toBe(403);
    await ctx.close();
  });

  test("API tokens are shown once and work as bearer tokens", async ({ page, playwright }) => {
    await page.goto(DEMO + "/settings?tab=tokens");
    await page.getByPlaceholder(/prometheus/).fill("e2e scraper");
    await page.getByRole("button", { name: "Create token" }).click();
    const token = (await page.getByTestId("new-token").innerText()).trim();
    expect(token).toMatch(/^tbee_/);
    const anon = await playwright.request.newContext({ storageState: { cookies: [], origins: [] } });
    expect((await anon.get(DEMO + "/metrics")).status()).toBe(401);
    expect((await anon.get(DEMO + "/metrics", { headers: { Authorization: `Bearer ${token}` } })).status()).toBe(200);
    await anon.dispose();
  });
});

test.describe("empty instance", () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test("first-run setup, then connect Docker or start demo mode", async ({ page }) => {
    await page.goto(EMPTY + "/");
    await expect(page.getByRole("heading", { name: "Welcome to Tailbee" })).toBeVisible();
    await page.getByLabel("Setup code").fill("wrong-wrong");
    await page.getByLabel("Password", { exact: true }).fill("first-admin-password");
    await page.getByLabel("Confirm password").fill("first-admin-password");
    await page.getByRole("button", { name: "Create admin account" }).click();
    await expect(page.getByRole("alert")).toContainText("setup code is not right");
    await page.getByLabel("Setup code").fill("e2ese-tupcd");
    await page.getByRole("button", { name: "Create admin account" }).click();
    await expect(page.getByRole("heading", { name: "Connect Tailbee to Docker" })).toBeVisible();
    await expect(page.getByText("/var/run/docker.sock:/var/run/docker.sock:ro")).toBeVisible();
    await page.getByRole("button", { name: "Try demo mode" }).click();
    await expect(page.getByRole("button", { name: /^Demo/ })).toBeVisible();
    await expect(page.getByLabel("Key metrics")).toBeVisible();
  });
});
