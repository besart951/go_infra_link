import { expect, test, type BrowserContext, type Page } from "@playwright/test";
import type { EditorRow } from "../src/lib/editor/session.svelte";
import { signIn } from "./oidc.fixture";

async function invite(owner: Page, email: string, role: "editor" | "reader") {
  await owner.getByLabel("E-Mail-Adresse").fill(email);
  await owner.getByLabel("Zugriff auf das Projekt").selectOption(role);
  await owner.getByRole("button", { name: "Einladungslink erstellen" }).click();
  const link = owner.getByRole("textbox", { name: "Einladungslink", exact: true });
  await expect(link).toBeVisible();
  return await link.inputValue();
}

test("bearbeitet Feldgeräte und BACnet gemeinsam über getrennte Dex-Sitzungen", async ({
  page: owner,
  browser,
  baseURL,
}, info) => {
  test.setTimeout(120_000);
  const password = process.env.INFRALINK_FIXTURE_PASSWORD;
  if (!password || !baseURL) throw new Error("Der lokale Dex-Teststack wird benötigt.");
  const prefix = (role: string) => `live-${role}-${info.project.name}@example.test`;
  const isCustomer = info.project.name === "touch";
  const projectName = isCustomer ? "Spital West" : "Schulhaus Sonnenrain";
  const companyName = isCustomer ? "Alpenplanung" : "Mein Demobüro";
  const { viewport, isMobile, hasTouch, userAgent } = info.project.use;
  const contexts: BrowserContext[] = [];
  async function newPage() {
    const context = await browser.newContext({ baseURL, viewport, isMobile, hasTouch, userAgent });
    contexts.push(context);
    return context.newPage();
  }
  try {
    await owner.goto("/");
    const workspace = await signIn(owner, prefix("owner"), password);
    await expect(owner.getByText(companyName, { exact: true })).toBeVisible();
    await expect(owner.getByRole("heading", { name: projectName })).toBeVisible();
    await expect(owner.getByText("Live verbunden", { exact: true })).toBeVisible();
    const project = workspace.projects.find((item) => item.name === projectName);
    if (!project) throw new Error("Startprojekt fehlt");
    const path = "/api/projects/" + project.id;
    const snapshot = await (await owner.request.get(path + "/snapshot")).json();
    const rows = snapshot.rows as EditorRow[];
    const bacnet = rows.find((row) => row.kind === "bacnet");
    const device = rows.find((row) => row.kind === "device" && row.id === bacnet?.parentId);
    if (!device || !bacnet) throw new Error("Erwartete Beispieldaten fehlen");
    const cell = (page: Page, id: string, field: string) => page.locator(`#cell-${id}-${field}`);

    const editor = await newPage();
    await editor.goto(await invite(owner, prefix("editor"), "editor"));
    const invited = await signIn(editor, prefix("editor"), password, true);
    expect(invited.tenantId).toBe(workspace.tenantId);
    expect(invited.projectId).toBe(project.id);
    await expect(owner.getByText("2 Personen im Projekt", { exact: true })).toBeVisible();
    await owner.getByRole("button", { name: "Eintrag hinzufügen" }).click();
    const addForm = owner.getByRole("form", { name: "Eintrag hinzufügen" });
    await addForm.getByLabel("Kennzeichen").fill("P-14");
    await addForm.getByLabel("Name", { exact: true }).fill("Prüfsensor");
    const created = owner.waitForResponse(
      (res) => new URL(res.url()).pathname === path + "/rows" && res.ok(),
    );
    await addForm.getByRole("button", { name: "Feldgerät hinzufügen" }).click();
    const { row: added } = await (await created).json();
    await expect(cell(editor, added.id, "name")).toHaveValue("Prüfsensor");
    const myName = cell(owner, device.id, "name");
    const otherName = cell(editor, device.id, "name");
    const myTag = cell(owner, device.id, "designation");
    await myTag.fill("Messstelle-27");
    await myTag.press("Tab");
    await expect(myName).toBeFocused();
    await expect(cell(editor, device.id, "designation")).toHaveValue("Messstelle-27");

    const search = owner.getByRole("searchbox", { name: "Feldgeräte und BACnet suchen" });
    await search.fill("Messstelle-27");
    await expect(cell(owner, added.id, "name")).toBeHidden();
    await myName.fill("Prüfentwurf");
    await myName.press("Tab");
    await expect(cell(owner, bacnet.id, "fixedText")).toBeFocused();
    await expect(otherName).toHaveValue("Prüfentwurf");

    await search.fill("Prüfentwurf");
    await myName.fill("Mein lokaler Entwurf");
    await otherName.fill("Bestätigter Serverwert");
    await otherName.press("Enter");
    await expect(owner.getByText("Bestätigter Serverwert", { exact: true })).toBeVisible();
    await expect(myName).toHaveValue("Mein lokaler Entwurf");
    await expect(myName).toBeFocused();
    const overwrite = owner.getByRole("button", { name: "Entwurf übernehmen" });
    await overwrite.focus();
    await overwrite.press("Enter");
    await expect(myName).toBeFocused();
    await expect(otherName).toHaveValue("Mein lokaler Entwurf");
    await search.clear();

    const number = cell(editor, bacnet.id, "softwareNumber");
    await number.fill("65536");
    if (hasTouch) await editor.getByRole("button", { name: "Speichern", exact: true }).tap();
    else await number.press("Enter");
    await expect(number).toHaveAttribute("aria-invalid", "true");
    await expect(editor.getByText("Geben Sie eine ganze Zahl von 0 bis 65535 ein.")).toBeVisible();
    await number.fill("55");
    await number.press("Enter");
    await expect(cell(owner, bacnet.id, "softwareNumber")).toHaveValue("55");

    await editor.context().setOffline(true);
    await expect(editor.getByText(/Offline ·/)).toBeVisible();
    await otherName.fill("Offline-Entwurf");
    await myTag.fill("Messstelle-28");
    await myTag.press("Enter");
    await editor.context().setOffline(false);
    await expect(editor.getByText("Live verbunden", { exact: true })).toBeVisible();
    await expect(cell(editor, device.id, "designation")).toHaveValue("Messstelle-28");
    await expect(otherName).toHaveValue("Offline-Entwurf");
    await otherName.press("Enter");
    await expect(myName).toHaveValue("Offline-Entwurf");

    const reader = await newPage();
    await reader.goto(await invite(owner, prefix("reader"), "reader"));
    await signIn(reader, prefix("reader"), password, true);
    await expect(reader.getByText("Nur lesen", { exact: true })).toBeVisible();
    await expect(
      reader.getByRole("table", { name: "Feldgeräte" }).getByText("Offline-Entwurf"),
    ).toBeVisible();
    await expect(reader.getByRole("table").getByRole("textbox")).toHaveCount(0);
    await expect(owner.getByText("3 Personen im Projekt", { exact: true })).toBeVisible();

    const members = (await (await owner.request.get(path + "/members")).json()) as {
      id: string;
      email: string;
    }[];
    const member = members.find((item) => item.email === prefix("editor"));
    if (!member) throw new Error("Eingeladene Person fehlt");
    await otherName.fill("Entwurf vor Rollenwechsel");
    const downgraded = await owner.request.post(path + "/members/" + member.id, {
      headers: { Origin: baseURL },
      data: { role: "reader" },
    });
    expect(downgraded.ok()).toBe(true);
    await expect(editor.getByText("Nur lesen", { exact: true })).toBeVisible();
    await expect(otherName).toHaveValue("Entwurf vor Rollenwechsel");
    await expect(otherName).toHaveAttribute("readonly", "");
    await expect(editor.getByRole("button", { name: "Speichern", exact: true })).toHaveCount(0);
    const attempted = await reader.request.post(path + "/edits", {
      headers: { Origin: baseURL },
      data: {
        rowId: device.id,
        field: "name",
        value: "Unzulässig",
        expectedRevision: device.revision,
        operationId: crypto.randomUUID(),
      },
    });
    expect(attempted.status()).toBe(403);

    const foreign = await newPage();
    await foreign.goto("/");
    const theirs = await signIn(foreign, prefix("foreign"), password);
    expect(theirs.tenantId).not.toBe(workspace.tenantId);
    await foreign.goto("/workspace?project=" + project.id);
    await expect(foreign.getByText("Sie haben keinen Zugriff auf dieses Projekt.")).toBeVisible();
    await expect(foreign.getByRole("table")).toHaveCount(0);
    expect((await foreign.request.get(path + "/snapshot")).status()).toBe(403);
    expect((await foreign.request.get(path + "/events?after=0")).status()).toBe(403);

    const returning = await newPage();
    await returning.goto("/");
    const revisited = await signIn(returning, prefix("owner"), password);
    expect(revisited.tenants).toEqual(workspace.tenants);
    expect(revisited.projects).toEqual(workspace.projects);
  } finally {
    await Promise.all(contexts.map((context) => context.close()));
  }
});
