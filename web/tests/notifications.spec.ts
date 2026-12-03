import { expect, test } from "@playwright/test";

test("zeigt ungelesene Benachrichtigungen an der Glocke und markiert sie als gelesen", async ({
  page,
}) => {
  await page.route("**/api/workspace", (route) =>
    route.fulfill({
      json: {
        tenants: [{ id: "tenant", name: "Büro" }],
        tenantId: "tenant",
        projectId: "project",
        email: "planer@example.test",
        projects: [{ id: "project", name: "Spital", role: "editor", canWrite: true }],
      },
    }),
  );
  let read: object | undefined;
  const notices = () => [
    {
      id: "a",
      kind: "job.failed",
      subject: "import",
      projectId: "project",
      projectName: "Spital",
      createdAt: "2026-09-01T09:00:00Z",
      readAt: read ? "2026-09-01T10:00:00Z" : null,
    },
    {
      id: "b",
      kind: "project.added",
      subject: "",
      createdAt: "2026-08-01T09:00:00Z",
      readAt: "2026-08-02T09:00:00Z",
    },
  ];
  await page.route("**/api/notifications", (route) =>
    route.fulfill({ json: { unread: read ? 0 : 1, notices: notices() } }),
  );
  await page.route("**/api/notifications/read", (route) => {
    read = route.request().postDataJSON();
    return route.fulfill({ status: 204 });
  });
  await page.goto("/benachrichtigungen");
  const bell = page.getByRole("button", { name: "Benachrichtigungen, 1 ungelesen" });
  await bell.click();
  const panel = page.locator("[popover]:popover-open");
  await expect(panel.getByRole("link", { name: "Excel-Import fehlgeschlagen" })).toHaveAttribute(
    "href",
    "/auftraege?project=project",
  );
  await expect(panel.getByRole("link", { name: "Alle Benachrichtigungen" })).toBeVisible();
  await page.keyboard.press("Escape");
  const items = page.getByRole("main").getByRole("listitem");
  await expect(items).toHaveCount(2);
  await expect(items.nth(0)).toContainText("Excel-Import fehlgeschlagen");
  await expect(items.nth(0).getByRole("link", { name: "Spital" })).toHaveAttribute(
    "href",
    "/auftraege?project=project",
  );
  await expect(items.nth(1)).toContainText("Kein Zugriff mehr auf dieses Projekt");

  await items
    .nth(0)
    .getByRole("button", { name: /Als gelesen markieren/ })
    .click();
  expect(read).toEqual({ ids: ["a"] });
  await expect(page.getByRole("status").filter({ hasText: "Als gelesen markiert." })).toBeVisible();
  await expect(page.getByRole("button", { name: "Benachrichtigungen", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Alle als gelesen markieren" })).toHaveCount(0);
});
