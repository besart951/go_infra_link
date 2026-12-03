import { expect, test, type Page } from "@playwright/test";
import { signIn } from "./oidc.fixture";
import { projectTab, sidebarLink } from "./navigation";

async function navigate(page: Page, name: string) {
  const target = page
    .getByRole("navigation", { name: "Navigation" })
    .getByRole("link", { name, exact: true });
  if (!(await target.isVisible()))
    await page.getByRole("button", { name: "Navigation umschalten" }).click();
  await target.click();
  await expect(page.getByRole("heading", { name, level: 1 })).toBeVisible();
}

test("verwaltet Team und Phasenrechte und ordnet das Team nach Sitzvorschau zu", async ({
  page,
  browser,
  baseURL,
}, info) => {
  test.setTimeout(100_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password) throw new Error("Der lokale Dex-Teststack wird benötigt.");
  const ownerEmail = "org-owner-" + info.project.name + "@example.test";
  const guestEmail = "org-member-" + info.project.name + "@example.test";
  const { viewport, isMobile, hasTouch, userAgent } = info.project.use;
  const guest = await browser.newContext({ baseURL, viewport, isMobile, hasTouch, userAgent });
  try {
    await page.goto("/");
    const owner = await signIn(page, ownerEmail, password);
    const project = owner.projects.find((item) => item.role === "owner")!;
    await projectTab(page, "Beteiligte");
    await page.getByLabel("E-Mail-Adresse").fill(guestEmail);
    await page.getByLabel("Zugriff auf das Projekt").selectOption("reader");
    await page.getByRole("button", { name: "Einladungslink erstellen" }).click();
    const link = page.getByRole("textbox", { name: "Einladungslink", exact: true });
    await expect(link).toBeVisible();
    const guestPage = await guest.newPage();
    await guestPage.goto(await link.inputValue());
    await signIn(guestPage, guestEmail, password, true);

    await navigate(page, "Teams");
    const dialog = page.getByRole("dialog");
    await page.getByRole("button", { name: "Team erstellen" }).click();
    await dialog.getByLabel("Teamname").fill("Fachplanung");
    await dialog.getByLabel("Beschreibung").fill("Planung und Inbetriebnahme");
    await dialog.getByRole("button", { name: "Speichern" }).click();
    const team = page.getByRole("article", { name: "Fachplanung" });
    await team.getByRole("button", { name: "Mitglied hinzufügen" }).click();
    await dialog
      .getByRole("combobox", { name: "Person", exact: true })
      .selectOption({ label: guestEmail });
    await dialog.getByRole("combobox", { name: "Teamrolle", exact: true }).selectOption("member");
    await dialog.getByRole("button", { name: "Speichern" }).click();
    await expect(team.getByText(guestEmail)).toBeVisible();

    await navigate(page, "Firmenrollen & Phasen");
    await page.getByRole("button", { name: "Projektphase erstellen" }).click();
    await dialog.getByLabel("Phasenname").fill("Inbetriebnahme");
    await dialog.getByRole("button", { name: "Speichern" }).click();
    await expect(dialog).toHaveCount(0);
    await page.getByRole("button", { name: "Firmenrolle erstellen" }).click();
    await dialog.getByLabel("Rollenname").fill("Fachleitung");
    await dialog
      .getByRole("combobox", { name: "Inbetriebnahme", exact: true })
      .selectOption("write");
    await dialog.getByRole("button", { name: "Speichern" }).click();
    await expect(page.getByText("Inbetriebnahme · Bearbeiten")).toBeVisible();

    await sidebarLink(page, project.name);
    await projectTab(page, "Einstellungen");
    await page.getByLabel("Aktive Projektphase").selectOption({ label: "Inbetriebnahme" });
    await page.getByRole("button", { name: "Phase speichern" }).click();
    await expect(page.getByText("Projektphase gespeichert.")).toBeVisible();
    await projectTab(page, "Beteiligte");
    await page.getByRole("button", { name: "Person oder Team zuordnen" }).click();
    await dialog
      .getByRole("combobox", { name: "Zuordnung für", exact: true })
      .selectOption({ label: "Team" });
    await dialog
      .getByRole("combobox", { name: "Team", exact: true })
      .selectOption({ label: "Fachplanung" });
    await dialog
      .getByRole("combobox", { name: "Projektzugriff", exact: true })
      .selectOption("editor");
    await dialog
      .getByRole("combobox", { name: "Phasenrechte", exact: true })
      .selectOption({ label: "Auf Firmenrollen beschränken" });
    await dialog.getByRole("checkbox", { name: "Fachleitung" }).check();
    await dialog.getByRole("button", { name: "Sitzplätze prüfen" }).click();
    await expect(dialog.getByRole("status")).toContainText(
      "Zusätzlich benötigte Bearbeitungssitze: 1",
    );
    await dialog.getByRole("button", { name: "Zuordnung speichern" }).click();
    const participant = page
      .getByRole("region", { name: "Projektbeteiligte" })
      .getByRole("listitem")
      .filter({ hasText: guestEmail });
    await expect(participant).toContainText("Bearbeiten · Fachleitung");
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      viewport!.width,
    );

    await guestPage.reload();
    await expect(guestPage.getByText("Bearbeiten", { exact: true })).toBeVisible();
    const snapshot = () =>
      guestPage.request.get("/api/projects/" + project.id + "/snapshot").then((r) => r.json());
    expect((await snapshot()).canWrite).toBe(true);
    const liveEditor = await guest.newPage();
    await liveEditor.goto("/workspace?project=" + project.id);
    await expect(liveEditor.getByText("Live verbunden", { exact: true })).toBeVisible();
    await navigate(guestPage, "Teams");
    await expect(guestPage.getByRole("article", { name: "Fachplanung" })).toContainText(guestEmail);
    await expect(guestPage.getByRole("button", { name: "Mitglied hinzufügen" })).toHaveCount(0);

    await participant.getByRole("button", { name: "Zugriff bearbeiten" }).click();
    await dialog.getByRole("checkbox", { name: "Fachleitung" }).uncheck();
    await dialog.getByRole("button", { name: "Sitzplätze prüfen" }).click();
    await dialog.getByRole("button", { name: "Zuordnung speichern" }).click();
    await expect(participant).toContainText("Keine Phasenrechte");
    await expect
      .poll(async () =>
        (await guestPage.request.get("/api/projects/" + project.id + "/snapshot")).status(),
      )
      .toBe(403);
    await expect(
      liveEditor.getByText("Sie haben keinen Zugriff auf dieses Projekt.", { exact: true }),
    ).toBeVisible();
    await expect(liveEditor.getByRole("table")).toHaveCount(0);
  } finally {
    await guest.close();
  }
});
