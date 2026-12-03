import { expect, test } from "@playwright/test";
import type { Workspace } from "../src/lib/workspace/api";
import { projectTab } from "./navigation";

const planning = { id: "plan", name: "Planungsbüro Birke" };
const atelier = { id: "atelier", name: "Atelier West" };
const room = { id: "raum", name: "Technikraum", role: "owner", canWrite: true } as const;
const archive = { id: "archiv", name: "Materialarchiv", role: "reader", canWrite: false } as const;

const workspace: Workspace = {
  tenants: [planning],
  tenantId: planning.id,
  projects: [archive, room],
  projectId: room.id,
  email: "planung@example.test",
};

test("übergibt die Einladung einmalig aus dem Fragment im POST-Body", async ({ page, baseURL }) => {
  await page.route("**/api/workspace", (route) => route.fulfill({ status: 401 }));
  await page.route("**/api/auth/invite-login", (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().postDataJSON()).toEqual({ invite: "ein+mal" });
    return route.fulfill({ json: { url: new URL("/provider-test", baseURL).href } });
  });
  await page.route("**/provider-test", (route) => route.fulfill({ body: "Testanmeldung" }));
  await page.goto("/#invite=ein%2Bmal");
  await expect(page).toHaveURL(/\/workspace$/);
  await page.getByRole("button", { name: "Anmelden und Einladung annehmen" }).click();
  await expect(page).toHaveURL(/\/provider-test$/);
});
test("öffnet das zugewiesene Projekt und erstellt eine Einladung mit der gewählten Rolle", async ({
  page,
  baseURL,
}) => {
  await page.route("**/api/workspace", (route) => route.fulfill({ json: workspace }));
  const url = new URL("/workspace#invite=synthetisch", baseURL).href;
  await page.route("**/api/projects/raum/invitations", (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().postDataJSON()).toEqual({ email: "gast@example.test", role: "editor" });
    return route.fulfill({ json: { url } });
  });
  await page.goto("/workspace");
  await expect(page.getByRole("heading", { name: "Technikraum" })).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Mandant" })).toHaveCount(0);
  await projectTab(page, "Beteiligte");
  const email = page.getByLabel("E-Mail-Adresse");
  await page.getByRole("button", { name: "Einladungslink erstellen" }).click();
  await expect(email).toBeFocused();
  await expect(email).toHaveAttribute("aria-invalid", "true");
  await email.fill("gast@example.test");
  await page.getByLabel("Zugriff auf das Projekt").selectOption("editor");
  await page.getByRole("button", { name: "Einladungslink erstellen" }).click();
  await expect(page.getByLabel("Einladungslink", { exact: true })).toHaveValue(url);
  await expect(page.getByRole("button", { name: "Link kopieren" })).toBeEnabled();
  await page.getByLabel("Projekt auswählen").selectOption("archiv");
  await expect(page.getByText("Dieses Projekt ist für Sie schreibgeschützt.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Person einladen" })).toHaveCount(0);
});

test("wählt bei mehreren Mandanten den Arbeitsbereich und meldet die Sitzung ab", async ({
  page,
}) => {
  let currentTenant = "";
  let signedIn = true;
  await page.route("**/api/workspace", (route) =>
    route.fulfill(
      signedIn
        ? {
            json: {
              ...workspace,
              tenants: [planning, atelier],
              tenantId: currentTenant,
              projectId: "",
              projects: currentTenant ? [archive] : [],
            },
          }
        : { status: 401 },
    ),
  );
  await page.route("**/api/workspace/select", (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().postDataJSON()).toEqual({ tenantId: atelier.id });
    currentTenant = atelier.id;
    return route.fulfill({ status: 204 });
  });
  await page.route("**/api/auth/logout", (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().postDataJSON()).toEqual({});
    signedIn = false;
    return route.fulfill({ status: 204 });
  });
  await page.goto("/workspace?project=raum");
  await expect(
    page.getByText("Wählen Sie den Mandanten, dessen Projekte Sie öffnen möchten."),
  ).toBeVisible();
  await page.getByLabel("Mandant", { exact: true }).selectOption(atelier.id);
  await page.getByRole("button", { name: "Wechseln" }).click();
  await expect(page.getByRole("heading", { name: archive.name })).toBeVisible();
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth > innerWidth);
  expect(overflow).toBe(false);
  await page.getByRole("button", { name: "Abmelden" }).click();
  await expect(page.getByRole("link", { name: "Anmelden" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("link", { name: "Anmelden" })).toBeVisible();
});

