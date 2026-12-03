<script lang="ts">
  import { tick } from "svelte";
  import { page } from "$app/state";
  import Search from "@lucide/svelte/icons/search";
  import CatalogFields from "$lib/planning/CatalogFields.svelte";
  import { catalogSummary, draftMetadata, type CatalogMetadata } from "$lib/planning/catalog";
  import type { Entry, EntryKind } from "$lib/planning/session.svelte";
  import Sheet from "$lib/workspace/Sheet.svelte";
  import { kindNames, kindPlurals, type CatalogArea } from "./kinds";
  import type { CatalogHistory, CatalogSession } from "./session.svelte";

  let { session, area }: { session: CatalogSession; area: CatalogArea } = $props();

  const parents: Partial<Record<EntryKind, EntryKind>> = { device_type: "system_part" };
  const operations: Record<string, string> = {
    "catalog.create": "Erstellt",
    "catalog.update": "Geändert",
    "catalog.delete": "Gelöscht",
  };

  let kind = $derived.by(() => {
    const requested = page.url.searchParams.get("tab");
    return area.kinds.find((item) => item === requested) ?? area.kinds[0];
  });
  let entries = $derived(session.entries(kind));
  let names = $derived(new Map(session.catalog.map((entry) => [entry.id, entry.name])));
  let search = $state("");
  let query = $derived(search.trim().toLocaleLowerCase("de-CH"));
  let shown = $derived(
    entries.filter(
      (entry) =>
        !query ||
        [entry.name, entry.code, details(entry)].some((text) =>
          text.toLocaleLowerCase("de-CH").includes(query),
        ),
    ),
  );

  type Mode =
    | { type: "edit"; entry: Entry | null }
    | { type: "delete"; entry: Entry }
    | { type: "history"; entry: Entry; rows: CatalogHistory[] | null; failed: boolean };
  let mode = $state<Mode | null>(null);
  let name = $state("");
  let parent = $state("");
  let notification = $state("");
  let metadata = $state<CatalogMetadata>({});
  let code = $state("");
  let numberMin = $state<number>();
  let numberMax = $state<number>();
  let requiredParent = $derived(parents[kind]);
  // System parts and apparats contribute their code to the device designation.
  let coded = $derived(kind === "system_part" || kind === "device_type");

  function details(entry: Entry) {
    const parts = [
      entry.kind === "system_type" ? `${entry.code} · ${entry.numberMin}–${entry.numberMax}` : "",
      entry.kind === "system_part" || entry.kind === "device_type" ? entry.code : "",
      entry.parentId ? (names.get(entry.parentId) ?? "") : "",
      catalogSummary(entry, session.catalog),
      entry.notificationId ? (names.get(entry.notificationId) ?? "Meldeklasse") : "",
    ];
    return parts.filter(Boolean).join(" · ");
  }

  async function edit(entry: Entry | null) {
    name = entry?.name ?? "";
    parent = entry?.parentId ?? "";
    notification = entry?.notificationId ?? "";
    metadata = draftMetadata(kind, entry ?? undefined);
    code = entry?.code ?? "";
    numberMin = entry?.numberMin || undefined;
    numberMax = entry?.numberMax || undefined;
    session.invalidField = "";
    session.message = "";
    mode = { type: "edit", entry };
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (mode?.type !== "edit") return;
    const saved = mode.entry;
    const result = await session.change({
      action: saved ? "catalog.update" : "catalog.create",
      id: saved?.id,
      expectedRevision: saved?.revision,
      kind,
      name: name.trim(),
      parentId: requiredParent ? parent : "",
      metadata,
      notificationId: kind === "alarm_definition" ? notification : "",
      ...(kind === "system_type" ? { code, numberMin, numberMax } : {}),
      ...(coded ? { code } : {}),
    });
    if (result) mode = null;
    else if (session.invalidField) {
      await tick();
      document.getElementById("catalog-" + session.invalidField)?.focus();
    }
  }

  async function remove() {
    if (mode?.type !== "delete") return;
    const entry = mode.entry;
    if (await session.change({ action: "catalog.delete", id: entry.id, expectedRevision: entry.revision }))
      mode = null;
  }

  async function showHistory(entry: Entry) {
    const current: Mode = { type: "history", entry, rows: null, failed: false };
    mode = current;
    try {
      const rows = await session.history(entry.id);
      if (mode?.type === "history" && mode.entry.id === entry.id) mode = { ...current, rows };
    } catch {
      if (mode?.type === "history" && mode.entry.id === entry.id) mode = { ...current, failed: true };
    }
  }

  async function restore(row: CatalogHistory) {
    if (mode?.type !== "history") return;
    const current = session.catalog.find((entry) => entry.id === row.entityId);
    if (!current) return;
    const result = await session.change({
      action: "catalog.restore",
      id: current.id,
      entryId: row.id,
      expectedRevision: current.revision,
    });
    if (result) {
      const entry = session.catalog.find((item) => item.id === current.id) ?? current;
      await showHistory(entry);
    }
  }

  function formatTime(value: string) {
    return new Intl.DateTimeFormat("de-CH", { dateStyle: "short", timeStyle: "short" }).format(
      new Date(value),
    );
  }
