import { expect, test, type BrowserContext } from "@playwright/test";
import { signIn } from "./oidc.fixture";
import { projectTab } from "./navigation";

test("zeigt Anwesende mit Ort und entfernt sie nach Entzug des Zugriffs", async ({
  page: owner,
  browser,
  baseURL,
}, info) => {
  test.setTimeout(120_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password || !baseURL) throw new Error("Der lokale Dex-Teststack wird benötigt.");
  const ownerEmail = `team-${info.project.name}@example.test`;
  const guestEmail = `team-guest-${info.project.name}@example.test`;
  const { viewport, isMobile, hasTouch, userAgent } = info.project.use;
  let context: BrowserContext | undefined;
  try {
    await owner.goto("/");
    const workspace = await signIn(owner, ownerEmail, password);
    const project = workspace.projects[0];
    const path = "/api/projects/" + project.id;
    await expect(owner.getByText("Live verbunden", { exact: true })).toBeVisible();
    const present = owner.getByRole("list", { name: "Gerade im Projekt" }).getByRole("listitem");
    await expect(present).toHaveCount(1);

    await projectTab(owner, "Beteiligte");
    await owner.getByLabel("E-Mail-Adresse").fill(guestEmail);
    await owner.getByLabel("Zugriff auf das Projekt").selectOption("editor");
    await owner.getByRole("button", { name: "Einladungslink erstellen" }).click();
    const link = owner.getByRole("textbox", { name: "Einladungslink", exact: true });
    await expect(link).toBeVisible();
    const url = await link.inputValue();
    await projectTab(owner, "Feldgeräte");
    await expect(owner.getByText("Live verbunden", { exact: true })).toBeVisible();

    context = await browser.newContext({ baseURL, viewport, isMobile, hasTouch, userAgent });
    const guest = await context.newPage();
    await guest.goto(url);
    await signIn(guest, guestEmail, password, true);
    await expect(guest.getByText("Live verbunden", { exact: true })).toBeVisible();
    await expect(present).toHaveCount(2);
    await expect(
      owner.getByRole("button", { name: "Benachrichtigungen, 1 ungelesen" }),
    ).toBeVisible({
      timeout: 40_000,
    });

    // The guest works on a device; the owner sees where.
    await guest.locator("tr[data-row-id] input").first().focus();
    const guestEntry = present.filter({ hasText: guestEmail });
    await expect(guestEntry).toContainText(/Feldgeräte · \S+/);

    // After removal the guest disappears and receives no presence any more.
    const members = (await (await owner.request.get(path + "/members")).json()) as {
      id: string;
      email: string;
    }[];
    const member = members.find((item) => item.email === guestEmail);
    if (!member) throw new Error("Eingeladene Person fehlt");
    const removed = await owner.request.post(path + "/members/" + member.id, {
      headers: { Origin: new URL(baseURL).origin },
      data: { role: "removed", phases: null },
    });
    expect(removed.ok()).toBe(true);
    await expect(present).toHaveCount(1, { timeout: 20_000 });
    await expect(guest.getByRole("list", { name: "Gerade im Projekt" })).toHaveCount(0, {
      timeout: 20_000,
    });

    // A former member keeps the notice but cannot follow it into the project.
    await guest.goto("/benachrichtigungen");
    await expect(
      guest.getByRole("main").getByText("Sie wurden zum Projekt hinzugefügt"),
    ).toBeVisible();
    await expect(
      guest.getByRole("main").getByText("Kein Zugriff mehr auf dieses Projekt"),
    ).toBeVisible();
    await expect(guest.getByRole("link", { name: project.name })).toHaveCount(0);

    await owner.goto("/benachrichtigungen");
    await expect(
      owner.getByRole("main").getByText(guestEmail + " hat die Einladung angenommen"),
    ).toBeVisible();
    await expect(owner.getByRole("main").getByRole("link", { name: project.name })).toBeVisible();
    await owner.getByRole("button", { name: "Alle als gelesen markieren" }).click();
    await expect(
      owner.getByRole("button", { name: "Benachrichtigungen", exact: true }),
    ).toBeVisible();
  } finally {
    await context?.close();
  }
});
