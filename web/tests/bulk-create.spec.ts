import { expect, test } from "@playwright/test";
import { signIn } from "./oidc.fixture";
import { createCatalogEntry } from "./navigation";

test("erzeugt mehrere Feldgeräte mit freien Nummern und speichert sie gemeinsam", async ({
  page,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale Dex-Teststack wird benötigt.");
  await page.goto("/");
  const workspace = await signIn(page, "erzeugen-" + info.project.name + "@example.test", password);
  const path = "/api/projects/" + workspace.projectId;
  let form = await createCatalogEntry(page, "system_part", "Pumpe");
  await form.getByLabel("Code").fill("PU");
  await form.getByRole("button", { name: "Speichern" }).click();
  await expect(form).toHaveCount(0);
  form = await createCatalogEntry(page, "device_type", "Fühler");
  await form.getByLabel("Code").fill("FUE");
  await form.getByLabel("Anlagenteil").selectOption({ label: "Pumpe" });
  await form.getByRole("button", { name: "Speichern" }).click();
  await expect(form).toHaveCount(0);

  await page.goto("/workspace?project=" + workspace.projectId);
  await expect(page.getByText("Live verbunden", { exact: true })).toBeVisible();
  const open = async (count: string) => {
    await page.getByRole("button", { name: "Feldgeräte erzeugen" }).click();
    const sheet = page.getByRole("form", { name: "Feldgeräte erzeugen" });
    await sheet.getByLabel("SPS-System").selectOption({ label: "Demo-Heizung" });
    await sheet.getByLabel("Anlagenteil").selectOption({ label: "Pumpe (PU)" });
    await sheet.getByLabel("Apparat").selectOption({ label: "Fühler (FUE)" });
    await sheet.getByLabel("Anzahl").fill(count);
    return sheet;
  };
  let sheet = await open("3");
  const preview = sheet.getByRole("region", { name: "Vorschau" }).getByRole("listitem");
  await expect(preview).toHaveCount(3);
  await expect(preview.first()).toHaveText(/PUFUE01$/);
  await expect(preview.last()).toHaveText(/PUFUE03$/);
  await sheet.getByRole("button", { name: "Als Entwurf hinzufügen" }).click();
  await expect(sheet).toHaveCount(0);
  await expect(page.getByText("3 Zeilen mit Entwürfen")).toBeVisible();

  // Numbers held by the unsaved drafts are skipped as well.
  sheet = await open("1");
  await expect(preview).toHaveText([/PUFUE04$/]);
  await sheet.getByRole("button", { name: "Abbrechen" }).click();

  await page.getByRole("button", { name: "Entwurf speichern" }).click();
  await expect(page.getByText("Gespeichert.", { exact: true })).toBeVisible();
  const snapshot = await (await page.request.get(path + "/snapshot")).json();
  const numbers = snapshot.rows
    .filter((row: { values: { number?: string } }) => row.values.number)
    .map((row: { values: { number: string } }) => row.values.number)
    .sort();
  expect(numbers).toEqual(["1", "2", "3"]);

  sheet = await open("2");
  await expect(preview).toHaveText([/PUFUE04$/, /PUFUE05$/]);
});