</script>

<nav class="infra-project-tabs" aria-label={area.title + " nach Art"}>
  {#each area.kinds as item (item)}
    <a href={"?tab=" + item} aria-current={item === kind ? "page" : undefined}
      onclick={() => { search = ""; session.message = ""; }}>{kindPlurals[item]}</a>
  {/each}
</nav>

<section class="planning-panel" aria-labelledby="catalog-title">
  <div class="masterdata-heading">
    <h2 id="catalog-title">{kindPlurals[kind]}</h2>
    {#if session.canManage}
      <button type="button" disabled={session.busy} onclick={() => edit(null)}>{kindNames[kind]} erstellen</button>
    {/if}
  </div>
  <p role="status" class="planning-status">{mode ? "" : session.message}</p>
  {#if entries.length}
    <label class="infra-visually-hidden" for="catalog-search">{kindPlurals[kind]} durchsuchen</label>
    <div class="infra-search structure-search">
      <Search size={16} aria-hidden="true" />
      <input id="catalog-search" type="search" placeholder="Suchen …" bind:value={search} />
    </div>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (A named region exposes horizontal table scrolling to keyboard users.) -->
    <div class="masterdata-scroll" role="region" aria-labelledby="catalog-title" tabindex="0">
      <table class="masterdata-table" aria-labelledby="catalog-title">
        <thead><tr><th scope="col">Name</th><th scope="col">Angaben</th><th scope="col"><span class="infra-visually-hidden">Aktionen</span></th></tr></thead>
        <tbody>
          {#each shown as entry (entry.id)}
            <tr>
              <th scope="row">{entry.name}</th>
              <td class="technical">{details(entry)}</td>
              <td>
                <div class="planning-actions">
                  <button class="secondary" type="button" aria-label={entry.name + " Historie"} onclick={() => showHistory(entry)}>Historie</button>
                  {#if session.canManage}
                    <button class="secondary" type="button" aria-label={entry.name + " bearbeiten"} disabled={session.busy} onclick={() => edit(entry)}>Bearbeiten</button>
                    <button class="secondary" type="button" aria-label={entry.name + " löschen"} disabled={session.busy} onclick={() => { session.message = ""; mode = { type: "delete", entry }; }}>Löschen</button>
                  {/if}
                </div>
              </td>
            </tr>
          {:else}
            <tr><td colspan="3">Keine passenden Einträge.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <p>Es sind noch keine {kindPlurals[kind]} erfasst.</p>
  {/if}
  {#if !session.canManage}<p>Sie können die Stammdaten lesen. Änderungen nehmen Firmenadministratoren vor.</p>{/if}
</section>

{#if mode?.type === "edit"}
  <Sheet title={(mode.entry ? kindNames[kind] + " bearbeiten" : kindNames[kind] + " erstellen")} busy={session.busy} close={() => (mode = null)}>
    <form method="post" class="planning-form" aria-label="Eintrag bearbeiten" onsubmit={submit}>
      <label for="catalog-name">Name</label>
      <!-- svelte-ignore a11y_autofocus -->
      <input id="catalog-name" name="name" required maxlength="160" bind:value={name} disabled={session.busy} autofocus />
      {#if requiredParent}
        <label for="catalog-parentId">{kindNames[requiredParent]}</label>
        <select id="catalog-parentId" name="parent" bind:value={parent} disabled={session.busy}>
          <option value="">Ohne Zuordnung</option>
          {#each session.entries(requiredParent) as item (item.id)}<option value={item.id}>{item.name}</option>{/each}
        </select>
      {/if}
      {#if coded}
        <label for="catalog-code">Code</label>
        <input id="catalog-code" name="code" bind:value={code} maxlength="8" pattern="[A-Za-z0-9]{"{"}1,8{"}"}" autocapitalize="characters"
          disabled={session.busy} aria-invalid={session.invalidField === "code" || undefined} aria-describedby="catalog-code-hint" />
        <p class="hint" id="catalog-code-hint">{session.invalidField === "code" ? "Verwenden Sie einen freien Code aus Buchstaben und Ziffern." : "Teil des Kennzeichens, z. B. PU oder FUE. Leer lassen für einen Vorschlag aus dem Namen."}</p>
      {/if}
      {#if kind === "system_type"}
        <label for="catalog-code">Typcode</label><input id="catalog-code" name="code" bind:value={code} required maxlength="24" pattern={"[A-Za-z0-9_\\-]{1,24}"} disabled={session.busy} aria-invalid={session.invalidField === "code" || undefined} />
        <label for="catalog-numberMin">Erste Nummer</label><input id="catalog-numberMin" name="numberMin" type="number" min="1" max="2147483647" bind:value={numberMin} required disabled={session.busy} aria-invalid={session.invalidField === "numberMin" || undefined} />
        <label for="catalog-numberMax">Letzte Nummer</label><input id="catalog-numberMax" name="numberMax" type="number" min={numberMin ?? 1} max="2147483647" bind:value={numberMax} required disabled={session.busy} aria-invalid={session.invalidField === "numberMax" || undefined} />
        {#if session.invalidField === "numberMax"}<p>Der Bereich muss alle bereits verwendeten Nummern enthalten.</p>{/if}
        {#if session.invalidField === "code"}<p>Verwenden Sie einen freien Typcode.</p>{/if}
      {/if}
      <fieldset class="catalog-details" disabled={session.busy}><CatalogFields {kind} bind:metadata entries={session.catalog} invalidField={session.invalidField} /></fieldset>
      {#if kind === "alarm_definition"}
        <label for="entry-notification">Meldeklasse</label>
        <select id="entry-notification" name="notification" bind:value={notification} disabled={session.busy}>
          <option value="">Ohne Zuordnung</option>
          {#each session.entries("notification_class") as item (item.id)}<option value={item.id}>{item.name}</option>{/each}
        </select>
      {/if}
      <p role="status" class="planning-status">{session.message}</p>
      <div class="planning-actions"><button type="submit" disabled={session.busy}>Speichern</button><button class="secondary" type="button" disabled={session.busy} onclick={() => (mode = null)}>Abbrechen</button></div>
    </form>
  </Sheet>
{:else if mode?.type === "delete"}
  {@const entry = mode.entry}
  <Sheet title={kindNames[kind] + " löschen"} busy={session.busy} close={() => (mode = null)}>
    <p>«{entry.name}» endgültig löschen? Verwendete Einträge bleiben erhalten.</p>
    <p role="status" class="planning-status">{session.message}</p>
    <div class="planning-actions">
      <!-- svelte-ignore a11y_autofocus -->
      <button class="secondary" type="button" disabled={session.busy} onclick={() => (mode = null)} autofocus>Abbrechen</button>
      <button type="button" disabled={session.busy} onclick={remove}>Endgültig löschen</button>
    </div>
  </Sheet>
{:else if mode?.type === "history"}
  {@const entry = mode.entry}
  <Sheet title={"Historie · " + entry.name} busy={session.busy} close={() => (mode = null)}>
    <p role="status" class="planning-status">{session.message}</p>
    {#if mode.failed}<p role="alert">Die Historie konnte nicht geladen werden.</p>
    {:else if !mode.rows}<p role="status">Historie wird geladen …</p>
    {:else if !mode.rows.length}<p>Für diesen Eintrag ist keine Änderung erfasst.</p>
    {:else}
      <ol class="masterdata-history">
        {#each mode.rows as row (row.id)}
          <li>
            <div>
              <strong>{operations[row.operation] ?? row.operation} · Revision {row.revision}</strong>
              <p>{row.actor} · <time datetime={row.occurredAt}>{formatTime(row.occurredAt)}</time></p>
              {#if row.after && row.before && row.after.name !== row.before.name}<p>{row.before.name} → {row.after.name}</p>{/if}
            </div>
            {#if session.canManage && row.after && row.revision !== entry.revision}
              <button class="secondary" type="button" disabled={session.busy} onclick={() => restore(row)}>Diesen Stand wiederherstellen</button>
            {/if}
          </li>
        {/each}
      </ol>
    {/if}
  </Sheet>
{/if}

<style>
  .masterdata-heading {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 0.625rem;
    margin-bottom: 1rem;
  }
  .masterdata-heading h2 {
    margin: 0;
  }
  .masterdata-scroll {
    overflow-x: auto;
    margin-top: 0.75rem;
  }
  .masterdata-table {
    width: 100%;
    border-collapse: collapse;
  }
  .masterdata-table :is(th, td) {
    padding: 0.5rem 0.625rem;
    border-bottom: 1px solid var(--border);
    text-align: start;
    vertical-align: middle;
  }
  .masterdata-table thead th {
    font-size: 0.8125rem;
    font-weight: 500;
    color: var(--muted);
  }
  .masterdata-table tbody th {
    font-weight: 500;
  }
  .masterdata-table td:last-child {
    width: 1%;
    white-space: nowrap;
  }
  .masterdata-table td:last-child .planning-actions {
    flex-wrap: nowrap;
    justify-content: flex-end;
  }
  .catalog-details {
    display: grid;
    gap: 0.35rem;
    border: 0;
    margin: 0;
    padding: 0;
    min-width: 0;
  }
  .masterdata-history {
    display: grid;
    gap: 0.75rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .masterdata-history li {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 0.75rem;
    flex-wrap: wrap;
    padding-bottom: 0.75rem;
    border-bottom: 1px solid var(--border);
  }
  .masterdata-history p {
    margin: 0.2rem 0 0;
    font-size: 0.875rem;
  }
</style>
