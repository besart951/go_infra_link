import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import { signIn } from "./oidc.fixture";

test("übernimmt Typfelder und Regeln und zeigt Vorgabe sowie manuelle Herkunft am BACnet-Objekt", async ({
  page,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale Dex-Teststack wird benötigt.");
  await page.goto("/");
  const signed = await signIn(page, "schema-" + info.project.name + "@example.test", password);
  const path = "/api/projects/" + signed.projectId;
  await page.getByRole("link", { name: "Projektplanung öffnen" }).click();
  await page.getByRole("button", { name: "Kataloge", exact: true }).click();
  const form = page.getByRole("form", { name: "Eintrag bearbeiten" });
  async function item(kind: string, name: string) {
    await page.getByRole("button", { name: "Katalogeintrag erstellen" }).click();
    await form.getByRole("combobox", { name: "Art", exact: true }).selectOption(kind);
    await form.getByRole("textbox", { name: "Name", exact: true }).fill(name);
  }
  async function save() {
    await form.getByRole("button", { name: "Speichern", exact: true }).click();
    await expect(form).toHaveCount(0);
  }
  await item("alarm_field", "Messgrenze");
  await form.getByLabel("Datentyp").selectOption("number");
  await save();
  await item("alarm_type", "Überwachung");
  await form.getByRole("button", { name: "Alarmfeld zuordnen" }).click();
  const mapping = form.getByRole("group", { name: "Position 1", exact: true });
  await mapping
    .getByRole("combobox", { name: "Alarmfeld", exact: true })
    .selectOption({ label: "Messgrenze" });
  await mapping.getByLabel("Feldschlüssel").fill("grenze");
  await mapping.getByLabel("Anzeigegruppe").fill("Heizung");
  await mapping.getByLabel("Vorgabewert", { exact: true }).fill("12");
  await mapping.getByLabel("Prüfregeln (JSON)").fill('{"min":0,"max":9007199254740993,"step":0.5}');
  await save();
  await page.getByRole("button", { name: "Überwachung bearbeiten" }).click();
  await expect(form.getByLabel("Prüfregeln (JSON)")).toHaveValue(/9007199254740993/);
  await form.getByRole("button", { name: "Abbrechen", exact: true }).click();
  await item("alarm_definition", "Heizgrenze");
  await form.getByLabel("Alarmtyp", { exact: true }).selectOption({ label: "Überwachung" });
  await expect(form.getByLabel("Felder des Alarmtyps übernehmen")).toBeChecked();
  const override = form.getByRole("group", { name: "1. Messgrenze", exact: true });
  await override.getByLabel("Vorgabewert überschreiben").check();
  await override.getByLabel("Abweichender Vorgabewert").fill("15");
  await override.getByLabel("Prüfregeln überschreiben").check();
  await override
    .getByLabel("Prüfregeln (JSON)")
    .fill('{"min":-9007199254740993,"max":18,"step":0.5}');
  await save();
  await page.getByRole("button", { name: "Heizgrenze bearbeiten" }).click();
  await expect(form.getByLabel("Prüfregeln (JSON)")).toHaveValue(/-9007199254740993/);
  await form.getByRole("button", { name: "Abbrechen", exact: true }).click();
  await page.getByRole("link", { name: "Feldgeräte & BACnet" }).click();
  await page.getByLabel("Weitere Felder").check();
  const initial = await (await page.request.get(path + "/snapshot")).json();
  const parent = initial.rows.find((r: { kind: string }) => r.kind === "bacnet").parentId;
  await page
    .locator('[data-row-id="' + parent + '"]')
    .getByRole("button", { name: "BACnet-Objekte", exact: true })
    .click();
  const directType = page.getByRole("combobox", { name: "Alarmtyp", exact: true }).first();
  await directType.selectOption({ label: "Überwachung" });
  const typeValue = page.getByRole("textbox", { name: "Messgrenze", exact: true });
  await expect(typeValue).toHaveValue("12");
  await typeValue.fill("21");
  await page.getByRole("button", { name: "Entwurf speichern" }).click();
  await expect
    .poll(async () => {
      const rows = (await (await page.request.get(path + "/snapshot")).json()).rows;
      const alarm = rows.find((r: { values: { alarm?: string } }) => r.values.alarm);
      if (!alarm) return null;
      const data = JSON.parse(alarm.values.alarm);
      return [
        data.definitionId,
        !!data.alarmTypeId,
        Object.values(data.values)[0],
        Object.values(data.sources)[0],
      ];
    })
    .toEqual([null, true, "21", "user"]);
  await page
    .getByRole("combobox", { name: "Alarmdefinition", exact: true })
    .first()
    .selectOption({ label: "Heizgrenze" });
  const value = page.getByRole("textbox", { name: "Messgrenze", exact: true });
  await expect(value).toHaveValue("15");
  const commit = page.getByRole("button", { name: "Entwurf speichern" });
  await commit.click();
  async function origin() {
    const snap = await (await page.request.get(path + "/snapshot")).json();
    const saved = snap.rows.find((r: { values: { alarm?: string } }) => r.values.alarm);
    if (!saved) return "";
    return Object.values(JSON.parse(saved.values.alarm).sources)[0];
  }
  await expect.poll(origin).toBe("default");
  await value.fill("20");
  await commit.click();
  await expect(
    page.getByText("Der Wert erfüllt die Prüfregeln dieses Alarmfeldes nicht."),
  ).toBeVisible();
  await value.fill("17");
  await commit.click();
  await expect.poll(origin).toBe("user");
  await expect(page.getByText("Herkunft: Manuell")).toBeVisible();
  await page.getByRole("button", { name: "Vorgabewert übernehmen" }).click();
  await commit.click();
  await expect.poll(origin).toBe("default");
  await expect(value).toHaveValue("15");
  // A manually confirmed value can equal the default. The wizard must retain its origin.
  await value.fill("16");
  await value.fill("15");
  await commit.click();
  await expect.poll(origin).toBe("user");
  const captured = await page.request.post(path + "/templates", {
    headers: { Origin: new URL(page.url()).origin },
    data: {
      action: "capture",
      deviceId: parent,
      name: "Meldepunkt Heizung",
      version: 0,
      operationId: randomUUID(),
    },
  });
  expect(captured.ok()).toBeTruthy();
  await page.reload();
  await page.getByRole("button", { name: "Vorlagenassistent", exact: true }).click();
  await page
    .getByLabel("Vorlagenversion")
    .selectOption({ label: "Meldepunkt Heizung · Version 1" });
  await page.getByLabel("Kennzeichen des neuen Feldgeräts").fill("HG-KOPIE");
  await page.getByRole("button", { name: "Vorlage als Entwurf laden" }).click();
  await commit.click();
  await expect
    .poll(async () => {
      const snap = await (await page.request.get(path + "/snapshot")).json();
      const copied = snap.rows.find(
        (r: { values: { designation?: string } }) => r.values.designation === "HG-KOPIE",
      );
      const child = snap.rows.find(
        (r: { parentId: string; values: { alarm?: string } }) =>
          copied && r.parentId === copied.id && r.values.alarm,
      );
      return child ? Object.values(JSON.parse(child.values.alarm).sources)[0] : "";
    })
    .toBe("user");
});
