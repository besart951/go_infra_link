<script lang="ts">
  import { signingOut } from "./draft-storage";
  import { onMount, tick, untrack } from "svelte";
  import Search from "@lucide/svelte/icons/search";
  import BacnetDetails from "./BacnetDetails.svelte";
  import CreateRow from "./CreateRow.svelte";
  import EditorCell from "./EditorCell.svelte";
  import TemplateAssistant from "./TemplateAssistant.svelte";
  import DeviceAssignment from "./DeviceAssignment.svelte";
  import BulkCreate from "./BulkCreate.svelte";
  import Renumber from "./Renumber.svelte";
  import PresenceAvatars from "$lib/workspace/PresenceAvatars.svelte";
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import { columns, detailColumns, specifications, type EditorRow, type Kind } from "./model";
  import { ProjectSession, type EditorLink } from "./session.svelte";
  import "./editor.css";

  let { projectId, system, initialSearch, link, onSystemChange, onAccessChange }: {
    projectId: string; system: string; initialSearch: string; link: EditorLink | null; onSystemChange: (id: string) => void; onAccessChange: () => Promise<void>;
  } = $props();
  const session = untrack(() => new ProjectSession(projectId, system, initialSearch.trim(), onAccessChange, link));
  const pageSize = 100;
  let filter = $state(untrack(() => initialSearch.trim()));
  let filterTimer: ReturnType<typeof setTimeout>;
  // Column choices stay per browser; storage can be unavailable or blocked.
  function stored(key: string) {
    try { return localStorage.getItem("infralink-editor-" + key) === "true"; } catch { return false; }
  }
  function remember(key: string, value: boolean) {
    try { localStorage.setItem("infralink-editor-" + key, String(value)); } catch { /* keep the choice for this view */ }
  }
  let showDetails = $state(stored("details"));
  let showSpecs = $state(stored("specs"));
  let assigning = $state<EditorRow | null>(null);
  const sortable = new Set(["designation", "name", "bmk", "description", "number"]);
  let linkRevealed = false;
  let systems = $derived(session.planning.nodes.filter((node) => node.kind === "system"));
  let devices = $derived(session.displayed.filter((row) => row.kind === "device" && (
    session.page.ids.includes(row.id) || session.has(row) || session.focusedRow === row.id ||
      (session.linkedRow && session.linked?.deviceId === row.id) ||
      session.displayed.some((child) => child.parentId === row.id && (session.has(child) || session.focusedRow === child.id))
  )));
  // The device a person works on, shared with others after a short pause.
  let focusedDevice = $derived.by(() => {
    const row = session.focusedRow.startsWith("draft-") ? undefined : session.rows.find((item) => item.id === session.focusedRow);
    return row ? (row.kind === "bacnet" ? row.parentId : row.id) : "";
  });
  $effect(() => {
    const device = focusedDevice;
    const timer = setTimeout(() => session.locate(device), 400);
    return () => clearTimeout(timer);
  });
  let lastPage = $derived(Math.max(0, Math.ceil(session.page.total / pageSize) - 1));
  const statusText = {
    loading: "Editor wird geladen …", connecting: "Live-Verbindung wird aufgebaut …",
    live: "Live verbunden", offline: "Offline · Lokale Entwürfe bleiben erhalten.",
    denied: "Sie haben keinen Zugriff mehr auf dieses Projekt.",
  };

  function fields(kind: Kind) {
    return [...columns[kind], ...(showDetails && (kind === "bacnet" || session.detailsReady) ? detailColumns[kind] : []),
      ...(showSpecs && kind === "device" && session.detailsReady ? specifications : [])];
  }

  async function save() {
    const saveButton = document.activeElement;
    await session.commit();
    if (!session.count && saveButton instanceof HTMLElement && !saveButton.isConnected && document.activeElement === document.body)
      document.getElementById("editor-filter")?.focus();
    const rowId = session.error?.rowId || session.conflictId;
    if (!rowId) return;
    const row = session.displayed.find((item) => item.id === rowId);
    if (!row) return;
    if (row.kind === "bacnet" && !session.expanded.includes(row.parentId)) await session.toggleChildren(row.parentId);
    if (specifications.some((item) => item.field === session.error?.field)) showSpecs = true;
    if (detailColumns[row.kind].some((item) => item.field === session.error?.field)) showDetails = true;
    if ((showDetails || showSpecs) && row.kind === "device") await session.loadDeviceDetails();
    await tick();
    (document.getElementById("cell-" + row.id + "-" + session.error?.field) ??
      document.getElementById("editor-action-" + row.id))?.focus();
  }

  function setSystem(id: string) {
    clearTimeout(filterTimer);
    session.selectView(id, filter.trim());
    onSystemChange(id);
  }

  async function reveal(row: EditorRow, field: string) {
    if (detailColumns[row.kind].some((item) => item.field === field)) showDetails = true;
    if (row.kind === "device" && specifications.some((item) => item.field === field)) showSpecs = true;
    if (row.kind === "device" && (showDetails || showSpecs)) await session.loadDeviceDetails();
    if (row.kind === "bacnet" && !session.expanded.includes(row.parentId)) await session.toggleChildren(row.parentId);
    await tick();
    if (session.linkedRow?.id !== row.id) return;
    const column = fields(row.kind).find((item) => item.field === field) ?? columns[row.kind][0];
    const cell = document.getElementById("cell-" + row.id + "-" + column.field);
    const fallback = document.getElementById("editor-row-" + row.id);
    const focus = cell ?? fallback;
    focus?.scrollIntoView({ block: "nearest", inline: "nearest" });
    focus?.focus({ preventScroll: true });
  }

  $effect(() => session.persist());
  $effect(() => {
    const row = session.linkedRow;
    if (!row || linkRevealed) return;
    linkRevealed = true;
    void reveal(row, session.linked?.field ?? "");
  });

  onMount(() => {
    void (showDetails || showSpecs ? session.loadDeviceDetails() : session.connect());
    return () => { clearTimeout(filterTimer); session.close(); };
  });
