<script lang="ts">
  import Sheet from "$lib/workspace/Sheet.svelte";
  import { catalogueFields, columns, detailColumns, specifications, type EditorRow, type Field } from "./model";
  import type { ProjectSession } from "./session.svelte";

  let { session, rows, close }: { session: ProjectSession; rows: EditorRow[]; close: () => void } = $props();

  // Designation and number identify a single device; they are not set for many at once.
  const choices = [...columns.device, ...detailColumns.device, ...specifications].filter(
    (column) => !["designation", "number"].includes(column.field),
  );
  let field = $state<Field>("name");
  let value = $state("");
  let group = $derived(catalogueFields[field]);
  let options = $derived(
    field === "acdc"
      ? [{ id: "AC", name: "AC" }, { id: "DC", name: "DC" }]
      : group
        ? session.planning.catalog.filter((entry) => entry.kind === group)
        : undefined,
  );

  function apply(event: SubmitEvent) {
    event.preventDefault();
    session.stageMany(rows, field, value.trim());
    close();
  }
</script>

<Sheet title={"Mehrfach bearbeiten · " + rows.length + (rows.length === 1 ? " Feldgerät" : " Feldgeräte")} {close}>
  <form class="planning-form" method="post" aria-label="Mehrfach bearbeiten" onsubmit={apply}>
    <label for="bulk-field">Feld</label>
    <select id="bulk-field" bind:value={field} onchange={() => (value = "")}>
      {#each choices as column (column.field)}<option value={column.field}>{column.label}</option>{/each}
    </select>
    <label for="bulk-value">Neuer Wert</label>
    {#if options}
      <select id="bulk-value" bind:value>
        <option value="">– leeren –</option>
        {#each options as option (option.id)}<option value={option.id}>{option.name}</option>{/each}
      </select>
    {:else}
      <input id="bulk-value" bind:value maxlength="250" autocomplete="off" />
    {/if}
    <p class="hint">Die Werte werden als Entwurf in die markierten Zeilen übernommen und erst mit «Entwurf speichern» gespeichert.</p>
    <div class="planning-actions">
      <button type="submit" disabled={!rows.length || session.locked}>Auf {rows.length} {rows.length === 1 ? "Gerät" : "Geräte"} anwenden</button>
      <button class="secondary" type="button" onclick={close}>Abbrechen</button>
    </div>
  </form>
</Sheet>
