import { expect, test } from "@playwright/test";
import { signIn } from "./oidc.fixture";
import { createCatalogEntry, showColumns } from "./navigation";

test("bildet das Kennzeichen aus Anlage, Anlagenteil, Apparat und Nummer und sortiert das Raster", async ({
  page,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale Dex-Teststack wird benötigt.");
  await page.goto("/");
  const workspace = await signIn(page, "raster-" + info.project.name + "@example.test", password);
  const project = workspace.projectId;
  const path = "/api/projects/" + project;

  let form = await createCatalogEntry(page, "system_part", "Pumpe");
  await form.getByLabel("Code").fill("PU");
  await form.getByRole("button", { name: "Speichern" }).click();
  await expect(form).toHaveCount(0);
  form = await createCatalogEntry(page, "device_type", "Fühler");
  await form.getByLabel("Code").fill("FUE");
  await form.getByLabel("Anlagenteil").selectOption({ label: "Pumpe" });
  await form.getByRole("button", { name: "Speichern" }).click();
  await expect(page.getByRole("row", { name: /Fühler/ })).toContainText("FUE");

  const snapshot = await (await page.request.get(path + "/snapshot")).json();
  const t01 = snapshot.rows.find(
    (row: { kind: string; values: { designation: string } }) => row.values.designation === "T01",
  );
  await page.goto("/workspace?project=" + project);
  await page.getByRole("button", { name: "Zuordnungen für T01 bearbeiten" }).click();
  const mapping = page.getByRole("form", { name: "Gerät zuordnen" });
  await mapping.getByLabel("SPS-System").selectOption({ label: "Demo-Heizung" });
  await mapping.getByRole("button", { name: "Zuordnung speichern" }).click();
  await expect(mapping).toHaveCount(0);

  await showColumns(page, "Weitere Felder");
  const row = page.locator('[data-row-id="' + t01.id + '"]');
  await row.locator("#cell-" + t01.id + "-systemPartId").selectOption({ label: "Pumpe" });
  await row.locator("#cell-" + t01.id + "-apparatId").selectOption({ label: "Fühler" });
  await row.locator("#cell-" + t01.id + "-number").fill("3");
  const designation = row.locator("#cell-" + t01.id + "-designation");
  await expect(designation).toHaveText(/^SONN_1_\d{4}_[A-Z0-9]+_PUFUE03$/);
  await page.getByRole("button", { name: "Entwurf speichern" }).click();
  await expect(page.getByText("Gespeichert.", { exact: true })).toBeVisible();

  await page.reload();
  await page.getByRole("button", { name: "Ansicht" }).click();
  await expect(page.getByLabel("Weitere Felder")).toBeChecked();
  await page.keyboard.press("Escape");
  await expect(row.locator("#cell-" + t01.id + "-designation")).toHaveText(/PUFUE03$/);
  const header = page.getByRole("columnheader", { name: /Kennzeichen/ });
  await expect(header).toHaveAttribute("aria-sort", "ascending");
  await header.getByRole("button").click();
  await expect(header).toHaveAttribute("aria-sort", "descending");
  const first = page.locator("tbody tr[data-row-id]").first();
  await expect(first).toHaveAttribute("data-row-id", /.+/);
});
