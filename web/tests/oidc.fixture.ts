import { expect, type Page } from "@playwright/test";
import type { Workspace } from "../src/lib/workspace/api";

export async function signIn(page: Page, email: string, password: string, invited = false) {
  if (invited) {
    await expect(page).toHaveURL(/\/workspace$/);
    await page.getByRole("button", { name: "Anmelden und Einladung annehmen" }).click();
  } else {
    await page.getByRole("link", { name: "Anmelden", exact: true }).click();
  }
  await page.locator("input[name=login]").fill(email);
  await page.locator("input[name=password]").fill(password);
  const response = page.waitForResponse(
    (res) => new URL(res.url()).pathname === "/api/workspace" && res.ok(),
  );
  await page.getByRole("button", { name: /log ?in/i }).click();
  await expect(page.getByText(email, { exact: true })).toBeVisible();
  return (await (await response).json()) as Workspace;
}
