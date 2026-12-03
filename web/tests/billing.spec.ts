import { expect, test, type Page } from "@playwright/test";
import { signIn } from "./oidc.fixture";
import { projectTab } from "./navigation";

async function checkout(page: Page, company: string, email: string, plan: string) {
  await page.goto("/workspace");
  await page.getByRole("link", { name: "Abonnemente" }).click();
  await expect(page.getByText(/Lokaler Zahlungssimulator/)).toBeVisible();
  await expect(page.getByRole("radio")).toHaveCount(4);
  await page.getByRole("radio", { name: new RegExp(plan) }).check();
  await page.getByLabel("Firma", { exact: true }).fill(company);
  await page.getByLabel("E-Mail-Adresse der verantwortlichen Person").fill(email);
  await page.getByRole("button", { name: "Testbestellung erstellen" }).click();
  await expect(page.getByRole("heading", { name: "Ihre Testbestellung" })).toBeVisible();
  const orderId = new URL(page.url()).searchParams.get("bestellung");
  expect(orderId).toBeTruthy();
  return "/api/billing/orders/" + orderId;
}

test("bezahlt Starter nach Fehlzahlung und bearbeitet das freigeschaltete Projekt mit zwei Sitzen", async ({
  page,
  browser,
  baseURL,
}, info) => {
  test.setTimeout(90_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!baseURL || !password)
    throw new Error("Der lokale Zahlungs- und OIDC-Teststack wird benötigt.");
  const company = "Messwerk " + info.project.name;
  const ownerEmail = `paid-owner-${info.project.name}@example.test`;
  const editorEmail = `paid-editor-${info.project.name}@example.test`;
  const path = await checkout(page, company, ownerEmail, "Starter");
  await page.getByRole("button", { name: "Fehlzahlung simulieren" }).click();
  await expect(page.getByText("Zahlung fehlgeschlagen", { exact: true })).toBeVisible();
  await expect(page.getByText("Erstrechnung", { exact: true })).toHaveCount(0);
  const request = page.waitForRequest(
    (req) => new URL(req.url()).pathname === path + "/simulate" && req.method() === "POST",
  );
  await page.getByRole("button", { name: "Testzahlung wiederholen" }).click();
  await expect(page.getByRole("rowheader", { name: "Erstrechnung" })).toBeVisible();
  const replay = await page.request.post(path + "/simulate", {
    headers: { Origin: baseURL },
    data: (await request).postDataJSON(),
  });
  expect(replay.ok()).toBe(true);
  await page.reload();
  await expect(page.getByRole("rowheader", { name: "Erstrechnung" })).toHaveCount(1);
  const receipt = await (await page.request.get(path)).json();
  expect(receipt.order).toMatchObject({
    status: "active",
    plan: "starter",
    seats: 2,
    monthlyCents: 14900,
    setupCents: 25000,
  });
  expect(receipt.invoices).toHaveLength(1);
  expect(receipt.invoices[0]).toMatchObject({
    initial: true,
    monthlyCents: 14900,
    setupCents: 25000,
  });
  await page.getByRole("link", { name: "Zum Arbeitsbereich" }).click();
  const workspace = await signIn(page, ownerEmail, password);
  expect(workspace.tenantId).toBe(receipt.order.tenantId);
  expect(workspace.projects).toHaveLength(1);
  await expect(page.getByRole("heading", { name: "Erstes Projekt" })).toBeVisible();
  await expect(page.getByText(/Das Projekt enthält noch keine Feldgeräte/)).toBeVisible();
  await page.getByRole("button", { name: "Eintrag hinzufügen" }).click();
  const form = page.getByRole("form", { name: "Eintrag hinzufügen" });
  await form.getByLabel("Kennzeichen").fill("TE-12");
  await form.getByLabel("Name", { exact: true }).fill("Aussenfühler");
  await form.getByRole("button", { name: "Feldgerät als Entwurf hinzufügen" }).click();
  await page.getByRole("button", { name: "Entwurf speichern" }).click();
  await expect(page.getByText("Gespeichert.", { exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "Feldgeräte" })).toBeVisible();
  await projectTab(page, "Beteiligte");
  await page.getByLabel("E-Mail-Adresse (erforderlich)").fill(editorEmail);
  await page.getByLabel("Zugriff auf das Projekt").selectOption("editor");
  await page.getByRole("button", { name: "Einladungslink erstellen" }).click();
  const link = page.getByRole("textbox", { name: "Einladungslink", exact: true });
  await expect(link).toBeVisible();
  const { viewport, isMobile, hasTouch, userAgent } = info.project.use;
  const guest = await browser.newContext({ baseURL, viewport, isMobile, hasTouch, userAgent });
  try {
    const colleague = await guest.newPage();
    await colleague.goto(await link.inputValue());
    const joined = await signIn(colleague, editorEmail, password, true);
    expect(joined.projectId).toBe(workspace.projects[0].id);
    const name = colleague
      .getByRole("table", { name: "Feldgeräte" })
      .getByRole("textbox", { name: "Name", exact: true });
    await expect(name).toHaveValue("Aussenfühler");
    await expect(colleague.getByText("Live verbunden", { exact: true })).toBeVisible();
    await projectTab(page, "Feldgeräte");
    await name.fill("Aussenfühler West");
    await name.press("Enter");
    await colleague.getByRole("button", { name: "Entwurf speichern" }).click();
    await expect(
      page
        .getByRole("table", { name: "Feldgeräte" })
        .getByRole("textbox", { name: "Name", exact: true }),
    ).toHaveValue("Aussenfühler West");
    if ((page.viewportSize()?.width ?? 0) < 900) {
      await page.getByRole("button", { name: "Navigation umschalten" }).click();
    }
    await page.getByRole("link", { name: "Abonnemente" }).click();
    await expect(page.getByText("2 von 2 Bearbeitungssitzen belegt.")).toBeVisible();
  } finally {
    await guest.close();
  }
});

