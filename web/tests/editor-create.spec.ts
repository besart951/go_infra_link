import { expect, test } from "@playwright/test";

test("legt im leeren Projekt ein Feldgerät und sein BACnet-Objekt an", async ({ page }) => {
  await page.addInitScript(() => {
    class ConnectedStream extends EventTarget {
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
    Object.defineProperty(window, "EventSource", { value: ConnectedStream });
  });
  await page.route("**/api/workspace", (route) =>
    route.fulfill({
      json: {
        email: "planung@example.test",
        tenantId: "kunde",
        tenants: [{ id: "kunde", name: "Planung" }],
        projectId: "start",
        projects: [{ id: "start", name: "Neubau", role: "owner", canWrite: true }],
      },
    }),
  );
  await page.route("**/api/projects/start/snapshot", (route) =>
    route.fulfill({ json: { rows: [], cursor: 0, canWrite: true } }),
  );
  let counter = 0;
  await page.route("**/api/projects/start/rows", (route) => {
    const input = route.request().postDataJSON();
    expect(input.operationId).toMatch(/^[-a-f0-9]{36}$/);
    counter++;
    if (counter === 1) {
      expect(input).toMatchObject({
        kind: "device",
        parentId: "",
        values: { designation: "T-17", name: "Fühler" },
      });
    } else {
      expect(input).toMatchObject({
        kind: "bacnet",
        parentId: "row-1",
        values: { fixedText: "Temperatur", softwareNumber: "0", softwareType: "TL" },
      });
    }
    return route.fulfill({
      json: {
        cursor: counter,
        row: {
          kind: input.kind,
          id: "row-" + counter,
          revision: 1,
          parentId: input.parentId,
          values: input.values,
        },
      },
    });
  });

  await page.goto("/workspace");
  await expect(
    page.getByText("Das Projekt enthält noch keine Feldgeräte oder BACnet-Objekte."),
  ).toBeVisible();
  await page.getByRole("button", { name: "Eintrag hinzufügen" }).click();
  const form = page.getByRole("form", { name: "Eintrag hinzufügen" });
  await form.getByRole("button", { name: "Feldgerät hinzufügen" }).click();
  await expect(form.getByLabel("Kennzeichen")).toBeFocused();
  await form.getByLabel("Kennzeichen").fill("T-17");
  await form.getByLabel("Name", { exact: true }).fill("Fühler");
  await form.getByRole("button", { name: "Feldgerät hinzufügen" }).click();
  await expect(
    page.getByRole("table", { name: "Feldgeräte" }).getByLabel("Kennzeichen"),
  ).toBeFocused();
  await page.getByRole("button", { name: "Eintrag hinzufügen" }).click();
  await form.getByLabel("Eintragstyp").selectOption("bacnet");
  await expect(form.getByLabel("Zugehöriges Feldgerät")).toHaveValue("row-1");
  await form.getByLabel("Fixtext").fill("Temperatur");
  await form.getByLabel("Objekttyp").selectOption("TL");
  await form.getByLabel("Objektnummer").fill("0");
  await form.getByRole("button", { name: "BACnet-Objekt hinzufügen" }).click();
  await expect(
    page.getByRole("table", { name: "BACnet-Objekte" }).getByRole("rowheader", { name: "T-17" }),
  ).toBeVisible();
  await expect(
    page.getByRole("table", { name: "BACnet-Objekte" }).getByLabel("Fixtext"),
  ).toBeFocused();
});
