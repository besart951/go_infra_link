import { expect, test } from "@playwright/test";
import type { Workspace } from "../src/lib/workspace/api";
import { projectTab } from "./navigation";

const workspace: Workspace = {
  tenants: [{ id: "firma", name: "Planungsbüro Birke" }],
  tenantId: "firma",
  projects: [{ id: "raum", name: "Technikraum", role: "owner", canWrite: true }],
  projectId: "raum",
  email: "planung@example.test",
};

test("führt Projektbereiche in einer Reiterleiste und die Seitenleiste in festen Gruppen", async ({
  page,
}) => {
  await page.route("**/api/workspace", (route) => route.fulfill({ json: workspace }));
  await page.goto("/workspace?project=raum");
  const tabs = page.getByRole("navigation", { name: "Projektbereiche" });
  await expect(tabs.getByRole("link")).toHaveText([
    "Struktur",
    "Feldgeräte",
    "Gerätezuordnungen",
    "Objektvorlagen",
    "Beteiligte",
    "Excel",
    "Historie",
  ]);
  await expect(tabs.getByRole("link", { name: "Feldgeräte" })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(page.getByRole("navigation", { name: "Projektbereiche" })).toHaveCount(1);

  const sidebar = page.getByRole("navigation", { name: "Navigation", exact: true });
  if (!(await sidebar.isVisible()))
    await page.getByRole("button", { name: "Navigation umschalten" }).click();
  for (const group of ["Projekte", "Anlagen", "Vorlagen", "Stammdaten", "Werkzeuge"])
    await expect(sidebar.getByText(group, { exact: true })).toBeVisible();
  await page.keyboard.press("Escape");

  await projectTab(page, "Beteiligte");
  await expect(page).toHaveURL(/\/workspace\?project=raum&bereich=beteiligte$/);
  await expect(page.getByRole("heading", { name: "Person einladen" })).toBeVisible();
  await page.reload();
  await expect(tabs.getByRole("link", { name: "Beteiligte" })).toHaveAttribute(
    "aria-current",
    "page",
  );
});

test("öffnet frühere Projektzugriff-Links im Reiter Beteiligte", async ({ page }) => {
  await page.route("**/api/workspace", (route) => route.fulfill({ json: workspace }));
  await page.goto("/organisation?project=raum&bereich=projekt");
  await expect(page).toHaveURL(/\/workspace\?project=raum&bereich=beteiligte$/);
  await page.goto("/workspace?project=raum#beteiligte");
  await expect(
    page
      .getByRole("navigation", { name: "Projektbereiche" })
      .getByRole("link", { name: "Beteiligte" }),
  ).toHaveAttribute("aria-current", "page");
});
