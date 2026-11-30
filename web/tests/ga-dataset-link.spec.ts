import { expect, test } from "@playwright/test";

test("öffnet bei gleichem Kennzeichen das verlinkte BACnet-Objekt ausserhalb der ersten Seite", async ({
  page,
}) => {
  const project = "00000000-0000-4000-8000-000000000001";
  const otherDevice = "00000000-0000-4000-8000-000000000002";
  const linkedDevice = "00000000-0000-4000-8000-000000000003";
  const linkedPoint = "00000000-0000-4000-8000-000000000004";
  const mismatchedPoint = "00000000-0000-4000-8000-000000000005";
  const prefix = "/api/projects/" + project;
  const device = (id: string, name: string) => ({
    id,
    kind: "device",
    parentId: "",
    revision: 1,
    values: { designation: "DUP-15", name },
  });
  const point = (id: string, parentId: string, fixedText: string) => ({
    id,
    kind: "bacnet",
    parentId,
    revision: 1,
    values: { fixedText, softwareType: "BI", softwareNumber: "1" },
  });
  const devices = [
    device(otherDevice, "Anderes Feldgerät"),
    device(linkedDevice, "Gesuchtes Feldgerät"),
  ];
  const points = [
    point(linkedPoint, linkedDevice, "Gesuchter Datenpunkt"),
    point(mismatchedPoint, otherDevice, "Anderer Datenpunkt"),
  ];

  await page.addInitScript(() => {
    class LiveStream extends EventTarget {
      constructor() {
        super();
        setTimeout(
          () =>
            this.dispatchEvent(
              new MessageEvent("presence", { data: JSON.stringify({ count: 1, canWrite: true }) }),
            ),
          5,
        );
      }

      close() {}
    }
    Object.defineProperty(window, "EventSource", { value: LiveStream });
  });
  await page.route("**/api/workspace", (route) =>
    route.fulfill({
      json: {
        email: "planung@example.test",
        tenantId: "mandant",
        tenants: [{ id: "mandant", name: "Planung" }],
        projectId: project,
        projects: [{ id: project, name: "Bauabschnitt", role: "owner", canWrite: true }],
      },
    }),
  );
  const profile = { id: "kbob-bacnet-2021-v1", name: "KBOB", revision: 1 };
  await page.route("**" + prefix + "/profiles?*", (route) =>
    route.fulfill({
      json: {
        choices: [profile],
        profile: {
          ...profile,
          scope: "Leitfaden",
          templates: [],
          sources: [{ title: "KBOB", edition: "Version 2.0", url: "https://example.test" }],
          rules: [
            {
              id: "state-text",
              title: "Zustandstext",
              source: 0,
              section: "§ 3.2.3",
              method: "daten",
              detail: "Prüfung",
            },
          ],
        },
        canWrite: true,
        devices: 2,
        points: 1,
        groups: [],
        findings: [
          {
            rule: "state-text",
            target: "DUP-15 · Gesuchter Datenpunkt",
            detail: "Zustandstext wählen",
            deviceId: linkedDevice,
            pointId: linkedPoint,
            systemId: "unassigned",
          },
        ],
      },
    }),
  );
  await page.route("**" + prefix + "/planning", (route) =>
    route.fulfill({
      json: { nodes: [], assignments: [], catalog: [], templates: [] },
    }),
  );
  await page.route("**" + prefix + "/editor/devices?*", (route) =>
    route.fulfill({
      json: { rows: [devices[0]], total: 101, canWrite: true, cursor: 0 },
    }),
  );
  await page.route("**" + prefix + "/editor/drafts?*", (route) => {
    const ids = new URL(route.request().url()).searchParams.getAll("id");
    return route.fulfill({
      json: [...devices, ...points].filter(
        (row) =>
          ids.includes(row.id) ||
          points.some((candidate) => ids.includes(candidate.id) && candidate.parentId === row.id),
      ),
    });
  });
  await page.route("**" + prefix + "/editor/devices/" + linkedDevice + "/bacnet?*", (route) =>
    route.fulfill({
      json: { rows: [], total: 101, canWrite: true, cursor: 0 },
    }),
  );

  await page.goto("/ga-pruefung?project=" + project + "&profil=" + profile.id);
  await page.locator(".ga-finding-group summary").click();
  await page
    .getByRole("link", { name: "Datensatz öffnen für DUP-15 · Gesuchter Datenpunkt" })
    .click();

  await expect(page).toHaveURL(new RegExp("geraet=" + linkedDevice + ".*objekt=" + linkedPoint));
  await expect(page.locator("#cell-" + linkedPoint + "-stateTextId")).toBeFocused();
  await expect(page.locator("#cell-" + linkedDevice + "-name")).toHaveValue("Gesuchtes Feldgerät");
  await expect(page.locator("#cell-" + otherDevice + "-name")).toHaveValue("Anderes Feldgerät");

  await page.goto(
    "/workspace?project=" + project + "&geraet=" + linkedDevice + "&objekt=" + mismatchedPoint,
  );
  await expect(
    page.getByText("Der verlinkte Datensatz ist in diesem Projekt nicht verfügbar."),
  ).toBeVisible();
  await expect(page.locator("#editor-row-" + mismatchedPoint)).toHaveCount(0);
  await expect(page.locator("#editor-row-" + linkedDevice)).toHaveCount(0);
});
