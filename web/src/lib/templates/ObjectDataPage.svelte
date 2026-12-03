<script lang="ts">
  import { tick } from "svelte";
  import { page } from "$app/state";
  import { goto } from "$app/navigation";
  import Search from "@lucide/svelte/icons/search";
  import Sheet from "$lib/workspace/Sheet.svelte";
  import { objectTypes } from "$lib/editor/model";
  import type { CompanyTemplate, TemplateBody, TemplatesSession } from "./session.svelte";

  let { session }: { session: TemplatesSession } = $props();

  type Editing = {
    template: CompanyTemplate | null;
    name: string;
    apparatIds: string[];
    deviceName: string;
    description: string;
    objects: { key: string; fixedText: string; softwareType: string; softwareNumber: string; description: string }[];
    base: TemplateBody | null;
  };
  type Mode =
    | { type: "edit"; draft: Editing }
    | { type: "capture"; name: string; projectId: string; deviceId: string; devices: { id: string; label: string }[] }
    | { type: "delete"; template: CompanyTemplate };

  let search = $state("");
  let apparatFilter = $state("");
  let previous = $state.raw<TemplateBody | null>(null);
  let mode = $state<Mode | null>(null);
  let body = $state.raw<TemplateBody | null>(null);
  let bodyFailed = $state(false);
  let selectedId = $derived(page.url.searchParams.get("vorlage") ?? "");
  let selected = $derived(session.templates.find((item) => item.id === selectedId) ?? session.templates[0]);
  let shownVersion = $state(0);
  let apparats = $derived(session.catalog.filter((entry) => entry.kind === "device_type"));
  let query = $derived(search.trim().toLocaleLowerCase("de-CH"));
  let shown = $derived(
    session.templates.filter(
      (item) =>
        (!apparatFilter || item.apparatIds.includes(apparatFilter)) &&
        (!query ||
          [item.name, ...item.apparatIds.map((id) => session.name(id))].some((text) =>
            text.toLocaleLowerCase("de-CH").includes(query),
          )),
    ),
  );
  // Changes against the previous version, matched by object type and number.
  let changes = $derived.by(() => {
    if (!body || !previous) return [];
    const key = (object: Record<string, string | undefined>) => label(object);
    const before = new Map(previous.children.map((child) => [key(child), child]));
    const after = new Map(body.children.map((child) => [key(child), child]));
    const out: { kind: "Neu" | "Geändert" | "Entfernt"; label: string; text: string }[] = [];
    for (const [id, child] of after) {
      const old = before.get(id);
      if (!old) out.push({ kind: "Neu", label: id, text: child.fixedText ?? "" });
      else if ((old.fixedText ?? "") !== (child.fixedText ?? "") || (old.description ?? "") !== (child.description ?? ""))
        out.push({ kind: "Geändert", label: id, text: `${old.fixedText ?? ""} → ${child.fixedText ?? ""}` });
    }
    for (const [id, child] of before) if (!after.has(id)) out.push({ kind: "Entfernt", label: id, text: child.fixedText ?? "" });
    return out;
  });

  let request = 0;
  async function loadBody(template: CompanyTemplate | undefined, version: number) {
    const current = ++request;
    body = null;
    previous = null;
    bodyFailed = false;
    if (!template) return;
    try {
      const [loaded, prior] = await Promise.all([
        session.body(template.id, version),
        version > 1 ? session.body(template.id, version - 1).catch(() => null) : null,
      ]);
      if (current === request) [body, previous] = [loaded, prior];
    } catch {
      if (current === request) bodyFailed = true;
    }
  }

  $effect(() => {
    const template = selected;
    const version = template?.activeVersion ?? 0;
    shownVersion = version;
    void loadBody(template, version);
  });

  function label(object: Record<string, string | undefined>) {
    const number = object.softwareNumber ?? "";
    return (object.softwareType ?? "") + (number.length < 2 ? number.padStart(2, "0") : number);
  }

  function select(id: string) {
    const url = new URL(page.url);
    url.searchParams.set("vorlage", id);
    void goto(url, { replaceState: true, noScroll: true, keepFocus: true });
  }

  /** Opens the editor; a copy starts from the shown version as a new template. */
  function edit(template: CompanyTemplate | null, copy = false) {
    const source = template || copy ? body : null;
    session.message = "";
    const original = copy ? selected : template;
    mode = {
      type: "edit",
      draft: {
        template: copy ? null : template,
        name: copy && original ? "Kopie von " + original.name : (template?.name ?? ""),
        apparatIds: [...(original?.apparatIds ?? [])],
        deviceName: source?.device.name ?? "",
        description: source?.device.description ?? "",
        objects: (source?.children ?? []).map((child, index) => ({
          key: source?.childIds?.[index] ?? crypto.randomUUID(),
          fixedText: child.fixedText ?? "",
          softwareType: child.softwareType ?? "AI",
          softwareNumber: child.softwareNumber ?? "",
          description: child.description ?? "",
        })),
        base: source,
      },
    };
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (mode?.type !== "edit") return;
    const draft = mode.draft;
    // Keep fields the sheet does not show, such as references and alarm values.
    const children = draft.objects.map((object) => {
      const index = draft.base?.childIds?.indexOf(object.key) ?? -1;
      const previous = index >= 0 ? draft.base?.children[index] : undefined;
      const values: Record<string, string> = { ...(previous as Record<string, string> | undefined) };
      for (const field of ["fixedText", "softwareType", "softwareNumber", "description"] as const) {
        if (object[field]) values[field] = object[field].trim();
        else delete values[field];
      }
      return values;
    });
    const device: Record<string, string> = { ...(draft.base?.device as Record<string, string> | undefined) };
    if (draft.deviceName.trim()) device.name = draft.deviceName.trim();
    else delete device.name;
    if (draft.description.trim()) device.description = draft.description.trim();
    else delete device.description;
    const result = await session.change({
      action: draft.template ? "template.save" : "template.create",
      id: draft.template?.id,
      expectedRevision: draft.template?.revision,
      name: draft.name.trim(),
      apparatIds: draft.apparatIds,
      body: { device, children, childIds: draft.objects.map((object) => object.key) },
    });
    if (result) {
      mode = null;
      select(result.id);
    }
  }

  async function capture() {
    const projects = session.workspace?.projects ?? [];
    mode = { type: "capture", name: "", projectId: projects[0]?.id ?? "", deviceId: "", devices: [] };
    await loadDevices();
  }

  async function loadDevices() {
    if (mode?.type !== "capture" || !mode.projectId) return;
    const projectId = mode.projectId;
    const response = await fetch("/api/projects/" + encodeURIComponent(projectId) + "/snapshot", { cache: "no-store" });
    if (!response.ok || mode?.type !== "capture" || mode.projectId !== projectId) return;
    const data: { rows: { id: string; kind: string; values: Record<string, string> }[] } = await response.json();
    const devices = data.rows
      .filter((row) => row.kind === "device")
      .map((row) => ({ id: row.id, label: [row.values.designation, row.values.name].filter(Boolean).join(" · ") }));
    mode = { ...mode, devices, deviceId: devices[0]?.id ?? "" };
  }

  async function submitCapture(event: SubmitEvent) {
    event.preventDefault();
    if (mode?.type !== "capture") return;
    const result = await session.change({ action: "template.capture", name: mode.name.trim(), projectId: mode.projectId, deviceId: mode.deviceId });
    if (result) {
      mode = null;
      select(result.id);
    }
  }

  async function activate(version: number) {
    if (!selected) return;
    await session.change({ action: "template.activate", id: selected.id, expectedRevision: selected.revision, version });
  }

  async function remove() {
    if (mode?.type !== "delete") return;
    const template = mode.template;
    if (await session.change({ action: "template.delete", id: template.id, expectedRevision: template.revision })) {
      mode = null;
      const url = new URL(page.url);
      url.searchParams.delete("vorlage");
      await goto(url, { replaceState: true, noScroll: true });
    }
  }

  async function addObject() {
    if (mode?.type !== "edit") return;
    const key = crypto.randomUUID();
    mode.draft.objects.push({ key, fixedText: "", softwareType: "AI", softwareNumber: "", description: "" });
    await tick();
    document.getElementById("object-" + key + "-fixedText")?.focus();
  }

  function formatTime(value: string) {
    return new Intl.DateTimeFormat("de-CH", { dateStyle: "short", timeStyle: "short" }).format(new Date(value));
  }
