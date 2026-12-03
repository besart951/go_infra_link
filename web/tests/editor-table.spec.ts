import { expect, test } from "@playwright/test";
import { signIn } from "./oidc.fixture";

test("bearbeitet das Feldgeräteraster per Tastatur, Auswahl, Mehrfachbearbeitung und Löschen", async ({
  page,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale Dex-Teststack wird benötigt.");
  await page.goto("/");
  const workspace = await signIn(page, "tabelle-" + info.project.name + "@example.test", password);
  const path = "/api/projects/" + workspace.projectId;
  type Row = { id: string; kind: string; values: { designation?: string; name?: string } };
  const devices = async () =>
    ((await (await page.request.get(path + "/snapshot")).json()).rows as Row[]).filter(
      (row) => row.kind === "device",
    );
  const [t01, v01] = ["T01", "V01"].map((code) =>
    devices().then((rows) => rows.find((row) => row.values.designation === code)!),
  );
  const first = await t01;
  const second = await v01;
  await page.goto("/workspace?project=" + workspace.projectId);
  await expect(page.getByText("Live verbunden", { exact: true })).toBeVisible();

  // Arrow keys move between rows in the same column, Ctrl+Home jumps to the first cell.
  await page.locator("#cell-" + first.id + "-name").focus();
  await page.keyboard.press("ArrowDown");
  await expect(page.locator("#cell-" + second.id + "-name")).toBeFocused();
  await page.keyboard.press("ArrowUp");
  await expect(page.locator("#cell-" + first.id + "-name")).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.locator("#cell-" + second.id + "-name")).toBeFocused();
  await page.keyboard.press("Control+Home");
  await expect(page.locator("#cell-" + first.id + "-designation")).toBeFocused();

  // Select every device on the page and set one field for all of them.
  await page.getByRole("checkbox", { name: "Alle Feldgeräte dieser Seite auswählen" }).check();
  await expect(page.getByLabel("Auswahl")).toContainText("2 Feldgeräte ausgewählt");
  await page.getByRole("button", { name: "Mehrfach bearbeiten" }).click();
  const bulk = page.getByRole("form", { name: "Mehrfach bearbeiten" });
  await bulk.getByLabel("Feld").selectOption({ label: "Name" });
  await bulk.getByLabel("Neuer Wert").fill("Sammelname");
  await bulk.getByRole("button", { name: "Auf 2 Geräte anwenden" }).click();
  await expect(page.getByText("2 Zeilen mit Entwürfen")).toBeVisible();
  await expect(page.locator("#cell-" + second.id + "-name")).toHaveValue("Sammelname");
  await page.getByRole("button", { name: "Prüfen", exact: true }).click();
  const review = page.getByRole("dialog", { name: /Entwurf prüfen/ });
  await expect(review.getByRole("listitem")).toHaveCount(2);
  await expect(review).toContainText("Sammelname");
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Alle Entwürfe verwerfen" }).click();

  // A selected device is deleted when the draft is saved.
  await page.getByRole("checkbox", { name: "Auswählen: V01" }).check();
  await page.getByRole("button", { name: "Ausgewählte löschen vormerken" }).click();
  await page.getByRole("button", { name: "Entwurf speichern" }).click();
  await expect(page.getByText("Gespeichert.", { exact: true })).toBeVisible();
  await expect.poll(async () => (await devices()).some((row) => row.id === second.id)).toBe(false);

  // Columns can be hidden and rows grouped from the view menu.
  await page.getByRole("button", { name: "Ansicht" }).click();
  await page.getByRole("group", { name: "Spalten" }).getByLabel("Name", { exact: true }).uncheck();
  await page.getByLabel("Gruppieren").selectOption({ label: "Nach SPS-System" });
  await page.keyboard.press("Escape");
  await expect(page.getByRole("columnheader", { name: /^Name/ })).toHaveCount(0);
  await expect(page.getByRole("columnheader", { name: /Demo-Heizung/ })).toBeVisible();
});
