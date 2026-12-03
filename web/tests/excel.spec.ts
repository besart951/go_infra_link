import { expect, test } from "@playwright/test";
import { signIn } from "./oidc.fixture";
import { projectTab } from "./navigation";

test("exportiert nur das gewählte Gebäude", async ({ page }, info) => {
  test.setTimeout(60_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Für den Excel-Test wird der lokale OIDC-Teststack benötigt.");
  await page.goto("/");
  const workspace = await signIn(page, `excel-${info.project.name}@example.test`, password);
  const path = "/api/projects/" + workspace.projects[0].id;
  const origin = new URL(page.url()).origin;
  const building = await page.request.post(path + "/planning", {
    headers: { Origin: origin },
    data: {
      action: "node.create",
      kind: "building",
      name: "Haus Export",
      details: { code: "EXPO", buildingGroup: 1 },
      operationId: crypto.randomUUID(),
    },
  });
  expect(building.ok()).toBe(true);
  const { id } = (await building.json()) as { id: string };

  await projectTab(page, "Excel");
  await page.getByRole("radio", { name: "Ausgewählte Gebäude oder Schaltschränke" }).check();
  await page.getByRole("button", { name: "Export starten" }).click();
  await expect(page.getByRole("alert")).toContainText("mindestens ein Gebäude");

  await page.getByRole("checkbox", { name: "Haus Export" }).check();
  const response = page.waitForResponse(
    (res) => new URL(res.url()).pathname === path + "/jobs" && res.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Export starten" }).click();
  const submitted = await response;
  expect(submitted.ok()).toBe(true);
  expect(submitted.request().postDataJSON()).toMatchObject({ kind: "export", nodeIds: [id] });
  const job = page.locator(`li[data-job-id="${(await submitted.json()).id}"]`);
  await expect(job.getByRole("link", { name: "Excel herunterladen" })).toBeVisible({
    timeout: 20_000,
  });
});

test("zeigt die Importvorschau und wendet sie erst nach Bestätigung an", async ({ page }) => {
  await page.route("**/api/workspace", (route) =>
    route.fulfill({
      json: {
        tenants: [{ id: "tenant", name: "Büro" }],
        tenantId: "tenant",
        projectId: "project",
        email: "planer@example.test",
        projects: [{ id: "project", name: "Spital", role: "editor", canWrite: true }],
      },
    }),
  );
  await page.route("**/api/projects/project/planning", (route) =>
    route.fulfill({ json: { nodes: [] } }),
  );
  const posted: object[] = [];
  await page.route("**/api/projects/project/jobs", (route) => {
    if (route.request().method() === "POST") {
      posted.push(route.request().postDataJSON());
      return route.fulfill({ status: 202, json: { id: "import" } });
    }
    return route.fulfill({ json: { jobs: [], notifications: [] } });
  });
  await page.route("**/api/projects/project/imports/preview", (route) =>
    route.fulfill({
      json: {
        total: 2,
        changes: [
          {
            row: 2,
            id: "a",
            kind: "device",
            designation: "G100_1_0001_AAA_PUFUE03",
            field: "Name",
            before: "Temperatur",
            after: "Druck",
          },
          {
            row: 2,
            id: "a",
            kind: "device",
            designation: "G100_1_0001_AAA_PUFUE03",
            field: "Lieferant",
            before: "",
            after: "Beispiel AG",
          },
        ],
      },
    }),
  );
  await page.goto("/auftraege?project=project");
  await page.getByLabel("Arbeitsmappe (.xlsx)").setInputFiles({
    name: "projekt.xlsx",
    mimeType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    buffer: Buffer.from("PK synthetic"),
  });
  await page.getByRole("button", { name: "Vorschau prüfen" }).click();
  await expect(page.getByRole("heading", { name: "2 Änderungen" })).toBeFocused();
  const rows = page.getByRole("table").getByRole("row");
  await expect(rows).toHaveCount(3);
  await expect(rows.nth(1)).toContainText("Temperatur");
  await expect(rows.nth(1)).toContainText("Druck");
  expect(posted).toHaveLength(0);

  await page.getByRole("button", { name: "Import anwenden" }).click();
  await expect(page.getByRole("status")).toContainText("Excel-Import eingereiht");
  expect(posted).toEqual([
    { kind: "import", workbook: expect.any(String), operationId: expect.any(String) },
  ]);
  await expect(page.getByRole("table")).toHaveCount(0);
});

test("meldet eine ungültige Arbeitsmappe mit Zeile und Feld", async ({ page }) => {
  await page.route("**/api/workspace", (route) =>
    route.fulfill({
      json: {
        tenants: [{ id: "tenant", name: "Büro" }],
        tenantId: "tenant",
        projectId: "project",
        email: "planer@example.test",
        projects: [{ id: "project", name: "Spital", role: "editor", canWrite: true }],
      },
    }),
  );
  await page.route("**/api/projects/project/planning", (route) =>
    route.fulfill({ json: { nodes: [] } }),
  );
  await page.route("**/api/projects/project/jobs", (route) =>
    route.fulfill({ json: { jobs: [], notifications: [] } }),
  );
  await page.route("**/api/projects/project/imports/preview", (route) =>
    route.fulfill({
      json: { total: 0, changes: [], error: { code: "stale_revision", row: 4, field: "Revision" } },
    }),
  );
  await page.goto("/auftraege?project=project");
  await page.getByLabel("Arbeitsmappe (.xlsx)").setInputFiles({
    name: "projekt.xlsx",
    mimeType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    buffer: Buffer.from("PK synthetic"),
  });
  await page.getByRole("button", { name: "Vorschau prüfen" }).click();
  await expect(page.getByRole("alert")).toContainText("seit dem Export geändert. Zeile 4.");
  await expect(page.getByRole("button", { name: "Import anwenden" })).toHaveCount(0);
});
