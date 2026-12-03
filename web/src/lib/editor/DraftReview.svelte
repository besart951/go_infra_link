<script lang="ts">
  import Sheet from "$lib/workspace/Sheet.svelte";
  import { columns, detailColumns, specifications, type EditorRow, type Field } from "./model";
  import type { ProjectSession } from "./session.svelte";

  let { session, close, show }: { session: ProjectSession; close: () => void; show: (row: EditorRow) => void } = $props();
  const labels = new Map<Field, string>(
    [...columns.device, ...columns.bacnet, ...detailColumns.device, ...detailColumns.bacnet, ...specifications].map(
      (column) => [column.field, column.label],
    ),
  );
  let changes = $derived(session.pendingChanges());
  const title = (row: EditorRow) =>
    (row.kind === "device" ? session.designation(row) || session.value(row, "designation") : session.value(row, "fixedText")) ||
    (row.kind === "device" ? "Neues Feldgerät" : "Neues BACnet-Objekt");
  // Alarm values and references are summarised instead of printing raw JSON or ids.
  const shown = (field: Field, value: string) => {
    if (field === "alarm") return value ? "Alarmwerte" : "–";
    if (field === "softwareReferenceId") {
      const target = session.rows.find((row) => row.id === value);
      return target ? session.value(target, "fixedText") || "Objekt" : value ? "Objekt" : "–";
    }
    return session.planning.catalog.find((entry) => entry.id === value)?.name ?? (value || "–");
  };
</script>

<Sheet title={"Entwurf prüfen · " + changes.length + (changes.length === 1 ? " Zeile" : " Zeilen")} {close}>
  {#if !changes.length}<p>Es gibt keine ungespeicherten Änderungen.</p>{/if}
  <ul class="review-list">
    {#each changes as change (change.row.id)}
      <li>
        <div class="review-head">
          <strong class="technical">{title(change.row)}</strong>
          <span class="review-kind">{change.row.unavailable ? "nicht verfügbar" : change.created ? "neu" : change.deleted ? "wird gelöscht" : session.conflicts(change.row) ? "Konflikt" : "geändert"}</span>
        </div>
        {#if change.fields.length}
          <dl>
            {#each change.fields as item (item.field)}
              <div><dt>{labels.get(item.field) ?? item.field}</dt><dd>{#if !change.created}<s>{shown(item.field, item.before)}</s> → {/if}{shown(item.field, item.after)}</dd></div>
            {/each}
          </dl>
        {/if}
        <div class="planning-actions">
          {#if !change.row.unavailable}<button class="secondary" type="button" onclick={() => show(change.row)}>Anzeigen</button>{/if}
          <button class="secondary" type="button" disabled={session.locked} onclick={() => session.reset(change.row)}>{change.created ? "Entwurf entfernen" : "Zurücksetzen"}</button>
        </div>
      </li>
    {/each}
  </ul>
</Sheet>

<style>
  .review-list { display: grid; gap: 0.75rem; margin: 0; padding: 0; list-style: none; }
  .review-list li { padding: 0.75rem; border: 1px solid var(--border); border-radius: 0.5rem; }
  .review-head { display: flex; justify-content: space-between; gap: 0.5rem; overflow-wrap: anywhere; }
  .review-kind { color: var(--muted); font-size: 0.75rem; }
  dl { display: grid; gap: 0.25rem; margin: 0.5rem 0; padding: 0; border: 0; }
  dl div { display: grid; grid-template-columns: 9rem minmax(0, 1fr); gap: 0.5rem; font-size: 0.8125rem; }
  dd { margin: 0; font-family: inherit; overflow-wrap: anywhere; }
  s { color: var(--muted); }
</style>