</script>

<div class="objectdata">
  <section class="planning-panel objectdata-list" aria-labelledby="objectdata-list-title">
    <div class="objectdata-heading">
      <h2 id="objectdata-list-title">Vorlagen</h2>
      {#if session.canManage}
        <div class="planning-actions">
          <button type="button" disabled={session.busy} onclick={() => edit(null)}>Vorlage erstellen</button>
          <button class="secondary" type="button" disabled={session.busy} onclick={capture}>Aus Feldgerät erfassen</button>
        </div>
      {/if}
    </div>
    {#if session.templates.length}
      <label class="infra-visually-hidden" for="objectdata-search">Vorlagen durchsuchen</label>
      <div class="infra-search structure-search">
        <Search size={16} aria-hidden="true" />
        <input id="objectdata-search" type="search" placeholder="Suchen …" bind:value={search} />
      </div>
      <label class="objectdata-filter">Apparat
        <select bind:value={apparatFilter}>
          <option value="">Alle Apparate</option>
          {#each apparats as entry (entry.id)}<option value={entry.id}>{entry.name}</option>{/each}
        </select>
      </label>
      <ul class="planning-list">
        {#each shown as item (item.id)}
          <li>
            <a href={"?vorlage=" + item.id} aria-current={item.id === selected?.id ? "true" : undefined}
              onclick={(event) => { event.preventDefault(); select(item.id); }}>{item.name}</a>
            <p>Version {item.activeVersion}{item.apparatIds.length ? " · " + item.apparatIds.map((id) => session.name(id)).join(", ") : ""}</p>
          </li>
        {:else}<li>Keine passenden Vorlagen.</li>{/each}
      </ul>
    {:else}<p>Es sind noch keine Objektdaten erfasst.</p>{/if}
    <p role="status" class="planning-status">{mode ? "" : session.message}</p>
  </section>

  {#if selected}
    <section class="planning-panel" aria-labelledby="objectdata-detail-title">
      <div class="objectdata-heading">
        <div>
          <h2 id="objectdata-detail-title">{selected.name}</h2>
          <p>Aktive Version {selected.activeVersion}{selected.usage ? ` · in ${selected.usage} Projekt${selected.usage === 1 ? "" : "en"} übernommen` : ""}</p>
        </div>
        {#if session.canManage}
          <div class="planning-actions">
            <button type="button" disabled={session.busy || !body} onclick={() => edit(selected)}>Bearbeiten</button>
            <button class="secondary" type="button" disabled={session.busy || !body} onclick={() => edit(null, true)}>Kopieren</button>
            <button class="secondary" type="button" disabled={session.busy} onclick={() => selected && (mode = { type: "delete", template: selected })}>Löschen</button>
          </div>
        {/if}
      </div>
      {#if selected.apparatIds.length}
        <ul class="objectdata-chips" aria-label="Apparate">
          {#each selected.apparatIds as id (id)}<li>{session.name(id)}</li>{/each}
        </ul>
      {/if}
      {#if bodyFailed}<p role="alert">Die Vorlage konnte nicht geladen werden.</p>
      {:else if !body}<p role="status">Vorlage wird geladen …</p>
      {:else}
        <h3>BACnet-Objekte · Version {shownVersion}</h3>
        {#if body.children.length}
          <!-- svelte-ignore a11y_no_noninteractive_tabindex (A named region exposes horizontal table scrolling to keyboard users.) -->
          <div class="objectdata-scroll" role="region" aria-label="BACnet-Objekte" tabindex="0">
            <table>
              <thead><tr><th scope="col">Objekt</th><th scope="col">Festtext</th><th scope="col">Beschreibung</th></tr></thead>
              <tbody>
                {#each body.children as child, index (index)}
                  <tr><td class="technical">{label(child)}</td><td>{child.fixedText}</td><td>{child.description ?? ""}</td></tr>
                {/each}
              </tbody>
            </table>
          </div>
        {:else}<p>Diese Vorlage enthält keine BACnet-Objekte.</p>{/if}
        {#if previous}
          <h3>Änderungen gegenüber Version {shownVersion - 1}</h3>
          {#if changes.length}
            <ul class="objectdata-changes">
              {#each changes as change (change.kind + change.label)}
                <li><span class="objectdata-change" data-kind={change.kind}>{change.kind}</span> <span class="technical">{change.label}</span> {change.text}</li>
              {/each}
            </ul>
          {:else}<p>Keine Änderungen an den BACnet-Objekten.</p>{/if}
        {/if}
      {/if}
      <h3>Versionen</h3>
      <ol class="objectdata-versions">
        {#each selected.versions as version (version.version)}
          <li>
            <span>Version {version.version} · {version.actor} · <time datetime={version.createdAt}>{formatTime(version.createdAt)}</time>{version.version === selected.activeVersion ? " · aktiv" : ""}</span>
            <span class="planning-actions">
              {#if version.version !== shownVersion}
                <button class="secondary" type="button" onclick={() => { shownVersion = version.version; void loadBody(selected, version.version); }}>Anzeigen</button>
              {/if}
              {#if session.canManage && version.version !== selected.activeVersion}
                <button class="secondary" type="button" disabled={session.busy} onclick={() => activate(version.version)}>Als aktiv setzen</button>
              {/if}
            </span>
          </li>
        {/each}
      </ol>
    </section>
  {/if}
</div>

{#if mode?.type === "edit"}
  {@const draft = mode.draft}
  <Sheet title={draft.template ? "Vorlage bearbeiten" : "Vorlage erstellen"} busy={session.busy} close={() => (mode = null)}>
    <form class="planning-form" method="post" aria-label="Vorlage bearbeiten" onsubmit={save}>
      <label for="template-name">Vorlagenname</label>
      <!-- svelte-ignore a11y_autofocus -->
      <input id="template-name" required maxlength="160" bind:value={draft.name} autofocus aria-invalid={session.invalidField === "name" || undefined} />
      <fieldset class="objectdata-apparats">
        <legend>Apparate</legend>
        {#each apparats as entry (entry.id)}
          <label><input type="checkbox" value={entry.id} bind:group={draft.apparatIds} /> {entry.name} ({entry.code})</label>
        {:else}<p>Im Katalog sind noch keine Apparate erfasst.</p>{/each}
      </fieldset>
      <label for="template-device-name">Name des Feldgeräts</label>
      <input id="template-device-name" maxlength="160" bind:value={draft.deviceName} />
      <label for="template-device-description">Beschreibung</label>
      <input id="template-device-description" maxlength="250" bind:value={draft.description} />
      <fieldset class="objectdata-objects">
        <legend>BACnet-Objekte</legend>
        {#each draft.objects as object, index (object.key)}
          <div class="objectdata-object" role="group" aria-label={"Objekt " + (index + 1)}>
            <label for={"object-" + object.key + "-fixedText"}>Festtext</label>
            <input id={"object-" + object.key + "-fixedText"} required maxlength="250" bind:value={object.fixedText} />
            <label for={"object-" + object.key + "-softwareType"}>Objekttyp</label>
            <select id={"object-" + object.key + "-softwareType"} bind:value={object.softwareType}>
              {#each objectTypes as type (type)}<option value={type}>{type}</option>{/each}
            </select>
            <label for={"object-" + object.key + "-softwareNumber"}>Objektnummer</label>
            <input id={"object-" + object.key + "-softwareNumber"} required inputmode="numeric" pattern="[0-9]{"{"}1,5{"}"}" bind:value={object.softwareNumber} />
            <label for={"object-" + object.key + "-description"}>Beschreibung</label>
            <input id={"object-" + object.key + "-description"} maxlength="250" bind:value={object.description} />
            <button class="secondary" type="button" onclick={() => draft.objects.splice(index, 1)}>Objekt entfernen</button>
          </div>
        {/each}
        <button class="secondary" type="button" onclick={addObject}>Objekt hinzufügen</button>
      </fieldset>
      <p role="status" class="planning-status">{session.message}</p>
      <div class="planning-actions">
        <button type="submit" disabled={session.busy}>{draft.template ? "Neue Version speichern" : "Vorlage speichern"}</button>
        <button class="secondary" type="button" disabled={session.busy} onclick={() => (mode = null)}>Abbrechen</button>
      </div>
    </form>
  </Sheet>
{:else if mode?.type === "capture"}
  {@const capturing = mode}
  <Sheet title="Aus Feldgerät erfassen" busy={session.busy} close={() => (mode = null)}>
    <form class="planning-form" method="post" aria-label="Aus Feldgerät erfassen" onsubmit={submitCapture}>
      <label for="capture-project">Projekt</label>
      <select id="capture-project" bind:value={capturing.projectId} onchange={loadDevices}>
        {#each session.workspace?.projects ?? [] as project (project.id)}<option value={project.id}>{project.name}</option>{/each}
      </select>
      <label for="capture-device">Feldgerät</label>
      <select id="capture-device" bind:value={capturing.deviceId} required>
        {#each capturing.devices as device (device.id)}<option value={device.id}>{device.label}</option>{/each}
      </select>
      <label for="capture-name">Vorlagenname</label>
      <input id="capture-name" required maxlength="160" bind:value={capturing.name} />
      <p role="status" class="planning-status">{session.message}</p>
      <div class="planning-actions">
        <button type="submit" disabled={session.busy || !capturing.deviceId}>Vorlage erfassen</button>
        <button class="secondary" type="button" onclick={() => (mode = null)}>Abbrechen</button>
      </div>
    </form>
  </Sheet>
{:else if mode?.type === "delete"}
  {@const template = mode.template}
  <Sheet title="Vorlage löschen" busy={session.busy} close={() => (mode = null)}>
    <p>«{template.name}» mit allen Versionen endgültig löschen?</p>
    <p role="status" class="planning-status">{session.message}</p>
    <div class="planning-actions">
      <!-- svelte-ignore a11y_autofocus -->
      <button class="secondary" type="button" autofocus onclick={() => (mode = null)}>Abbrechen</button>
      <button type="button" disabled={session.busy} onclick={remove}>Endgültig löschen</button>
    </div>
  </Sheet>
{/if}

<style>
  .objectdata-filter {
    display: grid;
    gap: 4px;
    margin-block: 8px;
    font-size: 0.8125rem;
  }
  .objectdata-changes {
    display: grid;
    gap: 4px;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 0.875rem;
  }
  .objectdata-change {
    display: inline-block;
    min-width: 5.5rem;
    padding: 1px 6px;
    border: 1px solid var(--border);
    border-radius: 4px;
    color: var(--muted);
    font-size: 0.75rem;
  }
  .objectdata {
    display: grid;
    grid-template-columns: minmax(16rem, 22rem) minmax(0, 1fr);
    gap: 1rem;
    align-items: start;
  }
  @media (max-width: 899px) {
    .objectdata {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .objectdata-heading {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 0.625rem;
    flex-wrap: wrap;
    margin-bottom: 0.75rem;
  }
  .objectdata-heading h2,
  .objectdata-heading p {
    margin: 0;
  }
  .objectdata-list a[aria-current] {
    font-weight: 600;
  }
  .objectdata-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.375rem;
    margin: 0 0 0.75rem;
    padding: 0;
    list-style: none;
  }
  .objectdata-chips li {
    padding: 0.125rem 0.5rem;
    border: 1px solid var(--border);
    border-radius: 999px;
    font-size: 0.8125rem;
  }
  .objectdata-scroll {
    overflow-x: auto;
  }
  .objectdata-scroll table {
    width: 100%;
    border-collapse: collapse;
  }
  .objectdata-scroll :is(th, td) {
    padding: 0.375rem 0.5rem;
    border-bottom: 1px solid var(--border);
    text-align: start;
  }
  .objectdata-versions {
    display: grid;
    gap: 0.5rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .objectdata-versions li {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .objectdata-apparats,
  .objectdata-objects {
    display: grid;
    gap: 0.375rem;
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 0.75rem;
    min-width: 0;
  }
  .objectdata-object {
    display: grid;
    gap: 0.25rem;
    padding-bottom: 0.625rem;
    border-bottom: 1px solid var(--border);
  }
</style>
