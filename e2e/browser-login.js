import { expect } from "@playwright/test";

export async function loginWithPassword(page, username = "admin", password = "admin123") {
  await page.goto("/login", { waitUntil: "domcontentloaded" });
  await page.locator("#loginUsername").fill(username);
  await page.locator("#loginPassword").fill(password);
  const [response] = await Promise.all([
    page.waitForResponse((response) =>
      new URL(response.url()).pathname === "/api/login" && response.request().method() === "POST"),
    page.locator("#loginSubmit").click(),
  ]);
  expect(response.status(), `Password login for ${username}`).toBe(200);
  const result = await response.json();
  expect(result.code, `Password login for ${username}`).toBe(0);
  await page.waitForURL(/\/dashboard(?:$|[?#])/, { waitUntil: "domcontentloaded" });
}