test("lädt die Berechtigungen nach einer abgewiesenen Einladung neu", async ({ page }) => {
  let revoked = false;
  await page.route("**/api/workspace", (route) =>
    route.fulfill({
      json: { ...workspace, projects: revoked ? [archive] : [room] },
    }),
  );
  await page.route("**/api/projects/raum/invitations", (route) => {
    revoked = true;
    return route.fulfill({ status: 403 });
  });
  await page.goto("/workspace?bereich=beteiligte");
  await page.getByLabel("E-Mail-Adresse").fill("gast@example.test");
  await page.getByRole("button", { name: "Einladungslink erstellen" }).click();
  await expect(page.getByRole("heading", { name: archive.name })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Person einladen" })).toHaveCount(0);
});

test("zeigt bei einer Schreibsperre auch für Projektverantwortliche keine Einladung an", async ({
  page,
}) => {
  await page.route("**/api/workspace", (route) =>
    route.fulfill({
      json: { ...workspace, projects: [{ ...room, canWrite: false }] },
    }),
  );
  await page.goto("/workspace");
  await expect(page.getByText("Dieses Projekt ist für Sie schreibgeschützt.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Person einladen" })).toHaveCount(0);
});

test("erklärt abgewiesene Anmeldungen und Einladungen auf Deutsch", async ({ page }) => {
  await page.route("**/api/workspace", (route) => route.fulfill({ status: 401 }));
  await page.goto("/workspace?error=login");
  await expect(page.getByRole("link", { name: "Anmelden" })).toBeVisible();
  await expect(page.getByRole("status")).toContainText(
    "Die Anmeldung konnte nicht abgeschlossen werden.",
  );
  await page.goto("/workspace?error=invitation");
  await expect(page.getByRole("link", { name: "Anmelden" })).toBeVisible();
  await expect(page.getByRole("status")).toContainText(
    "Die Einladung ist ungültig, abgelaufen oder gehört zu einem anderen Konto.",
  );
  await expect(page.getByRole("link", { name: "Anmelden" })).toBeVisible();
});

test("erklärt belegte Bearbeitungssitze beim Öffnen einer Einladung", async ({ page }) => {
  await page.route("**/api/workspace", (route) => route.fulfill({ status: 401 }));
  await page.goto("/workspace?error=seats");
  await expect(page.getByText(/Für diese Einladung ist kein Bearbeitungssitz frei/)).toBeVisible();
});
test("lässt nach Entzug des aktiven Mandanten den verbleibenden auswählen", async ({ page }) => {
  await page.route("**/api/workspace", (route) =>
    route.fulfill({
      json: { ...workspace, tenants: [atelier], tenantId: "", projectId: "", projects: [] },
    }),
  );
  await page.goto("/workspace");
  await page.getByLabel("Mandant", { exact: true }).selectOption(atelier.id);
  await expect(page.getByRole("button", { name: "Wechseln" })).toBeEnabled();
});

test("öffnet die gefilterte Projektliste über die gemeinsame Navigation", async ({ page }) => {
  await page.route("**/api/workspace", (route) => route.fulfill({ json: workspace }));
  await page.goto("/workspace");
  await expect(page.getByRole("heading", { name: room.name, level: 1 })).toBeVisible();
  const navigation = page.getByRole("navigation", { name: "Navigation", exact: true });
  const toggle = page.getByRole("button", { name: "Navigation umschalten" });
  if ((page.viewportSize()?.width ?? 0) < 900) {
    await expect(navigation).toBeHidden();
    await toggle.focus();
    await page.keyboard.press("Enter");
    await expect(navigation.getByRole("link", { name: "Alle Projekte" })).toBeVisible();
    const drawer = page.getByRole("dialog", { name: "Arbeitsbereich" });
    await expect(drawer).toBeVisible();
    await page.keyboard.press("Tab");
    expect(await drawer.evaluate((element) => element.contains(document.activeElement))).toBe(true);
    await page.keyboard.press("Escape");
    await expect(navigation).toBeHidden();
    await expect(toggle).toBeFocused();
    await toggle.click();
  }
  await expect(navigation.getByRole("link", { name: room.name })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await navigation.getByRole("link", { name: "Alle Projekte" }).click();
  const list = page.getByRole("region", { name: "Projektliste" });
  await expect(list.getByRole("row")).toHaveCount(3);
  await list.getByRole("searchbox", { name: "Projekte suchen" }).fill("archiv");
  await expect(list.getByRole("row")).toHaveCount(2);
  await list.getByRole("link", { name: archive.name }).click();
  await expect(page).toHaveURL(/\?project=archiv$/);
  await expect(page.getByRole("heading", { name: archive.name, level: 1 })).toBeVisible();
  await expect(page.getByText("Dieses Projekt ist für Sie schreibgeschützt.")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
    page.viewportSize()!.width,
  );
});
