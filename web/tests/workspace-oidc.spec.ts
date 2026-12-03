import { expect, test } from "@playwright/test";
import { signIn } from "./oidc.fixture";
import { projectTab } from "./navigation";

test("meldet zwei Konten über Dex an und öffnet die Einladung im richtigen Mandanten", async ({
  page,
  browser,
  baseURL,
}, testInfo) => {
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password)
    throw new Error("Für den OIDC-Browsertest wird der lokale Dex-Teststack benötigt.");
  const ownerEmail = `alice-${testInfo.project.name}@example.test`;
  const invitedRole = testInfo.project.name === "desktop" ? "editor" : "reader";
  const canWrite = invitedRole === "editor";
  const guestEmail = `bob-${testInfo.project.name}@example.test`;
  const { viewport, isMobile, hasTouch, userAgent } = testInfo.project.use;
  const guest = await browser.newContext({ baseURL, viewport, isMobile, hasTouch, userAgent });
  try {
    await page.goto("/");
    const owner = await signIn(page, ownerEmail, password);
    await expect(page.getByText("Mein Demobüro", { exact: true })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Schulhaus Sonnenrain" })).toBeVisible();
    await expect(page.getByText("Projektverantwortung", { exact: true })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      page.viewportSize()!.width,
    );
    const project = owner.projects.find((item) => item.role === "owner");
    expect(project?.canWrite).toBe(true);
    expect(owner.tenantId).toBeTruthy();
    await projectTab(page, "Beteiligte");
    await page.getByLabel("E-Mail-Adresse").fill(guestEmail);
    await page.getByLabel("Zugriff auf das Projekt").selectOption(invitedRole);
    await page.getByRole("button", { name: "Einladungslink erstellen" }).click();
    const link = page.getByRole("textbox", { name: "Einladungslink", exact: true });
    await expect(link).toBeVisible();

    const guestPage = await guest.newPage();
    await guestPage.goto(await link.inputValue());
    const invited = await signIn(guestPage, guestEmail, password, true);
    expect(invited.tenantId).toBe(owner.tenantId);
    expect(invited.projectId).toBe(project?.id);
    expect(invited.projects).toContainEqual({ ...project, role: invitedRole, canWrite });
    await expect(guestPage.getByRole("heading", { name: "Schulhaus Sonnenrain" })).toBeVisible();
    await expect(
      guestPage.getByText(canWrite ? "Bearbeiten" : "Lesen", { exact: true }),
    ).toBeVisible();
    await expect(guestPage.getByText("Dieses Projekt ist für Sie schreibgeschützt.")).toHaveCount(
      canWrite ? 0 : 1,
    );
    await expect(guestPage.getByRole("heading", { name: "Person einladen" })).toHaveCount(0);

    await guestPage.getByRole("button", { name: "Abmelden" }).click();
    await expect(guestPage.getByRole("link", { name: "Anmelden", exact: true })).toBeVisible();
    expect((await guest.request.get("/api/workspace")).status()).toBe(401);
    await page.reload();
    await expect(page.getByText(ownerEmail, { exact: true })).toBeVisible();
  } finally {
    await guest.close();
  }
});