</script>

<svelte:window onoffline={() => session.offline()} ononline={() => void session.connect()} onpagehide={() => session.persist()}
  onpageshow={(event) => { if (event.persisted) void session.connect(); }}
  onbeforeunload={(event) => { if (session.count > 0 && !session.locked && !signingOut()) event.preventDefault(); }} />
<svelte:document onvisibilitychange={() => { if (!document.hidden && session.status === "offline") void session.connect(); }} />

<section class="live-editor workspace-panel" id="projekteditor" aria-labelledby="editor-title"
  onfocusin={(event) => {
    const target = event.target;
    session.focusedRow = target instanceof HTMLElement ? target.closest<HTMLElement>("tr[data-row-id]")?.dataset.rowId ?? "" : "";
  }}
  onfocusout={(event) => {
    const target = event.relatedTarget;
    if (!(target instanceof Node) || !event.currentTarget.contains(target)) session.focusedRow = "";
  }}>
  <div class="editor-heading">
    <h2 id="editor-title">Projekteditor</h2>
    <div class="editor-status" role="status">
      <span class="editor-connection" data-status={session.status}>{statusText[session.status]}</span>
      {#if session.status === "live"}
        <span>{session.presence} {session.presence === 1 ? "Person" : "Personen"} im Projekt</span>
        {#if !session.canWrite}<span>Nur lesen</span>{/if}
      {/if}
    </div>
    <!-- Outside the status region, so moving people are not announced. -->
    <PresenceAvatars people={session.people} />
  </div>
  {#if session.canWrite || session.displayed.length || filter || system}
    <div class="editor-toolbar">
      <label class="infra-visually-hidden" for="editor-filter">Feldgeräte und BACnet suchen</label>
      <div class="infra-search">
        <Search size={16} aria-hidden="true" />
        <input id="editor-filter" type="search" placeholder="Suchen …" bind:value={filter}
          maxlength="250" oninput={(event) => {
            clearTimeout(filterTimer);
            const query = event.currentTarget.value.trim();
            filterTimer = setTimeout(() => session.selectView(system, query), 240);
          }} />
      </div>
      <div>
        <label class="infra-visually-hidden" for="editor-system">Nach System filtern</label>
        <select id="editor-system" value={system} onchange={(event) => setSystem(event.currentTarget.value)}>
          <option value="">Alle Systeme</option>
          <option value="unassigned">Ohne System</option>
          {#if system && system !== "unassigned" && !systems.some((item) => item.id === system)}
            <option value={system}>Gewähltes System</option>
          {/if}
          {#each systems as item (item.id)}
            <option value={item.id}>{item.name}</option>
          {/each}
        </select>
      </div>
      {#if session.canWrite}
        <CreateRow {session} />
        <BulkCreate {session} {system} />
        <Renumber {session} {devices} />
        <TemplateAssistant {session} />
      {/if}
    </div>
    <div class="editor-toolbar editor-view-options">
      <button type="button" class="secondary editor-view-button" popovertarget="editor-view">Ansicht</button>
      <div id="editor-view" class="editor-view-menu" popover role="group" aria-label="Spalten">
        <label><input type="checkbox" bind:checked={showDetails} onchange={(event) => {
          remember("details", event.currentTarget.checked);
          if (event.currentTarget.checked) void session.loadDeviceDetails();
        }} /> Weitere Felder</label>
        <label><input type="checkbox" bind:checked={showSpecs} onchange={(event) => {
          remember("specs", event.currentTarget.checked);
          if (event.currentTarget.checked) void session.loadDeviceDetails();
        }} /> Gerätespezifikationen</label>
      </div>
      {#if (showDetails || showSpecs) && !session.detailsReady && session.status !== "offline"}
        <span role="status">Gerätedetails werden geladen …</span>
      {/if}
    </div>
  {/if}

  {#if session.count}
    {#if session.storageFailed}<p role="alert">Der Browser kann diesen Entwurf nur im geöffneten Editor behalten. Speichern Sie die Änderungen vor dem Verlassen der Seite.</p>{/if}
    <div class="editor-drafts workspace-panel" aria-label="Arbeitsentwurf">
      <span>{session.count} {session.count === 1 ? "Zeile mit Entwurf" : "Zeilen mit Entwürfen"}</span>
      <button type="button" onclick={save} disabled={session.pending || !session.canWrite || session.status !== "live" || (session.unavailable > 0 && !session.locked)}>Entwurf speichern</button>
      <button class="secondary" type="button" onclick={() => session.discard()} disabled={session.locked}>Alle Entwürfe verwerfen</button>
    </div>
    {#if session.unavailable > 0 && session.status === "live"}
      <div class="editor-drafts workspace-panel" aria-label="Entwürfe ohne Zugriff">
        <p role="status">
          {session.unavailable} {session.unavailable === 1 ? "Entwurf ist" : "Entwürfe sind"}
          durch eine geänderte Projektfreigabe oder gelöschte Zeilen nicht mehr verfügbar.
        </p>
        <button type="button" class="secondary" disabled={session.locked}
          onclick={() => session.discardUnavailable()}>Nicht verfügbare Entwürfe verwerfen</button>
      </div>
    {/if}
  {/if}
  <p class="editor-message" role="status">{session.message}</p>
  {#if session.linked && !session.linkedRow && session.status === "live"}
    <p role="status">Der verlinkte Datensatz ist in diesem Projekt nicht verfügbar.</p>
  {/if}

  {#if devices.length}
    {@const group = fields("device")}
    <h3 id="editor-device">Feldgeräte</h3>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (A named region exposes horizontal table scrolling to keyboard users.) -->
    <div class="editor-scroll" role="region" aria-labelledby="editor-device" tabindex="0">
      <table aria-labelledby="editor-device">
        <thead><tr>
          {#each group as column, index (column.field)}
            {@const key = session.sortKey.replace(/^-/, "")}
            {@const descending = session.sortKey.startsWith("-")}
            <th scope="col" aria-sort={key === column.field ? (descending ? "descending" : "ascending") : undefined}>
              {#if sortable.has(column.field)}
                <button type="button" class="editor-sort" onclick={() => session.sortBy(column.field)}>
                  {column.label}
                  {#if key === column.field}
                    {#if descending}<ArrowDown size={13} aria-hidden="true" />{:else}<ArrowUp size={13} aria-hidden="true" />{/if}
                  {/if}
                </button>
              {:else}{column.label}{/if}
            </th>
            {#if index === 1}<th scope="col">SPS-System</th>{/if}
          {/each}
          <th scope="col">Aktionen</th>
        </tr></thead>
        <tbody>
          {#each devices as row (row.id)}
            <tr id={"editor-row-" + row.id} data-row-id={row.id} tabindex="-1" class:row-draft={session.has(row)}>
              {#each group as column, index (column.field)}
                <td><EditorCell {row} field={column.field} label={column.label} {session} /></td>
                {#if index === 1}<td class="editor-system"><span class="cell-label">SPS-System</span>{session.systemOf(row)?.name ?? "–"}</td>{/if}
              {/each}
              <td class="editor-row-actions">
                <button class="secondary" type="button" aria-expanded={session.expanded.includes(row.id)}
                  aria-controls={session.expanded.includes(row.id) ? "bacnet-" + row.id : undefined}
                  onclick={() => session.toggleChildren(row.id)}>BACnet-Objekte</button>
                {#if row.revision > 0}
                  <button class="secondary" type="button" onclick={() => (assigning = row)}
                    aria-label={"Zuordnungen für " + (session.designation(row) || session.value(row, "designation")) + " bearbeiten"}>Zuordnen</button>
                {/if}
                {@render actions(row)}
              </td>
            </tr>
            {#if session.expanded.includes(row.id)}
              {@const page = session.childPages[row.id]}
              {@const children = session.displayed.filter((child) => child.kind === "bacnet" && child.parentId === row.id &&
                (page?.ids.includes(child.id) || session.has(child) || session.focusedRow === child.id || session.linkedRow?.id === child.id))}
              <tr><td colspan={group.length + 2} class="editor-child-slot">
                <section id={"bacnet-" + row.id} aria-labelledby={"bacnet-title-" + row.id}>
                  <h4 id={"bacnet-title-" + row.id}>BACnet-Objekte · {session.designation(row) || session.value(row, "designation")}</h4>
                  {#if session.childErrors[row.id]}
                    <p role="status">{session.childErrors[row.id]}</p>
                    <button type="button" class="secondary" onclick={() => session.loadChildren(row.id)}>Erneut laden</button>
                  {/if}
                  {#if children.length}
                    {@render childTable(row.id, children)}
                  {:else if page || row.revision === 0}
                    <p>Für dieses Feldgerät gibt es keine BACnet-Objekte.</p>
                  {:else if !session.childErrors[row.id]}
                    <p role="status">BACnet-Objekte werden geladen …</p>
                  {/if}
                  {#if page && page.total > pageSize}
                    {@render pagination("BACnet-Objekte", page.page, Math.ceil(page.total / pageSize) - 1,
                      (index) => void session.loadChildren(row.id, index))}
                  {/if}
                </section>
              </td></tr>
            {/if}
          {/each}
        </tbody>
      </table>
    </div>
    {#if lastPage > 0}
      {@render pagination("Feldgeräte", session.page.page, lastPage,
        (index) => session.selectView(system, filter.trim(), index))}
    {/if}
  {:else if session.status === "live"}
    <p>{filter || system ? "Keine passenden Feldgeräte." : "Das Projekt enthält noch keine Feldgeräte."}</p>
  {/if}

  {#snippet actions(row: EditorRow)}
    {#if row.kind === "bacnet"}<BacnetDetails {session} {row} />{/if}
    {#if session.conflicts(row)}
      <p>Konflikt mit dem Serverstand.</p>
      {#if session.rows.some((item) => item.id === row.id)}
        <button class="secondary" type="button" disabled={!session.canWrite || session.locked}
          onclick={async () => {
            session.rebase(row);
            await tick();
            document.getElementById("cell-" + row.id + "-" + columns[row.kind][0].field)?.focus();
          }}>Entwurf übernehmen</button>
      {/if}
    {/if}
    {#if session.has(row)}
      {#if session.deleted(row)}<p>Zum Löschen vorgemerkt.</p>{/if}
      <button id={"editor-action-" + row.id} class="secondary" type="button" disabled={session.locked}
        onclick={() => session.reset(row)}>{row.revision === 0 ? "Entwurf entfernen" : "Zeile zurücksetzen"}</button>
    {:else if row.kind === "bacnet" && session.canWrite}
      <button id={"editor-action-" + row.id} class="secondary editor-delete" type="button" disabled={session.locked}
        onclick={() => session.remove(row)}>Löschen vormerken</button>
    {/if}
  {/snippet}

  {#snippet childTable(deviceId: string, rows: EditorRow[])}
    {@const group = fields("bacnet")}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (The inner table can be wider than the device row.) -->
    <div class="editor-scroll editor-child-scroll" role="region" aria-labelledby={"bacnet-title-" + deviceId} tabindex="0">
      <table aria-labelledby={"bacnet-title-" + deviceId}>
        <thead><tr>
          {#each group as column (column.field)}<th scope="col">{column.label}</th>{/each}
          {#if session.canWrite || session.count}<th scope="col">Aktionen</th>{/if}
        </tr></thead>
        <tbody>
          {#each rows as row (row.id)}
            <tr id={"editor-row-" + row.id} data-row-id={row.id} tabindex="-1" class:row-draft={session.has(row)} class:row-deleted={session.deleted(row)}>
              {#each group as column (column.field)}
                <td><EditorCell {row} field={column.field} label={column.label} {session} /></td>
              {/each}
              {#if session.canWrite || session.count}<td class="editor-row-actions">{@render actions(row)}</td>{/if}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/snippet}

  {#snippet pagination(label: string, current: number, max: number, select: (index: number) => void)}
    <nav aria-label={label + " Seiten"} class="editor-pages">
      <button class="secondary" type="button" disabled={current <= 0} onclick={() => select(current - 1)}>Zurück</button>
      <span>Seite {current + 1} von {max + 1}</span>
      <button class="secondary" type="button" disabled={current >= max} onclick={() => select(current + 1)}>Weiter</button>
    </nav>
  {/snippet}
</section>

{#if assigning}
  <DeviceAssignment {projectId} row={assigning}
    title={"Zuordnung · " + (session.designation(assigning) || session.value(assigning, "designation"))}
    close={() => (assigning = null)} changed={() => session.refreshOptions()} />
{/if}
