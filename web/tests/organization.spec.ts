import { expect, test, type Page } from "@playwright/test";
import type { Directory } from "../src/lib/organization/session.svelte";
import type { Workspace } from "../src/lib/workspace/api";

const workspace: Workspace = {
  tenantId: "firma",
  tenants: [{ id: "firma", name: "Stadtwerke" }],
  projects: [{ id: "projekt", name: "Betriebszentrale", role: "owner", canWrite: true }],
  projectId: "projekt",
  email: "leitung@example.test",
};
function directory(): Directory {
  return {
    canAdmin: false,
    teams: [
      {
        id: "team",
        name: "Bauleitung",
        description: "",
        version: 4,
        myRole: "manager",
        members: [
          { personId: "v", role: "owner" },
          { personId: "m", role: "manager" },
        ],
      },
    ],
    phases: [{ id: "phase", name: "Bau", version: 1 }],
    roles: [],
    people: [
      { id: "v", email: "verantwortung@example.test" },
      { id: "m", email: workspace.email },
      { id: "b", email: "bau@example.test" },
    ],
    project: {
      id: "projekt",
      phaseId: "phase",
      canManage: true,
      members: [{ personId: "m", role: "owner", roleIds: null }],
    },
  };
}
async function mock(
  page: Page,
  data: Directory,
  handle: (body: Record<string, unknown>) => { status?: number; json?: object },
) {
  await page.route("**/api/workspace", (route) => route.fulfill({ json: workspace }));
  await page.route("**/api/organization?**", (route) => {
    const url = new URL(route.request().url());
    expect(url.searchParams.get("tenant")).toBe("firma");
    if (route.request().method() === "GET") return route.fulfill({ json: data });
    return route.fulfill(handle(route.request().postDataJSON()));
  });
}
test("schützt die Teamleitung und lädt nach einem Versionskonflikt den aktuellen Namen", async ({
  page,
}) => {
  const data = directory();
  const seen: unknown[] = [];
  await mock(page, data, (body) => {
    seen.push(body);
    data.teams[0].version++;
    data.teams[0].name = "Baukoordination";
    return { status: 409, json: { code: "revision_conflict" } };
  });
  await page.goto("/organisation?bereich=teams");
  const team = page.getByRole("article", { name: "Bauleitung" });
  await expect(page.getByRole("button", { name: "Team erstellen" })).toHaveCount(0);
  await expect(team.getByRole("button", { name: "Löschen" })).toHaveCount(0);
  const owner = team.getByRole("listitem").filter({ hasText: "verantwortung@example.test" });
  await expect(owner.getByRole("button")).toHaveCount(0);
  await team.getByRole("button", { name: "Bearbeiten", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Teamname").fill("Bautechnik");
  await dialog.getByRole("button", { name: "Speichern" }).click();
  await expect(dialog.getByRole("alert")).toContainText("gleichzeitig geändert");
  expect(seen).toEqual([
    { action: "team.update", id: "team", name: "Bautechnik", description: "", version: 4 },
  ]);
  await dialog.getByRole("button", { name: "Abbrechen" }).click();
  await page
    .getByRole("article", { name: "Baukoordination" })
    .getByRole("button", { name: "Bearbeiten" })
    .click();
  await expect(dialog.getByLabel("Teamname")).toHaveValue("Baukoordination");
});
test("verwirft überholte Sitzvorschauen und trennt Standardzugriff von leeren Phasenrechten", async ({
  page,
}) => {
  const data = directory();
  const saved: unknown[] = [];
  await mock(page, data, (body) => {
    if (body.action === "project.preview")
      return { json: { additionalSeats: body.accessRole === "editor" ? 1 : 0, availableSeats: 0 } };
    saved.push(body);
    return { status: 204 };
  });
  await page.goto("/organisation?project=projekt&bereich=projekt");
  await page.getByRole("button", { name: "Person oder Team zuordnen" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("combobox", { name: "Person", exact: true }).selectOption("b");
  await dialog
    .getByRole("combobox", { name: "Projektzugriff", exact: true })
    .selectOption("editor");
  await dialog.getByRole("button", { name: "Sitzplätze prüfen" }).click();
  await expect(dialog.getByRole("status")).toContainText("Es fehlen freie Sitze");
  await expect(dialog.getByRole("button", { name: "Zuordnung speichern" })).toBeDisabled();
  await dialog
    .getByRole("combobox", { name: "Projektzugriff", exact: true })
    .selectOption("reader");
  await expect(dialog.getByRole("button", { name: "Zuordnung speichern" })).toHaveCount(0);
  await dialog.getByRole("button", { name: "Sitzplätze prüfen" }).click();
  await dialog.getByRole("button", { name: "Zuordnung speichern" }).click();
  await expect(dialog).toHaveCount(0);
  expect(saved).toEqual([
    { action: "project.assign", personId: "b", roleIds: null, accessRole: "reader" },
  ]);
  await page.getByRole("button", { name: "Person oder Team zuordnen" }).click();
  await dialog.getByRole("combobox", { name: "Person", exact: true }).selectOption("b");
  await dialog
    .getByRole("combobox", { name: "Phasenrechte", exact: true })
    .selectOption({ label: "Auf Firmenrollen beschränken" });
  await dialog.getByRole("button", { name: "Sitzplätze prüfen" }).click();
  await dialog.getByRole("button", { name: "Zuordnung speichern" }).click();
  await expect(dialog).toHaveCount(0);
  expect(saved[1]).toEqual({
    action: "project.assign",
    personId: "b",
    roleIds: [],
    accessRole: "reader",
  });
});
