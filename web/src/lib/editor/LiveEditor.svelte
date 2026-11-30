<script lang="ts">
  import { onMount, untrack } from "svelte";
  import Search from "@lucide/svelte/icons/search";
  import CreateRow from "./CreateRow.svelte";
  import EditorCell from "./EditorCell.svelte";
  import { columns, ProjectSession, type Kind } from "./session.svelte";
  import "./editor.css";

  let { projectId, onAccessChange }: { projectId: string; onAccessChange: () => Promise<void> } = $props();
  // The parent keys this component by tenant and project. Each subscription owns its cursor and drafts.
  const session = untrack(() => new ProjectSession(projectId, onAccessChange));
  const kinds: Kind[] = ["device", "bacnet"];
  let filter = $state("");
  let query = $derived(filter.trim().toLocaleLowerCase("de-CH"));
  const titles = { device: "Feldgeräte", bacnet: "BACnet-Objekte" };
  let parents = $derived(new Map(session.rows.filter((row) => row.kind === "device").map((row) => [row.id, row.values.designation])));
  let matchingRows = $derived(new Set(session.rows.filter((row) =>
    !query || [...Object.values(row.values), parents.get(row.parentId)].some((value) =>
      String(value ?? "").toLocaleLowerCase("de-CH").includes(query),
    ),
  ).map((row) => row.id)));
  const statusText = {
    loading: "Editor wird geladen …", connecting: "Live-Verbindung wird aufgebaut …",
    live: "Live verbunden", offline: "Offline · Lokale Entwürfe bleiben erhalten.",
    denied: "Sie haben keinen Zugriff mehr auf dieses Projekt.",
  };

  onMount(() => {
    const current = session;
    void current.connect();
    return () => current.close();
  });
</script>

<svelte:window onoffline={() => session.offline()} ononline={() => void session.connect()} />

<section class="live-editor workspace-panel" id="projekteditor" aria-labelledby="editor-title">
  <div class="editor-heading">
    <h2 id="editor-title">Projekteditor</h2>
    <div role="status" aria-live="polite" class="editor-status">
      <span class="editor-connection" data-status={session.status}>{statusText[session.status]}</span>
      {#if session.status === "live"}
        <span>{session.presence} {session.presence === 1 ? "Person" : "Personen"} im Projekt</span>
        {#if !session.canWrite}<span>Nur lesen</span>{/if}
      {/if}
    </div>
  </div>
  {#if session.canWrite || session.rows.length}
    <div class="editor-toolbar">
      {#if session.rows.length}
        <label class="infra-visually-hidden" for="editor-filter">Feldgeräte und BACnet suchen</label>
        <div class="infra-search">
          <Search size={16} aria-hidden="true" />
          <input id="editor-filter" type="search" placeholder="Suchen …" bind:value={filter} />
        </div>
      {/if}
      {#if session.canWrite}<CreateRow {session} />{/if}
    </div>
  {/if}
  {#if session.rows.length}
    {#each kinds as kind (kind)}
      {@const rows = session.rows.filter((row) => row.kind === kind)}
      {#if rows.length}
        <h3 id={"editor-" + kind}>{titles[kind]}</h3>
        {#if query && !rows.some((row) => matchingRows.has(row.id))}
          <p class="editor-no-results">Keine passenden Einträge.</p>
        {/if}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard users scroll wide engineering tables in this named region.) -->
        <div class="editor-scroll" role="region" aria-labelledby={"editor-" + kind} tabindex="0">
          <table aria-labelledby={"editor-" + kind}>
            <thead><tr>
              {#if kind === "bacnet"}<th scope="col">Feldgerät</th>{/if}
              {#each columns[kind] as column (column.field)}<th scope="col">{column.label}</th>{/each}
            </tr></thead>
            <tbody>
              {#each rows as row (row.id)}
                <tr data-row-id={row.id} class:filtered-row={!matchingRows.has(row.id)}>
                  {#if kind === "bacnet"}<th scope="row">{parents.get(row.parentId) ?? "–"}</th>{/if}
                  {#each columns[kind] as column (column.field)}
                    <td><EditorCell {row} field={column.field} label={column.label} {session}/></td>
                  {/each}
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else}
        <p>Keine {titles[kind]} vorhanden.</p>
      {/if}
    {/each}
  {:else if session.status === "live"}
    <p>Das Projekt enthält noch keine Feldgeräte oder BACnet-Objekte.</p>
  {/if}
</section>
