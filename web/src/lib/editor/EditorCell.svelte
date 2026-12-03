<script lang="ts">
  import { tick } from "svelte";
  import AlarmCell from "./AlarmCell.svelte";
  import { catalogueFields, hardwareTypes, inputMode, objectTypes, type EditorRow, type Field } from "./model";
  import type { ProjectSession } from "./session.svelte";

  let { row, field, label, session, idPrefix = "cell" }: { idPrefix?: string; row: EditorRow; field: Field; label: string; session: ProjectSession } = $props();
  let value = $derived(session.value(row, field));
  let fieldId = $derived(idPrefix + "-" + row.id + "-" + field);
  let editable = $derived(session.canWrite && session.status !== "denied");
  let inactive = $derived(!editable || session.locked || session.deleted(row));
  let changed = $derived(row.revision > 0 && session.has(row, field));
  let current = $derived(row.values[field] ?? "");
  let conflictingValue = $derived(changed && session.conflicts(row) && current !== value);
  let resolvable = $derived(conflictingValue && session.fieldConflict(row, field) && !inactive);
  // A server error wins; otherwise a number already used in the same group is flagged while typing.
  let clash = $derived(field === "number" && session.has(row, field) ? session.numberClash(row) : "");
  let error = $derived(session.error?.rowId === row.id && session.error.field === field ? session.error.message : clash ? `Die Nummer ist bereits bei ${clash} vergeben.` : "");
  let group = $derived(catalogueFields[field]);
  let options = $derived.by((): { id: string; name: string }[] | undefined => {
    if (field === "softwareType") return objectTypes.map((id) => ({ id, name: id }));
    if (field === "hardwareType") return hardwareTypes.map((id) => ({ id, name: id }));
    if (field === "acdc") return ["AC", "DC"].map((id) => ({ id, name: id }));
    if (field === "gmsVisible" || field === "optional") return [{ id: "true", name: "Ja" }, { id: "false", name: "Nein" }];
    if (field === "softwareReferenceId") return session.referenceChoices(row.parentId, row.id);
    if (group) return session.planning.catalog.filter((entry) => entry.kind === group &&
      (field !== "apparatId" || !entry.parentId || entry.parentId === session.value(row, "systemPartId")));
  });
  let visibleValue = $derived(options?.find((option) => option.id === value)?.name ?? value);
  // A complete hierarchy with part, apparat and number defines the designation.
  let automatic = $derived(field === "designation" ? session.designation(row) : "");

  async function reset() {
    session.reset(row, field);
    await tick();
    document.getElementById(fieldId)?.focus();
  }

  function keydown(event: KeyboardEvent) {
    if (event.isComposing || inactive || !(event.target instanceof HTMLElement)) return;
    if (event.key === "Escape" && changed) {
      event.preventDefault();
      void reset();
    }
    if (event.target.closest("dialog")) return;
    if (event.key === "Tab" && !event.shiftKey && changed) {
      const table = event.target.closest("table");
      const fields = Array.from(table?.querySelectorAll<HTMLElement>("[data-editor-field]:not(:disabled, [readonly])") ?? [])
        .filter((input) => input.closest("table") === table && input.getClientRects().length);
      const index = fields.indexOf(event.target);
      const next = fields[index + 1];
      if (index >= 0 && next) {
        event.preventDefault();
        next.focus();
      }
    }
    if (event.key === "Enter" && event.target.matches("input")) {
      event.preventDefault();
      event.target.closest("tr")?.nextElementSibling?.querySelector<HTMLElement>('[data-editor-field="' + field + '"]')?.focus();
    }
    if (event.altKey && (event.key === "ArrowLeft" || event.key === "ArrowRight")) {
      const inputs = Array.from(event.target.closest("tr")?.querySelectorAll<HTMLElement>("[data-editor-field]:not(:disabled, [readonly])") ?? []);
      const index = inputs.indexOf(event.target);
      const next = inputs[index + (event.key === "ArrowLeft" ? -1 : 1)];
      if (index >= 0 && next) {
        event.preventDefault();
        next.focus();
      }
    }
  }
</script>

{#if automatic}
  <span class="cell-label">{label}</span>
  <span class="technical editor-designation" id={fieldId} title="Automatisch aus Gebäude, SPS-System, Anlagenteil, Apparat und Nummer">{automatic}</span>
{:else if field === "alarm"}
  <AlarmCell {row} {session} {fieldId} {value} {editable} {inactive} {error} />
{:else if editable || changed || row.revision === 0}
  <label class="cell-label" for={fieldId}>{label}</label>
  {#if options}
    <select id={fieldId} data-editor-field={field} {value} disabled={inactive}
      aria-invalid={!!error} aria-describedby={error ? fieldId + "-error" : undefined}
      onchange={(event) => session.stage(row, field, event.currentTarget.value)} onkeydown={keydown}>
      {#if field !== "softwareType"}<option value="" disabled={field === "gmsVisible" || field === "optional"}>–</option>{/if}
      {#if value && !options.some((option) => option.id === value)}<option {value} disabled>Nicht verfügbar</option>{/if}
      {#each options as option (option.id)}<option value={option.id}>{option.name}</option>{/each}
    </select>
  {:else}
    <input id={fieldId} data-editor-field={field} type="text" inputmode={inputMode(field)}
      autocomplete="off" {value} readonly={inactive} aria-invalid={!!error}
      aria-describedby={error ? fieldId + "-error" : undefined}
      oninput={(event) => session.stage(row, field, event.currentTarget.value)} onkeydown={keydown} />
  {/if}
{:else}
  <span>{visibleValue || "–"}</span>
{/if}
{#if conflictingValue}
  <div class="cell-note">
    <p>Serverstand · {current || "–"}</p>
    {#if resolvable}
      <span class="cell-resolve">
        <button class="secondary" type="button" aria-label={label + ": Serverstand übernehmen"} onclick={() => session.resolveField(row, field, "server")}>Server</button>
        <button class="secondary" type="button" aria-label={label + ": Meinen Wert behalten"} onclick={() => session.resolveField(row, field, "local")}>Meiner</button>
      </span>
    {/if}
  </div>
{/if}
{#if error}<p class="cell-note" id={fieldId + "-error"}>{error}</p>{/if}
{#if changed && !inactive}
  <button class="secondary editor-cell-reset" type="button" aria-label={label + " zurücksetzen"} onclick={reset}>Zurücksetzen</button>
{/if}





