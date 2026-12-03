import { expect, test, type Page } from "@playwright/test";
import { signIn } from "./oidc.fixture";

async function createForm(page: Page, kind: string, name: string) {
  await page.getByRole("button", { name: "Katalogeintrag erstellen" }).click();
  const form = page.getByRole("form", { name: "Eintrag bearbeiten" });
  await form.getByRole("combobox", { name: "Art", exact: true }).selectOption(kind);
  await form.getByLabel("Name", { exact: true }).fill(name);
  return form;
}
test("übernimmt Katalogwerte und eine geordnete Alarmdefinition in einen BACnet-Entwurf", async ({
  page,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale Dex-Teststack wird benötigt.");
  await page.goto("/");
  const workspace = await signIn(page, "catalog-" + info.project.name + "@example.test", password);
  const project = workspace.projectId;
  await page.getByRole("link", { name: "Projektplanung öffnen" }).click();
  await page.getByRole("button", { name: "Kataloge", exact: true }).click();
  const form = page.getByRole("form", { name: "Eintrag bearbeiten" });
  async function save() {
    await form.getByRole("button", { name: "Speichern" }).click();
    await expect(form).toHaveCount(0);
  }
  await createForm(page, "state_text", "Betriebszustände");
  await form.getByLabel("Referenznummer").fill("32");
  await form.getByLabel("Position 1", { exact: true }).fill("Bereit");
  await form.getByLabel("Position 16", { exact: true }).fill("Störung");
  await save();
  await expect(page.getByText(/Referenz 32.*16 Störung/)).toBeVisible();
  await createForm(page, "notification_class", "Technikmeldungen");
  await form.getByLabel("Meldeklassennummer").fill("5");
  await form.getByLabel("Ereigniskategorie").fill("Betrieb");
  await form.getByLabel("Interne Beschreibung").fill("Betriebsmeldung");
  await form.getByLabel("Bedeutung").fill("Betriebsabweichung");
  for (const label of [
    "Priorität bei Abweichung",
    "Priorität bei Störung",
    "Priorität bei Normalzustand",
  ])
    await form.getByLabel(label).fill("50");
  await save();
  await createForm(page, "unit", "Grad Celsius");
  await form.getByLabel("Symbol").fill("°C");
  await save();
  await createForm(page, "alarm_type", "Frostalarm");
  await save();
  await createForm(page, "alarm_field", "Temperaturgrenze");
  await form.getByLabel("Datentyp").selectOption("number");
  await save();
  await createForm(page, "alarm_field", "Quittierung");
  await form.getByLabel("Datentyp").selectOption("boolean");
  await save();
  await createForm(page, "alarm_definition", "Frostschutz");
  await form
    .getByRole("combobox", { name: "Alarmtyp", exact: true })
    .selectOption({ label: "Frostalarm" });
  await form.getByLabel("Meldeklasse", { exact: true }).selectOption({ label: "Technikmeldungen" });
  await form.getByRole("button", { name: "Alarmfeld zuordnen" }).click();
  const first = form.getByRole("group", { name: "Position 1", exact: true });
  await first
    .getByRole("combobox", { name: "Alarmfeld", exact: true })
    .selectOption({ label: "Temperaturgrenze" });
  await first.getByLabel("Vorgabewert").fill("5.5");
  await first
    .getByRole("combobox", { name: "Einheit", exact: true })
    .selectOption({ label: "Grad Celsius (°C)" });
  await first.getByLabel("Pflichtfeld").check();
  await form.getByRole("button", { name: "Alarmfeld zuordnen" }).click();
  const second = form.getByRole("group", { name: "Position 2", exact: true });
  await second
    .getByRole("combobox", { name: "Alarmfeld", exact: true })
    .selectOption({ label: "Quittierung" });
  await second.getByLabel("Vorgabewert").fill("false");
  await second.getByRole("button", { name: "Nach oben" }).click();
  await save();
  const path = "/api/projects/" + project;
  const planning = await (await page.request.get(path + "/planning")).json();
  const definition = planning.catalog.find(
    (entry: { name: string }) => entry.name === "Frostschutz",
  );
  const temp = planning.catalog.find(
    (entry: { name: string }) => entry.name === "Temperaturgrenze",
  );
  expect(definition.metadata.fields[1].fieldId).toBe(temp.id);

  await page.getByRole("link", { name: "Feldgeräte & BACnet" }).click();
  await page.getByLabel("Weitere Felder").check();
  const initial = await (await page.request.get(path + "/snapshot")).json();
  const parentId = initial.rows.find((row: { kind: string }) => row.kind === "bacnet").parentId;
  await page
    .locator('[data-row-id="' + parentId + '"]')
    .getByRole("button", { name: "BACnet-Objekte", exact: true })
    .click();
  const alarm = page.getByRole("combobox", { name: "Alarmdefinition", exact: true }).first();
  await alarm.selectOption({ label: "Frostschutz" });
  const value = page.getByRole("textbox", { name: /Temperaturgrenze.*°C/ }).first();
  await expect(value).toHaveValue("5.5");
  await value.fill("falsch");
  await expect(page.getByText("Geben Sie eine Zahl mit Dezimalpunkt ein.")).toBeVisible();
  await value.fill("-1.5");
  await page.getByRole("button", { name: "Entwurf speichern" }).click();
  await expect
    .poll(async () => {
      const snapshot = await (await page.request.get(path + "/snapshot")).json();
      const row = snapshot.rows.find((r: { values: { alarm?: string } }) => r.values.alarm);
      return row ? JSON.parse(row.values.alarm).values[temp.id] : "";
    })
    .toBe("-1.5");
});
