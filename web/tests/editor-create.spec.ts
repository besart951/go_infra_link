import { expect, test } from "@playwright/test";
import type { EditorRow } from "../src/lib/editor/session.svelte";

test("legt Feldgerät und BACnet-Objekt als gemeinsamen Arbeitsentwurf an", async ({ page }) => {
  await page.addInitScript(() => {
    class ConnectedStream extends EventTarget {
      constructor() {
        super();
        setTimeout(
          () =>
            this.dispatchEvent(
              new MessageEvent("presence", {
                data: JSON.stringify({ count: 1, canWrite: true }),
              }),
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
  await page.route("**/api/projects/start/planning", (route) =>
    route.fulfill({
      json: { nodes: [], assignments: [], catalog: [], templates: [] },
    }),
  );
  const deviceId = "00000000-0000-4000-8000-000000000001";
  const childId = "00000000-0000-4000-8000-000000000002";
  const maxText = "🌡".repeat(250);
  let rows: EditorRow[] = [];
  let writes = 0;
  let detailRequests = 0;
  await page.route("**/api/projects/start/editor/devices?*", (route) => {
    const devices = rows.filter((row) => row.kind === "device");
    return route.fulfill({
      json: { rows: devices, cursor: rows.length, canWrite: true, total: devices.length },
    });
  });
  await page.route("**/api/projects/start/editor/devices/*/bacnet?*", (route) => {
    detailRequests++;
    const children = rows.filter((row) => row.kind === "bacnet");
    return route.fulfill({
      json: { rows: children, cursor: rows.length, canWrite: true, total: children.length },
    });
  });
  await page.route("**/api/projects/start/edits/batch", (route) => {
    const input = route.request().postDataJSON();
    writes++;
    expect(input.operationId).toMatch(/^[-a-f0-9]{36}$/);
    expect(input.rows).toEqual([]);
    expect(input.creates).toHaveLength(2);
    const [device, child] = input.creates;
    expect(device).toMatchObject({
      kind: "device",
      parentId: "",
      values: { designation: "T-17", name: "Fühler" },
    });
    expect(child).toMatchObject({
      kind: "bacnet",
      parentId: device.draftId,
      values: { fixedText: maxText, softwareNumber: "0", softwareType: "CA" },
    });
    rows = [
      { id: deviceId, kind: "device", parentId: "", revision: 1, values: device.values },
      { id: childId, kind: "bacnet", parentId: deviceId, revision: 1, values: child.values },
    ];
    return route.fulfill({
      json: {
        changes: rows.map((row, index) => ({ row, cursor: index + 1 })),
        createdIds: { [device.draftId]: deviceId, [child.draftId]: childId },
      },
    });
  });

  await page.goto("/workspace");
  await expect(page.getByText("Das Projekt enthält noch keine Feldgeräte.")).toBeVisible();
  await page.getByRole("button", { name: "Eintrag hinzufügen" }).click();
  const form = page.getByRole("form", { name: "Eintrag hinzufügen" });
  const addDevice = form.getByRole("button", { name: "Feldgerät als Entwurf hinzufügen" });
  await addDevice.click();
  await expect(form.getByLabel("Kennzeichen")).toBeFocused();
  await form.getByLabel("Kennzeichen").fill("T-17");
  await form.getByLabel("Name", { exact: true }).fill("Fühler");
  await addDevice.click();
  await expect(
    page.getByRole("table", { name: "Feldgeräte" }).getByLabel("Kennzeichen"),
  ).toBeFocused();
  expect(writes).toBe(0);
  expect(detailRequests).toBe(0);

  await page.getByRole("button", { name: "Eintrag hinzufügen" }).click();
  await form.getByLabel("Eintragstyp").selectOption("bacnet");
  await expect(form.getByLabel("Zugehöriges Feldgerät")).toHaveValue(/^draft-/);
  const addChild = form.getByRole("button", { name: "BACnet-Objekt als Entwurf hinzufügen" });
  await form.getByLabel("Fixtext").fill(maxText + "x");
  await addChild.click();
  await expect(form.getByLabel("Fixtext")).toHaveAttribute("aria-invalid", "true");
  await form.getByLabel("Fixtext").fill(maxText);
  await form.getByLabel("Objekttyp").selectOption("TL");
  await form.getByLabel("Objektnummer").fill("00");
  await addChild.click();
  await expect(form.getByLabel("Objektnummer")).toHaveAttribute("aria-invalid", "true");
  await form.getByLabel("Objektnummer").fill("0");
  await addChild.click();

  const table = page.getByRole("table", { name: "BACnet-Objekte · T-17", exact: true });
  await expect(table.getByLabel("Fixtext")).toBeFocused();
  const detailsButton = table.getByRole("button", { name: "Objektdetails" });
  await detailsButton.click();
  const modal = page.getByRole("dialog");
  await expect(modal.getByRole("region", { name: "Technik" })).toBeVisible();
  await modal.getByLabel("Beschreibung", { exact: true }).fill("Raum Z01");
  await expect(modal.getByRole("region", { name: "Alarmbindung und Werte" })).toBeVisible();
  await modal.getByRole("button", { name: "Zur Tabelle" }).click();
  await expect(detailsButton).toBeFocused();
  expect(writes).toBe(0);
  const type = table.getByLabel("Objekttyp");
  await type.focus();
  await type.selectOption("CA");
  await type.press("Tab");
  await expect(table.getByLabel("Objektnummer")).toBeFocused();
  expect(writes).toBe(0);
  expect(detailRequests).toBe(0);

  await page.getByRole("button", { name: "Entwurf speichern" }).click();
  await expect(page.locator("#cell-" + childId + "-softwareType")).toHaveValue("CA");
  await expect(page.getByText("Gespeichert.", { exact: true })).toBeVisible();
  expect(writes).toBe(1);
  expect(detailRequests).toBe(1);

  const number = table.getByRole("textbox", { name: "Objektnummer", exact: true });
  await number.fill("11");
  await number.press("Escape");
  await expect(number).toHaveValue("0");
  await number.fill("12");
  await table.getByRole("button", { name: "Zeile zurücksetzen" }).click();
  await expect(number).toHaveValue("0");
  expect(writes).toBe(1);
});

test("erhält Nutzereingaben über Reload, wiederholt dieselbe Speicherung und verbirgt entzogene Zeilen", async ({
  page,
}) => {
  await page.addInitScript(() => {
    class ControlledStream extends EventTarget {
      private readonly reset = () => this.dispatchEvent(new MessageEvent("reset", { data: "{}" }));

      constructor() {
        super();
        window.addEventListener("editor-test-reset", this.reset);
        setTimeout(
          () =>
            this.dispatchEvent(
              new MessageEvent("presence", {
                data: JSON.stringify({ count: 1, canWrite: true }),
              }),
            ),
          5,
        );
      }

      close() {
        window.removeEventListener("editor-test-reset", this.reset);
      }
    }
    Object.defineProperty(window, "EventSource", { value: ControlledStream });
  });
  await page.route("**/api/workspace", (route) =>
    route.fulfill({
      json: {
        email: "planung@example.test",
        tenantId: "kunde",
        tenants: [{ id: "kunde", name: "Planung" }],
        projectId: "draft-test",
        projects: [{ id: "draft-test", name: "Neubau", role: "owner", canWrite: true }],
      },
    }),
  );
  await page.route("**/api/projects/draft-test/planning", (route) =>
    route.fulfill({
      json: { nodes: [], assignments: [], catalog: [], templates: [] },
    }),
  );
  const scope = "a".repeat(64);
  const row: EditorRow = {
    id: "00000000-0000-4000-8000-000000000091",
    kind: "device",
    parentId: "",
    revision: 1,
    values: { designation: "K-19", name: "Serverwert vor Entzug" },
  };
  let visible = true;
  let requestBody: unknown;
  let writes = 0;
  await page.route("**/api/projects/draft-test/editor/devices?*", (route) =>
    route.fulfill({
      json: {
        rows: visible ? [row] : [],
        total: Number(visible),
        canWrite: true,
        cursor: writes,
        draftScope: scope,
      },
    }),
  );
  await page.route("**/api/projects/draft-test/editor/drafts?*", (route) =>
    route.fulfill({ json: visible ? [row] : [] }),
  );
  await page.route("**/api/projects/draft-test/edits/batch", async (route) => {
    writes++;
    const sent = route.request().postDataJSON();
    if (writes === 1) {
      requestBody = sent;
      row.revision++;
      row.values.name = "Meine Korrektur";
      await route.abort("connectionfailed");
    } else {
      expect(sent).toEqual(requestBody);
      await route.fulfill({ json: { changes: [] } });
    }
  });
  await page.route("**/api/auth/logout", (route) => route.fulfill({ status: 204 }));
  const name = page.getByRole("textbox", { name: "Name", exact: true });
  const save = page.getByRole("button", { name: "Entwurf speichern", exact: true });
  const savedDraft = () =>
    page.evaluate(
      (actorScope) => sessionStorage.getItem("infralink-editor-draft-v1:" + actorScope),
      scope,
    );

  await page.goto("/workspace");
  await expect(name).toHaveValue("Serverwert vor Entzug");
  await name.fill("Meine Korrektur");
  await expect.poll(savedDraft).toContain("Meine Korrektur");
  expect(await savedDraft()).not.toContain("Serverwert vor Entzug");
  expect(await savedDraft()).not.toContain("K-19");
  await page.reload();
  await expect(name).toHaveValue("Meine Korrektur");
  await expect(save).toBeEnabled();
  await save.click();
  await expect(page.getByText(/Speicherung unbestätigt/)).toBeVisible();
  await page.reload();
  await expect(save).toBeEnabled();
  await save.click();
  await expect(page.getByText("Gespeichert.", { exact: true })).toBeVisible();
  expect(writes).toBe(2);
  await expect.poll(savedDraft).toBeNull();

  await name.fill("Entwurf im entzogenen Gerät");
  await expect.poll(savedDraft).toContain("Entwurf im entzogenen Gerät");
  visible = false;
  await page.evaluate(() => window.dispatchEvent(new Event("editor-test-reset")));
  await expect(page.getByRole("region", { name: "Feldgeräte", exact: true })).toHaveCount(0);
  await expect(name).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Nicht verfügbare Entwürfe verwerfen" }),
  ).toBeVisible();
  await expect(save).toBeDisabled();

  const logout = page.getByRole("button", { name: "Abmelden", exact: true });
  if (!(await logout.isVisible()))
    await page.getByRole("button", { name: "Navigation umschalten" }).click();
  await logout.click();
  await expect.poll(savedDraft).toBeNull();
});
