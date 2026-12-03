import { expect, test } from "@playwright/test";
import { signIn } from "./oidc.fixture";
import { projectTab, sidebarLink } from "./navigation";

test("pflegt Objektdaten mit Versionen und übernimmt eine Vorlage ins Projekt", async ({
  page,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale Dex-Teststack wird benötigt.");
  await page.goto("/");
  const workspace = await signIn(page, "vorlagen-" + info.project.name + "@example.test", password);
  await sidebarLink(page, "Objektdaten");
  await expect(page.getByRole("heading", { name: "Objektdaten", level: 1 })).toBeVisible();
  const list = page.getByRole("region", { name: "Vorlagen" });
  await expect(list.getByRole("link")).toHaveText(["Temperaturfühler", "Ventil stetig"]);

  await page.getByRole("button", { name: "Vorlage erstellen" }).click();
  const form = page.getByRole("form", { name: "Vorlage bearbeiten" });
  await form.getByLabel("Vorlagenname").fill("Pumpe");
  await form.getByLabel("Name des Feldgeräts").fill("Umwälzpumpe");
  await form.getByRole("button", { name: "Objekt hinzufügen" }).click();
  const first = form.getByRole("group", { name: "Objekt 1" });
  await first.getByLabel("Festtext").fill("Betrieb");
  await first.getByLabel("Objekttyp").selectOption("BI");
  await first.getByLabel("Objektnummer").fill("1");
  await form.getByRole("button", { name: "Vorlage speichern" }).click();
  await expect(form).toHaveCount(0);
  const detail = page.getByRole("region", { name: "Pumpe" });
  await expect(detail.getByRole("row")).toHaveCount(2);

  await detail.getByRole("button", { name: "Bearbeiten" }).click();
  await form.getByRole("button", { name: "Objekt hinzufügen" }).click();
  const second = form.getByRole("group", { name: "Objekt 2" });
  await second.getByLabel("Festtext").fill("Störung");
  await second.getByLabel("Objekttyp").selectOption("BI");
  await second.getByLabel("Objektnummer").fill("2");
  await form.getByRole("button", { name: "Neue Version speichern" }).click();
  await expect(form).toHaveCount(0);
  await expect(detail).toContainText("Aktive Version 2");
  await expect(detail.getByRole("row")).toHaveCount(3);

  await page.goto("/planung?project=" + workspace.projectId);
  await projectTab(page, "Objektvorlagen");
  const library = page.getByRole("form", { name: "Aus Objektdaten übernehmen" });
  await library
    .getByLabel("Aus Objektdaten übernehmen")
    .selectOption({ label: "Pumpe · Version 2" });
  await library.getByRole("button", { name: "Übernehmen" }).click();
  await expect(page.getByText("Version 1 · aus Objektdaten Version 2")).toBeVisible();
  await page.getByRole("button", { name: "Anwenden" }).click();
  const apply = page.getByRole("form", { name: "Objektvorlage bearbeiten" });
  await apply.getByLabel("Kennzeichen des neuen Feldgeräts").fill("P01");
  await apply.getByRole("button", { name: "Gerät aus Vorlage erstellen" }).click();
  await expect(apply).toHaveCount(0);
  const snapshot = await (
    await page.request.get("/api/projects/" + workspace.projectId + "/snapshot")
  ).json();
  const device = snapshot.rows.find(
    (row: { values: { designation?: string } }) => row.values.designation === "P01",
  );
  expect(device.values.name).toBe("Umwälzpumpe");
  expect(
    snapshot.rows.filter((row: { parentId: string }) => row.parentId === device.id),
  ).toHaveLength(2);
});
