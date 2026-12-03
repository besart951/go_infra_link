import { expect, test, type Page } from "@playwright/test";
import { readFile } from "node:fs/promises";
import { signIn } from "./oidc.fixture";
import { projectTab } from "./navigation";
import type { EditorRow } from "../src/lib/editor/session.svelte";

async function enqueue(page: Page, path: string, kind: string, button: string) {
  const response = page.waitForResponse(
    (res) => new URL(res.url()).pathname === path + "/jobs" && res.request().method() === "POST",
  );
  await page.getByRole("button", { name: button, exact: true }).click();
  const submitted = await response;
  expect(submitted.ok()).toBe(true);
  const { id } = await submitted.json();
  expect(id).toBeTruthy();
  expect(submitted.request().postDataJSON()).toMatchObject({
    kind,
    operationId: expect.stringMatching(/^[-a-f0-9]{36}$/),
  });
  return page.locator(`li[data-job-id="${id}"]`);
}

test("exportiert Excel, importiert dieselbe Arbeitsmappe und lädt den Übergabebericht herunter", async ({
  page,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Für den Auftragstest wird der lokale OIDC-Teststack benötigt.");
  await page.goto("/");
  const workspace = await signIn(
    page,
    info.project.name === "desktop" ? "alice@example.test" : "bob@example.test",
    password,
  );
  const path = "/api/projects/" + workspace.projects[0].id;
  const snapshot = async () => {
    const result = await page.request.get(path + "/snapshot");
    expect(result.ok()).toBe(true);
    const body = (await result.json()) as { rows: EditorRow[] };
    return body.rows
      .map(({ id, kind, values, parentId }) => ({ id, kind, values, parentId }))
      .sort((a, b) => a.id.localeCompare(b.id));
  };
  const original = await snapshot();
  expect(original.length).toBeGreaterThan(0);
  await projectTab(page, "Excel");
  const exported = await enqueue(page, path, "export", "Export starten");
  const excel = exported.getByRole("link", { name: "Excel herunterladen" });
  await expect(excel).toBeVisible({ timeout: 20_000 });
  const fileReady = page.waitForEvent("download");
  await excel.click();
  const file = await fileReady;
  const filename = info.outputPath("projektexport.xlsx");
  await file.saveAs(filename);
  const bytes = await readFile(filename);
  expect(bytes.subarray(0, 2).toString()).toBe("PK");
  // A buffer works in every runner; some local headless shells drop path uploads.
  await page.getByLabel("Arbeitsmappe (.xlsx)").setInputFiles({
    name: "projektexport.xlsx",
    mimeType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    buffer: bytes,
  });
  const checked = page.waitForResponse((res) => res.url().endsWith("/imports/preview"));
  await page.getByRole("button", { name: "Vorschau prüfen" }).click();
  expect((await checked).status()).toBe(200);
  await expect(page.getByRole("heading", { name: "0 Änderungen" })).toBeFocused();
  await expect(page.getByText("entspricht dem aktuellen Projektstand")).toBeVisible();
  await expect(page.getByRole("button", { name: "Import anwenden" })).toHaveCount(0);
  await page.getByRole("button", { name: "Verwerfen" }).click();
  expect(await snapshot()).toEqual(original);

  const origin = new URL(page.url()).origin;
  async function setup(projectPath: string, payload: object) {
    const res = await page.request.post(projectPath + "/planning", {
      headers: { Origin: origin },
      data: { ...payload, operationId: crypto.randomUUID() },
    });
    expect(res.ok()).toBe(true);
    return (await res.json()).id as string;
  }
  const destination = await setup(path, { action: "project.create", name: "Zielprojekt Transfer" });
  const building = await setup(path, {
    action: "node.create",
    kind: "building",
    name: "Haus Quelle",
    details: { code: "QUEL", buildingGroup: 1 },
  });
  const cabinet = await setup(path, {
    action: "node.create",
    kind: "cabinet",
    name: "Transfer-Schrank",
    parentId: building,
  });
  const destinationPath = "/api/projects/" + destination;
  await setup(destinationPath, {
    action: "node.create",
    kind: "building",
    name: "Haus Ziel",
    details: { code: "ZIEL", buildingGroup: 1 },
  });
  await setup(path, {
    action: "node.create",
    kind: "controller",
    name: "DDC Transfer",
    parentId: cabinet,
  });
  const report = await enqueue(page, path, "handoff", "Übergabebericht erstellen");
  const tsv = report.getByRole("link", { name: "Übergabebericht herunterladen" });
  await expect(tsv).toBeVisible({ timeout: 20_000 });
  const reportReady = page.waitForEvent("download");
  await tsv.click();
  const reportFile = await reportReady;
  const reportPath = info.outputPath("uebergabe.tsv");
  await reportFile.saveAs(reportPath);
  const contents = await readFile(reportPath, "utf8");
  expect(contents).toContain("DDC Transfer\tIP-Adresse");
  await expect(page.getByRole("heading", { name: "Mitteilungen" })).toBeVisible();
  await page.reload();
  await page
    .getByLabel("Schaltschrank", { exact: true })
    .selectOption({ label: "Transfer-Schrank" });
  await page
    .getByLabel("Zielprojekt", { exact: true })
    .selectOption({ label: "Zielprojekt Transfer" });
  await page.getByLabel("Gebäude im Zielprojekt").selectOption({ label: "Haus Ziel" });
  const copy = await enqueue(page, path, "copy", "Schaltschrank kopieren");
  await expect(copy).toContainText("Abgeschlossen", { timeout: 20_000 });
  const output = await (await page.request.get(destinationPath + "/planning")).json();
  expect(output.nodes.filter((node: { kind: string }) => node.kind === "cabinet")).toHaveLength(1);
});

test("zeigt für ein lesendes Konto nur Export und Übergabe sowie Fehler am betroffenen Feld", async ({
  page,
}) => {
  await page.route("**/api/workspace", (route) =>
    route.fulfill({
      json: {
        tenants: [{ id: "tenant", name: "Büro" }],
        tenantId: "tenant",
        projectId: "project",
        email: "leser@example.test",
        projects: [{ id: "project", name: "Spital", role: "reader", canWrite: false }],
      },
    }),
  );
  await page.route("**/api/projects/project/jobs", (route) =>
    route.fulfill({
      json: {
        jobs: [
          {
            id: "failed",
            kind: "import",
            status: "failed",
            detail: { row: 7, field: "softwareNumber", code: "invalid_cell" },
            createdAt: "2026-09-01T09:00:00Z",
          },
        ],
        notifications: [{ jobId: "failed", kind: "failed", at: "2026-09-01T09:01:00Z" }],
      },
    }),
  );
  await page.goto("/auftraege?project=project");
  await expect(page.getByRole("button", { name: "Export starten" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Übergabebericht erstellen" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Excel importieren" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Schaltschrank kopieren" })).toHaveCount(0);
  await expect(page.locator('li[data-job-id="failed"]')).toContainText(
    "Zeile 7. Feld Objektnummer.",
  );
});
