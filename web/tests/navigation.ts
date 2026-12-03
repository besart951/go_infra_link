import { expect, type Page } from "@playwright/test";

/** Opens a project area from the project tab bar and waits for it to become current. */
export async function projectTab(page: Page, name: string) {
  const tabs = page.getByRole("navigation", { name: "Projektbereiche" });
  await tabs.getByRole("link", { name, exact: true }).click();
  await expect(tabs.getByRole("link", { name, exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );
}

/** Opens a sidebar destination; narrow layouts first open the navigation drawer. */
export async function sidebarLink(page: Page, name: string) {
  const target = page
    .getByRole("navigation", { name: "Navigation", exact: true })
    .getByRole("link", { name, exact: true });
  if (!(await target.isVisible()))
    await page.getByRole("button", { name: "Navigation umschalten" }).click();
  await target.click();
}
