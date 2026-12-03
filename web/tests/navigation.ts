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

const catalogKinds: Record<string, [string, string]> = {
  system_type: ["kataloge", "Anlagentyp"],
  system_part: ["kataloge", "Anlagenteil"],
  device_type: ["kataloge", "Apparat"],
  state_text: ["kataloge", "Zustandstext"],
  unit: ["kataloge", "Einheit"],
  alarm_type: ["alarme", "Alarmtyp"],
  alarm_definition: ["alarme", "Alarmdefinition"],
  alarm_field: ["alarme", "Alarmfeld"],
  notification_class: ["alarme", "Meldeklasse"],
};

/** Opens the master data tab of a catalogue kind. */
export async function openCatalogKind(page: Page, kind: string) {
  const [area] = catalogKinds[kind];
  await page.goto("/stammdaten/" + area + "?tab=" + kind);
  await expect(page.getByRole("status").filter({ hasText: "geladen" })).toHaveCount(0);
}

/** Opens the creation sheet of a catalogue kind and enters the name. */
export async function createCatalogEntry(page: Page, kind: string, name: string) {
  await openCatalogKind(page, kind);
  await page
    .getByRole("button", { name: catalogKinds[kind][1] + " erstellen", exact: true })
    .click();
  const form = page.getByRole("form", { name: "Eintrag bearbeiten" });
  await form.getByLabel("Name", { exact: true }).fill(name);
  return form;
}

/** Opens the grid's view menu and switches on a column group. */
export async function showColumns(page: Page, name: string) {
  const option = page.getByLabel(name);
  if (!(await option.isVisible())) await page.getByRole("button", { name: "Ansicht" }).click();
  await option.check();
  await page.keyboard.press("Escape");
}