test("berechnet das verhandelte Enterprise-Testangebot und die folgende Monatsrechnung", async ({
  page,
}, info) => {
  test.setTimeout(60_000);
  const path = await checkout(
    page,
    "Testbetrieb Enterprise",
    "vertrag-" + info.project.name + "@example.test",
    "Enterprise",
  );
  await page.getByRole("button", { name: "Testzahlung bestätigen" }).click();
  await expect(page.getByRole("rowheader", { name: "Erstrechnung" })).toBeVisible();
  await page.getByText("Vertragsereignis simulieren", { exact: true }).click();
  await page.getByRole("button", { name: "Ereignis bestätigen" }).click();
  await expect(page.getByRole("rowheader", { name: "Folgerechnung" })).toBeVisible();
  const receipt = await (await page.request.get(path)).json();
  expect(receipt.order).toMatchObject({
    plan: "enterprise",
    monthlyCents: 240000,
    setupCents: 25000,
    seats: 30,
  });
  expect(receipt.invoices).toEqual(
    expect.arrayContaining([
      expect.objectContaining({ initial: true, monthlyCents: 240000, setupCents: 25000 }),
      expect.objectContaining({ initial: false, monthlyCents: 240000, setupCents: 0 }),
    ]),
  );
  await page.getByLabel("Ereignis", { exact: true }).selectOption("change_plan");
  await page.getByLabel("Neues Abo").selectOption("business");
  await page.getByRole("button", { name: "Ereignis bestätigen" }).click();
  await expect(page.getByText("Business", { exact: true })).toBeVisible();
  await expect(page.getByText("Enterprise", { exact: true })).toBeVisible();
  const changed = await (await page.request.get(path)).json();
  expect(changed.subscription).toMatchObject({ plan: "business", monthlyCents: 74900, seats: 15 });
  expect(changed.order.plan).toBe("enterprise");
  expect(changed.invoices).toHaveLength(2);
});
