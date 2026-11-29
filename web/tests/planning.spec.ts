import { expect, test, type Page } from "@playwright/test";
import { signIn } from "./oidc.fixture";

async function add(
  page: Page,
  kind: string,
  name: string,
  parent?: { label: string; name: string },
  catalog = false,
) {
  await page
    .getByRole("button", {
      name: catalog ? "Katalogeintrag erstellen" : "Strukturelement erstellen",
    })
    .click();
  const form = page.getByRole("form", { name: "Eintrag bearbeiten" });
  await form.getByLabel("Art", { exact: true }).selectOption(kind);
  await form.getByLabel("Name", { exact: true }).fill(name);
  if (parent)
    await form.getByLabel(parent.label, { exact: true }).selectOption({ label: parent.name });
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
  await page.getByRole("link", { name: "Projektplanung öffnen" }).click();
  await expect(page.getByRole("heading", { name: "Gebäude und Anlagen" })).toBeVisible();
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
  await initialForm.getByRole("button", { name: "Speichern" }).click();
  await expect(page.getByRole("status")).toContainText("nicht bestätigt");
  const repeat = page.waitForRequest(
    (req) => new URL(req.url()).pathname === path + "/planning" && req.method() === "POST",
  );
  await initialForm.getByRole("button", { name: "Speichern" }).click();
  expect((await repeat).postDataJSON().operationId).toBe(original);
  await expect(initialForm).toHaveCount(0);
  await expect(page.getByRole("listitem").filter({ hasText: "Haus Nord" })).toHaveCount(1);
  await add(page, "building", "Haus Süd");
  await add(page, "cabinet", "Schrank Mitte", { label: "Gebäude", name: "Haus Nord" });
  await page.getByRole("button", { name: "Schrank Mitte bearbeiten" }).click();
  const form = page.getByRole("form", { name: "Eintrag bearbeiten" });
  await form.getByLabel("Gebäude", { exact: true }).selectOption({ label: "Haus Süd" });
  await form.getByRole("button", { name: "Speichern" }).click();
  await expect(page.getByRole("listitem").filter({ hasText: "Schrank Mitte" })).toContainText(
    "Haus Süd",
  );
  await page.getByRole("button", { name: "Verlauf", exact: true }).click();
  await page.getByText("Schrank Mitte · Erstellt · Revision 1", { exact: true }).click();
  await page.getByRole("button", { name: "Diesen Stand wiederherstellen" }).click();
  await page.getByRole("button", { name: "Wiederherstellung bestätigen" }).click();
  await expect(
    page.getByText("Schrank Mitte · Wiederhergestellt · Revision 3", { exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Projektstruktur", exact: true }).click();
  await expect(page.getByRole("listitem").filter({ hasText: "Schrank Mitte" })).toContainText(
    "Haus Nord",
  );
  await add(page, "controller", "DDC-1", { label: "Schaltschrank", name: "Schrank Mitte" });
  await add(page, "system", "Heizung", { label: "Steuerung", name: "DDC-1" });
  await page.getByRole("button", { name: "Katalog", exact: true }).click();
  await add(page, "system_part", "Wärmeerzeugung", undefined, true);
  await add(
    page,
    "device_type",
    "Temperaturfühler",
    { label: "Anlagenteil", name: "Wärmeerzeugung" },
    true,
  );
  await page.getByRole("button", { name: "Gerätezuordnungen", exact: true }).click();
  await page.getByRole("button", { name: "Zuordnungen für T01 bearbeiten" }).click();
  const mapping = page.getByRole("form", { name: "Gerät zuordnen" });
  await mapping.getByLabel("Anlage", { exact: true }).selectOption({ label: "Heizung" });
  await mapping
    .getByLabel("Feldgerätetyp", { exact: true })
    .selectOption({ label: "Temperaturfühler" });
  await mapping.getByRole("button", { name: "Zuordnungen speichern" }).click();
  await expect(page.getByRole("listitem").filter({ hasText: "T01" })).toContainText(
    "Temperaturfühler",
  );
  await page.getByRole("button", { name: "Katalog", exact: true }).click();
  await page.getByRole("button", { name: "Temperaturfühler löschen" }).click();
  await page.getByRole("button", { name: "Endgültig löschen" }).click();
  await expect(page.getByRole("status")).toContainText(/verwendet/);
  await page.getByRole("button", { name: "Vorlagen", exact: true }).click();
  await page.getByRole("button", { name: "Vorlage erfassen" }).click();
  const template = page.getByRole("form", { name: "Gerätevorlage bearbeiten" });
  await template.getByLabel("Quellgerät").selectOption({ label: "T01 · Raumtemperatur" });
  await template.getByLabel("Vorlagenname").fill("Raumfühler Standard");
  await template.getByRole("button", { name: "Vorlage speichern" }).click();
  await expect(page.getByText("Raumfühler Standard", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Anwenden" }).click();
  await template.getByLabel("Kennzeichen des neuen Feldgeräts").fill("T02");
  await template.getByRole("button", { name: "Gerät aus Vorlage erstellen" }).click();
  await expect(template).toHaveCount(0);
  await page.getByRole("button", { name: "Gerätezuordnungen", exact: true }).click();
  await expect(page.getByRole("listitem").filter({ hasText: "T02" })).toContainText(
    "Temperaturfühler",
  );
  const snapshot = await (await page.request.get(path + "/snapshot")).json();
  const rows = snapshot.rows as {
    id: string;
    parentId: string;
    values: { designation?: string };
  }[];
  const copy = rows.find((row) => row.values.designation === "T02");
  expect(copy).toBeDefined();
  expect(rows.filter((row) => row.parentId === copy?.id)).toHaveLength(2);
});
