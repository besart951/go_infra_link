import { expect, test, type Page } from "@playwright/test";
import { signIn } from "./oidc.fixture";
import { createCatalogEntry, openCatalogKind, projectTab, showColumns } from "./navigation";

async function add(
  page: Page,
  kind: string,
  name: string,
  parent?: { label: string; name: string },
  catalog = false,
) {
  let form = page.getByRole("form", { name: "Eintrag bearbeiten" });
  if (catalog) form = await createCatalogEntry(page, kind, name);
  else {
    await page.getByRole("button", { name: "Strukturelement erstellen" }).click();
    await form.getByLabel("Art", { exact: true }).selectOption(kind);
    await form.getByLabel("Name", { exact: true }).fill(name);
  }
  if (kind === "building")
    await form.getByLabel("IWS-Code").fill(name.replace(/[^A-Za-z]/g, "").slice(-4));
  if (parent)
    await form.getByLabel(parent.label, { exact: true }).selectOption({ label: parent.name });
  if (kind === "system") {
    await form
      .getByLabel("Anlagentyp", { exact: true })
      .selectOption({ label: "Demotyp Heizung · 1–19" });
  }
  await form.getByRole("button", { name: "Speichern" }).click();
  await expect(form).toHaveCount(0);
}

test("verschiebt Anlagenbestandteile, ordnet Geräte zu und übernimmt Vorlagen und Revisionen", async ({
  page,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale OIDC-Teststack wird benötigt.");
  const email = info.project.name === "desktop" ? "chris@example.test" : "reader@example.test";
  await page.goto("/");
  const workspace = await signIn(page, email, password);
  const project = workspace.projects[0];
  const path = "/api/projects/" + project.id;
  await projectTab(page, "Struktur");
  await expect(page.getByRole("heading", { name: "Gebäude und Anlagen" })).toBeVisible();
  const demo = page.getByRole("link", { name: "Demo-Heizung", exact: true });
  await demo.focus();
  await demo.press("Enter");
  await expect(page.getByRole("navigation", { name: "Anlagenpfad" })).toContainText("SONN_1_HEI");
  const demoURL = page.url();
  const demoSystem = new URL(demoURL).searchParams.get("anlage");
  expect(demoSystem).toBeTruthy();
  await expect(page.getByRole("link", { name: "Feldgeräte und BACnet öffnen" })).toHaveAttribute(
    "href",
    "/workspace?project=" + project.id + "&system=" + demoSystem,
  );
  await page.reload();
  await expect(page.getByRole("heading", { name: "Demo-Heizung", exact: true })).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Nicht zugeordnete Feldgeräte öffnen" }),
  ).toHaveAttribute("href", "/workspace?project=" + project.id + "&system=unassigned");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
    await page.evaluate(() => window.innerWidth),
  );
  const row = (name: string) =>
    page.locator(".structure-row").filter({
      has: page.getByRole("link", { name, exact: true }),
    });
  let original = "";
  await page.route(
    "**" + path + "/planning",
    async (route) => {
      original = route.request().postDataJSON().operationId;
      expect(original).toMatch(/^[-a-f0-9]{36}$/);
      const persisted = await route.fetch();
      expect(persisted.ok()).toBe(true);
      await route.abort();
    },
    { times: 1 },
  );
  await page.getByRole("button", { name: "Strukturelement erstellen" }).click();
  const initialForm = page.getByRole("form", { name: "Eintrag bearbeiten" });
  await initialForm.getByLabel("Name", { exact: true }).fill("Haus Nord");
  await initialForm.getByLabel("IWS-Code").fill("NORD");
  await initialForm.getByRole("button", { name: "Speichern" }).click();
  await expect(page.getByRole("status")).toContainText("nicht bestätigt");
  const repeat = page.waitForRequest(
    (req) => new URL(req.url()).pathname === path + "/planning" && req.method() === "POST",
  );
  await initialForm.getByRole("button", { name: "Speichern" }).click();
  expect((await repeat).postDataJSON().operationId).toBe(original);
  await expect(initialForm).toHaveCount(0);
  await expect(row("Haus Nord")).toHaveCount(1);
  await add(page, "building", "Haus Süd");
  await page.getByRole("button", { name: "Schaltschrank in Haus Nord erstellen" }).click();
  const contextForm = page.getByRole("form", { name: "Eintrag bearbeiten" });
  await expect(
    contextForm.getByLabel("Gebäude", { exact: true }).locator("option:checked"),
  ).toHaveText("Haus Nord");
  await contextForm.getByLabel("Name", { exact: true }).fill("Schrank Mitte");
  await expect(contextForm.getByLabel("Schaltschranknummer")).toHaveAttribute("placeholder", "1");
  await contextForm.getByRole("button", { name: "Speichern" }).click();
  await expect(contextForm).toHaveCount(0);
  await expect(row("Haus Nord")).toContainText("1 Unterelement");
  await expect(page.getByRole("navigation", { name: "Anlagenpfad" })).toContainText("Haus Nord");
  await page.getByRole("button", { name: "Schrank Mitte bearbeiten" }).click();
  const form = page.getByRole("form", { name: "Eintrag bearbeiten" });
  await form.getByLabel("Gebäude", { exact: true }).selectOption({ label: "Haus Süd" });
  await form.getByRole("button", { name: "Speichern" }).click();
  await expect(row("Schrank Mitte")).toContainText("Haus Süd");
  await projectTab(page, "Historie");
  await page.getByText("Schrank Mitte · Erstellt · Revision 1", { exact: true }).click();
  await page.getByRole("button", { name: "Diesen Stand wiederherstellen" }).click();
  await page.getByRole("button", { name: "Wiederherstellung bestätigen" }).click();
  await expect(
    page.getByText("Schrank Mitte · Wiederhergestellt · Revision 3", { exact: true }),
  ).toBeVisible();
  await projectTab(page, "Struktur");
  await expect(row("Schrank Mitte")).toContainText("Haus Nord");
  await add(page, "controller", "DDC-1", { label: "Schaltschrank", name: "Schrank Mitte" });
  await add(page, "system", "Heizung", { label: "SPS-Controller", name: "DDC-1" });
  await expect(page.getByRole("navigation", { name: "Anlagenpfad" })).toContainText("Haus Nord");
  await expect(page.getByRole("link", { name: "Feldgeräte und BACnet öffnen" })).toBeVisible();
  await add(page, "system_part", "Wärmeerzeugung", undefined, true);
  await add(
    page,
    "device_type",
    "Temperaturfühler",
    { label: "Anlagenteil", name: "Wärmeerzeugung" },
    true,
  );
  const deviceRows = async () =>
    (await (await page.request.get(path + "/snapshot")).json()).rows as {
      id: string;
      parentId: string;
      kind: string;
      values: { designation?: string; apparatId?: string };
    }[];
  const t01 = (await deviceRows()).find((row) => row.values.designation === "T01")!;
  await page.goto("/workspace?project=" + project.id);
  await page.getByRole("button", { name: "Zuordnungen für T01 bearbeiten" }).click();
  const mapping = page.getByRole("form", { name: "Gerät zuordnen" });
  await mapping.getByLabel("SPS-System", { exact: true }).selectOption({ label: "Heizung" });
  await mapping.getByRole("button", { name: "Zuordnung speichern" }).click();
  await expect(mapping).toHaveCount(0);
  const t01Row = page.locator('[data-row-id="' + t01.id + '"]');
  await expect(t01Row).toContainText("Heizung");
  await showColumns(page, "Weitere Felder");
  await t01Row
    .locator("#cell-" + t01.id + "-systemPartId")
    .selectOption({ label: "Wärmeerzeugung" });
  await t01Row
    .locator("#cell-" + t01.id + "-apparatId")
    .selectOption({ label: "Temperaturfühler" });
  await page.getByRole("button", { name: "Entwurf speichern" }).click();
  await expect(page.getByText("Gespeichert.", { exact: true })).toBeVisible();
  await openCatalogKind(page, "device_type");
  await page.getByRole("button", { name: "Temperaturfühler löschen" }).click();
  await page.getByRole("button", { name: "Endgültig löschen" }).click();
  await expect(page.getByRole("dialog").getByRole("status")).toContainText(/verwendet/);
  await page.getByRole("dialog").getByRole("button", { name: "Schliessen" }).click();
  await page.goto("/planung?project=" + project.id);
  await projectTab(page, "Objektvorlagen");
  await page.getByRole("button", { name: "Vorlage erfassen" }).click();
  const template = page.getByRole("form", { name: "Objektvorlage bearbeiten" });
  await template.getByLabel("Quellgerät").selectOption({ label: "T01 · Raumtemperatur" });
  await template.getByLabel("Vorlagenname").fill("Raumfühler Standard");
  await template.getByRole("button", { name: "Vorlage speichern" }).click();
  await expect(page.getByText("Raumfühler Standard", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Anwenden" }).click();
  await template.getByLabel("Kennzeichen des neuen Feldgeräts").fill("T02");
  await template.getByRole("button", { name: "Gerät aus Vorlage erstellen" }).click();
  await expect(template).toHaveCount(0);
  const rows = await deviceRows();
  const copy = rows.find((row) => row.values.designation === "T02");
  expect(copy).toBeDefined();
  expect(copy?.values.apparatId).toBe(rows.find((row) => row.id === t01.id)?.values.apparatId);
  expect(rows.filter((row) => row.parentId === copy?.id)).toHaveLength(2);
  const second = await page.request.post(path + "/planning", {
    headers: { Origin: new URL(page.url()).origin },
    data: { action: "project.create", name: "Bauabschnitt Ost", operationId: crypto.randomUUID() },
  });
  expect(second.ok()).toBe(true);
  await page.goto("/workspace?project=" + project.id);
  await page.getByRole("button", { name: "Zuordnungen für T02 bearbeiten" }).click();
  const copiedRow = page.getByRole("dialog", { name: "Zuordnung · T02" });
  const disclosure = copiedRow.locator("summary");
  await disclosure.focus();
  await disclosure.press("Enter");
  await copiedRow
    .getByLabel("Projekt für dieses Feldgerät")
    .selectOption({ label: "Bauabschnitt Ost" });
  await copiedRow.getByRole("button", { name: "Projekt zuweisen" }).click();
  await expect(disclosure).toBeFocused();

  const other = copiedRow.getByRole("listitem").filter({ hasText: "Bauabschnitt Ost" });
  const unlink = other.getByRole("button", { name: "Direkte Zuordnung lösen" });
  await unlink.press("Enter");
  const confirm = other.getByRole("button", { name: "Verknüpfung entfernen" });
  await expect(confirm).toBeFocused();
  await other.getByRole("button", { name: "Abbrechen" }).click();
  await expect(unlink).toBeFocused();
  await unlink.press("Enter");
  await confirm.press("Enter");
  await expect(other).toHaveCount(0);
  await expect(disclosure).toBeFocused();
});
