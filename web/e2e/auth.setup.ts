import { expect, test as setup } from "@playwright/test";

export const ADMIN = { username: "admin", password: "e2e-admin-password" };
export const STORAGE = "e2e/.auth/admin.json";

// Signs in once through the real login page and stores the session cookie for the flows.
setup("sign in as admin", async ({ page }) => {
  await page.goto("http://localhost:7171/");
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("navigation", { name: "Main" }).first()).toBeVisible();
  await page.context().storageState({ path: STORAGE });
});
