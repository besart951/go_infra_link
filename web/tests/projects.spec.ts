import { expect, test } from "@playwright/test";
import { signIn } from "./oidc.fixture";
import { projectTab } from "./navigation";

test("erstellt ein Projekt mit Objektvorlage, benennt es um und löscht es", async ({
  page,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale Dex-Teststack wird benötigt.");
  await page.goto("/");
  await signIn(page, "projekte-" + info.project.name + "@example.test", password);
  await page.goto("/workspace?ansicht=projekte");
  await page.getByRole("button", { name: "Projekt erstellen" }).click();
  const form = page.getByRole("form", { name: "Projekt erstellen" });
  await form.getByLabel("Projektname").fill("Neubau Nord");
  await form.getByLabel(/Temperaturfühler/).check();
  await form.getByRole("button", { name: "Projekt erstellen" }).click();
  await expect(page.getByRole("heading", { name: "Neubau Nord", level: 1 })).toBeVisible();

  await projectTab(page, "Objektvorlagen");
  await expect(page.getByText("Temperaturfühler", { exact: true })).toBeVisible();

  await projectTab(page, "Einstellungen");
  await page.getByLabel("Name", { exact: true }).fill("Neubau Nordflügel");
  await page.getByRole("button", { name: "Umbenennen" }).click();
  await expect(page.getByRole("heading", { name: "Neubau Nordflügel", level: 1 })).toBeVisible();

  const remove = page.getByRole("button", { name: "Projekt endgültig löschen" });
  await expect(remove).toBeDisabled();
  await page.getByLabel(/Geben Sie zur Bestätigung/).fill("Neubau Nordflügel");
  await remove.click();
  await expect(page).toHaveURL(/ansicht=projekte/);
  const list = page.getByRole("region", { name: "Projektliste" });
  await expect(list.getByRole("link", { name: "Schulhaus Sonnenrain" })).toBeVisible();
  await expect(list.getByRole("link", { name: "Neubau Nordflügel" })).toHaveCount(0);
});
