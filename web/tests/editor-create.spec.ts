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
  const maxText = "🌡".repeat(250);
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
        values: { fixedText: maxText, softwareNumber: "0", softwareType: "TL" },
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
  await form.getByLabel("Fixtext").fill(maxText + "x");
  await form.getByRole("button", { name: "BACnet-Objekt hinzufügen" }).click();
  await expect(form.getByLabel("Fixtext")).toHaveAttribute("aria-invalid", "true");
  await form.getByLabel("Fixtext").fill(maxText);
  await form.getByLabel("Objekttyp").selectOption("TL");
  await form.getByLabel("Objektnummer").fill("00");
  await form.getByRole("button", { name: "BACnet-Objekt hinzufügen" }).click();
  await expect(form.getByLabel("Objektnummer")).toHaveAttribute("aria-invalid", "true");
  await form.getByLabel("Objektnummer").fill("0");
  await form.getByRole("button", { name: "BACnet-Objekt hinzufügen" }).click();
  await expect(
    page.getByRole("table", { name: "BACnet-Objekte" }).getByRole("rowheader", { name: "T-17" }),
  ).toBeVisible();
  await expect(
    page.getByRole("table", { name: "BACnet-Objekte" }).getByLabel("Fixtext"),
  ).toBeFocused();
  const deliver = Promise.withResolvers<void>();
  const started = Promise.withResolvers<void>();
  await page.route("**/api/projects/start/edits", async (route) => {
    const edit = route.request().postDataJSON();
    started.resolve();
    await deliver.promise;
    return route.fulfill({
      json: {
        cursor: 3,
        row: {
          id: "row-2",
          kind: "bacnet",
          parentId: "row-1",
          revision: 2,
          values: { fixedText: maxText, softwareType: edit.value, softwareNumber: "0" },
        },
      },
    });
  });
  const table = page.getByRole("table", { name: "BACnet-Objekte" });
  const type = table.getByLabel("Objekttyp");
  await type.focus();
  await type.selectOption("CA");
  await started.promise;
  try {
    await expect(type).toBeFocused();
    await type.press("Tab");
    await expect(table.getByLabel("Objektnummer")).toBeFocused();
  } finally {
    deliver.resolve();
  }
  await expect(table.getByText("Gespeichert.")).toBeVisible();
  await expect(table.getByLabel("Objektnummer")).toBeFocused();
  const nextSave = Promise.withResolvers<void>();
  const sent = Promise.withResolvers<void>();
  await page.route("**/api/projects/start/edits", async (route) => {
    sent.resolve();
    await nextSave.promise;
    return route.fulfill({
      json: {
        cursor: 4,
        row: {
          id: "row-2",
          kind: "bacnet",
          parentId: "row-1",
          revision: 3,
          values: { fixedText: "Neuer Text", softwareType: "CA", softwareNumber: "0" },
        },
      },
    });
  });
  await table.getByLabel("Fixtext").fill("Neuer Text");
  const save = table.getByRole("button", { name: "Speichern", exact: true });
  await save.focus();
  await save.press("Enter");
  await sent.promise;
  try {
    await table.getByLabel("Objektnummer").focus();
  } finally {
    nextSave.resolve();
  }
  await expect(save).toHaveCount(0);
  await expect(table.getByLabel("Objektnummer")).toBeFocused();
});
