import { expect, test } from "@playwright/test";
import { signIn } from "./oidc.fixture";

test("prüft GA-Profile, exportiert die Datenpunktliste und speichert eine Vorlage erst über den Entwurf", async ({
  page,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale OIDC-Teststack wird benötigt.");
  await page.goto("/");
  const workspace = await signIn(page, "ga-" + info.project.name + "@example.test", password);
  const project = workspace.projects[0].id;
  const api = "/api/projects/" + project;
  await page.goto("/ga-pruefung?project=" + project);
  await expect(page.getByRole("heading", { name: "GA-Planungsprüfung" })).toBeVisible();
  await expect(page.getByText("2 Feldgeräte · 2 Datenpunkte · 2 Befunde")).toBeVisible();
  await page.locator(".ga-finding-group summary").filter({ hasText: "Anlagenzuordnung" }).click();
  const finding = page.getByRole("link", { name: /Datensatz öffnen für V01/ });
  await expect(finding).toHaveAttribute("href", /system=unassigned&geraet=[0-9a-f-]{36}/);
  const findingURL = new URL((await finding.getAttribute("href")) ?? "", page.url());
  const findingDevice = findingURL.searchParams.get("geraet");

  const list = page.getByRole("table", { name: "Demo-Heizung" });
  await expect(list.getByText("Raumtemperatur", { exact: true }).first()).toBeVisible();
  const downloaded = page.waitForEvent("download");
  await page.getByRole("link", { name: "CSV herunterladen" }).click();
  expect((await downloaded).suggestedFilename()).toBe(
    "infralink-datenpunkte-eth-planungsabgleich-2023-v1.csv",
  );
  const csv = await page.request.get(api + "/profiles/eth-planungsabgleich-2023-v1/points.csv");
  expect(await csv.text()).toContain("Demo-Heizung;T01;Raumtemperatur");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
    await page.evaluate(() => window.innerWidth),
  );

  await finding.click();
  const target = page.locator("#cell-" + findingDevice + "-designation");
  await expect(target).toHaveValue("V01");
  await expect(target).toBeFocused();
  await page.goBack();

  await page.getByLabel("Profilversion").selectOption("kbob-bacnet-2021-v1");
  await expect(
    page.getByRole("link", { name: "Leitfaden zur KBOB-Empfehlung BACnet Anwendung" }),
  ).toBeVisible();
  await expect(page.getByText("2 Feldgeräte · 2 Datenpunkte · 0 Befunde")).toBeVisible();
  await expect(page.getByRole("link", { name: "Als Editor-Entwurf öffnen" })).toHaveCount(2);
  await page
    .getByRole("article")
    .filter({
      has: page.getByRole("heading", { name: "Ventilator mit Betriebsrückmeldung" }),
    })
    .getByRole("link", { name: "Als Editor-Entwurf öffnen" })
    .click();

  await page.getByRole("button", { name: "GA-Vorlage prüfen" }).click();
  await expect(page.getByText("BI 1 · Ventilator Betrieb")).toBeVisible();
  const code = "GA-V01";
  await page.getByLabel("Kennzeichen des neuen Feldgeräts").fill(code);
  await page.getByRole("button", { name: "GA-Vorlage als Entwurf laden" }).click();
  await expect(page.getByText("3 Zeilen mit Entwürfen")).toBeVisible();
  const readSaved = async () => {
    const res = await page.request.get(api + "/snapshot");
    return (await res.json()).rows as {
      parentId: string;
      id: string;
      values: { designation?: string; fixedText?: string };
    }[];
  };
  expect((await readSaved()).some((row) => row.values.designation === code)).toBe(false);
  await page.getByRole("button", { name: "Entwurf speichern" }).click();
  await expect
    .poll(async () => {
      const rows = await readSaved();
      const device = rows.find((row) => row.values.designation === code);
      return rows
        .filter((row) => row.parentId === device?.id)
        .map((row) => row.values.fixedText)
        .sort();
    })
    .toEqual(["Ventilator Betrieb", "Ventilator Freigabe"]);
});
