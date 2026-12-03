import { expect, test } from "@playwright/test";
import { signIn } from "./oidc.fixture";
import { createCatalogEntry, sidebarLink } from "./navigation";

test("pflegt Stammdaten ohne Projekt und stellt einen früheren Stand wieder her", async ({
  page,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale Dex-Teststack wird benötigt.");
  await page.goto("/");
  await signIn(page, "stammdaten-" + info.project.name + "@example.test", password);
  await sidebarLink(page, "Kataloge");
  await expect(page.getByRole("heading", { name: "Kataloge", level: 1 })).toBeVisible();
  const kinds = page.getByRole("navigation", { name: "Kataloge nach Art" });
  await expect(kinds.getByRole("link")).toHaveText([
    "Anlagentypen",
    "Anlagenteile",
    "Apparate",
    "Zustandstexte",
    "Einheiten",
  ]);

  const form = await createCatalogEntry(page, "system_type", "Lüftung");
  await form.getByLabel("Typcode").fill("LUE");
  await form.getByLabel("Erste Nummer").fill("1");
  await form.getByLabel("Letzte Nummer").fill("9");
  await form.getByRole("button", { name: "Speichern" }).click();
  await expect(form).toHaveCount(0);
  const row = page.getByRole("row", { name: /Lüftung/ });
  await expect(row).toContainText("LUE · 1–9");

  await row.getByRole("button", { name: "Lüftung bearbeiten" }).click();
  await form.getByLabel("Name", { exact: true }).fill("Lüftung Nord");
  await form.getByRole("button", { name: "Speichern" }).click();
  await expect(page.getByRole("row", { name: /Lüftung Nord/ })).toBeVisible();

  await page.getByRole("button", { name: "Lüftung Nord Historie" }).click();
  const history = page.getByRole("dialog", { name: "Historie · Lüftung Nord" });
  await expect(history.getByRole("listitem")).toHaveCount(2);
  await history
    .getByRole("listitem")
    .filter({ hasText: "Erstellt" })
    .getByRole("button", { name: "Diesen Stand wiederherstellen" })
    .click();
  await expect(page.getByRole("dialog", { name: "Historie · Lüftung" })).toBeVisible();
  await expect(page.getByRole("dialog").getByRole("listitem")).toHaveCount(3);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("row", { name: /^Lüftung LUE/ })).toBeVisible();

  await sidebarLink(page, "Alarme");
  await expect(
    page.getByRole("navigation", { name: "Alarme nach Art" }).getByRole("link"),
  ).toHaveText(["Alarmtypen", "Alarmdefinitionen", "Alarmfelder", "Meldeklassen"]);
});
