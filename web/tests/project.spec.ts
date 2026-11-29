import { expect, test } from "@playwright/test";

test("zeigt das gespeicherte Demoprojekt aus der API", async ({ page }) => {
  const fetched = page.waitForResponse(
    (response) => new URL(response.url()).pathname === "/api/demo/project" && response.ok(),
  );
  await page.goto("/demo");
  const project = await (await fetched).json();
  expect(project.name).toBe("Schulhaus Sonnenrain");
  await expect(page.getByRole("heading", { name: project.name })).toBeVisible();
  await expect(page.getByText(project.id, { exact: true })).toBeVisible();
  const overflows = await page.evaluate(
    () => document.documentElement.scrollWidth > window.innerWidth,
  );
  expect(overflows).toBe(false);
});

test("erklärt einen Verbindungsfehler und erlaubt den erneuten Abruf", async ({ page }) => {
  await page.route("**/api/demo/project", (route) => route.abort(), { times: 1 });
  await page.goto("/demo");
  await expect(page.getByText("Das Projekt konnte nicht geladen werden.")).toBeVisible();
  const retry = page.getByRole("button", { name: "Erneut laden" });
  await page.keyboard.press("Tab");
  await expect(retry).toBeFocused();
  await retry.press("Enter");
  await expect(page.getByRole("heading", { name: "Schulhaus Sonnenrain" })).toBeVisible();
});

test("kennzeichnet ein fehlendes Projekt", async ({ page }) => {
  await page.route("**/api/demo/project", (route) => route.fulfill({ status: 404 }));
  await page.goto("/demo");
  await expect(page.getByText("Kein Demoprojekt vorhanden.")).toBeVisible();
});

test("zeigt während des Abrufs den Ladezustand und danach den gelieferten Projektnamen", async ({
  page,
}) => {
  const response = Promise.withResolvers<void>();
  await page.route("**/api/demo/project", async (route) => {
    await response.promise;
    await route.fulfill({ json: { id: "test-217", name: "Werkhof Birkenweg" } });
  });
  await page.goto("/demo");
  try {
    await expect(page.getByText("Projekt wird geladen …")).toBeVisible();
  } finally {
    response.resolve();
  }
  await expect(page.getByRole("heading", { name: "Werkhof Birkenweg" })).toBeVisible();
  await expect(page.getByText("test-217", { exact: true })).toBeVisible();
});
