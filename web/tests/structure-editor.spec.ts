import { expect, test } from "@playwright/test";
import { signIn } from "./oidc.fixture";

test("öffnet die BACnet-Objekte aus der Anlagenstruktur und trennt nicht zugeordnete Geräte", async ({
  page,
}, info) => {
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale OIDC-Teststack wird benötigt.");
  await page.goto("/");
  const workspace = await signIn(
    page,
    "structure-" + info.project.name + "@example.test",
    password,
  );
  const project = workspace.projects[0].id;
  const planning = "/planung?project=" + project;
  await page.goto(planning);

  const system = page.getByRole("link", { name: "Demo-Heizung", exact: true });
  await system.press("Enter");
  await expect(page.getByRole("navigation", { name: "Anlagenpfad" })).toContainText("SONN_1_HEI");
  const systemId = new URL(page.url()).searchParams.get("anlage");
  expect(systemId).toBeTruthy();

  await page.getByRole("link", { name: "Feldgeräte und BACnet öffnen" }).click();
  await expect(page).toHaveURL((url) => url.searchParams.get("system") === systemId);
  await expect(page.getByText("Live verbunden", { exact: true })).toBeVisible();
  const devices = page.getByRole("table", { name: "Feldgeräte", exact: true });
  await expect(devices.getByRole("textbox", { name: "Kennzeichen" })).toHaveValue("T01");
  await devices.getByRole("button", { name: "BACnet-Objekte", exact: true }).click();
  const points = page.getByRole("table", { name: "BACnet-Objekte · T01" });
  await expect(points.getByRole("textbox", { name: "Fixtext" })).toHaveCount(2);
  await expect(points.getByRole("textbox", { name: "Fixtext" }).first()).toHaveValue(
    "Raumtemperatur",
  );
  await expect(points.getByRole("combobox", { name: "Objekttyp" }).first()).toBeVisible();

  await page.getByRole("button", { name: "Eintrag hinzufügen", exact: true }).click();
  const create = page.getByRole("form", { name: "Eintrag hinzufügen" });
  await create.getByLabel("Kennzeichen", { exact: true }).fill("SPS-T02");
  await create.getByLabel("Name", { exact: true }).fill("Zuluftfühler");
  await create.getByRole("button", { name: "Feldgerät als Entwurf hinzufügen" }).click();
  await page.getByRole("button", { name: "Entwurf speichern", exact: true }).click();
  await expect(page.getByRole("button", { name: "Entwurf speichern", exact: true })).toHaveCount(0);
  await expect(page.getByText("Live verbunden", { exact: true })).toBeVisible();
  await expect(devices.getByRole("textbox", { name: "Kennzeichen" })).toHaveCount(2);
  await expect(
    devices
      .locator('[data-editor-field="designation"]')
      .evaluateAll((fields) => fields.map((field) => (field as HTMLInputElement).value).sort()),
  ).resolves.toEqual(["SPS-T02", "T01"]);

  await page.goto(planning);
  await page.getByRole("link", { name: "Nicht zugeordnete Feldgeräte öffnen" }).click();
  await expect(page).toHaveURL((url) => url.searchParams.get("system") === "unassigned");
  await expect(page.getByText("Live verbunden", { exact: true })).toBeVisible();
  await expect(devices.getByRole("textbox", { name: "Kennzeichen" })).toHaveValue("V01");
  await devices.getByRole("button", { name: "BACnet-Objekte", exact: true }).click();
  await expect(page.getByText("Für dieses Feldgerät gibt es keine BACnet-Objekte.")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
    await page.evaluate(() => window.innerWidth),
  );
});
