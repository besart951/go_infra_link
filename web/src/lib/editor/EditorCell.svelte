<script lang="ts">
  import { validation, objectTypes, type Edit, type EditorRow, type Field, type ProjectSession } from "./session.svelte";
  let { row, field, label, session }: { row: EditorRow; field: Field; label: string; session: ProjectSession } = $props();
  let draft = $state<{ base: string; value: string } | null>(null);
  let operation: Edit | null = null;
  let pending = $state(false);
  let message = $state("");
  let invalid = $state(false);
  let current = $derived(row.values[field] ?? "");
  let value = $derived(draft?.value ?? current);
  let conflict = $derived(draft !== null && current !== draft.base && current !== draft.value);
  let fieldId = $derived("cell-" + row.id + "-" + field);
  let editable = $derived(session.canWrite && session.status !== "denied");

  function change(value: string) {
    if (pending || !editable) return;
    draft = { base: draft?.base ?? current, value };
    message = "";
    invalid = false;
    operation = null;
  }

  function finishDraft(trigger?: HTMLElement) {
    if (trigger && document.activeElement === trigger) document.getElementById(fieldId)?.focus();
    draft = null;
  }

  function discard(trigger?: HTMLElement) {
    if (pending) return;
    finishDraft(trigger);
    operation = null;
    message = "";
    invalid = false;
  }

  async function confirm(overwrite = false, trigger?: HTMLElement) {
    if (!draft || pending || !editable || (conflict && !overwrite && !operation)) return;
    if (session.status !== "live") {
      message = "Der Entwurf bleibt bis zur nächsten Verbindung erhalten.";
      return;
    }
    const error = validation(field, draft.value);
    if (error) { invalid = true; message = error; return; }
    if (!operation && current === draft.value) { finishDraft(trigger); message = "Gespeichert."; return; }
    if (overwrite) operation = null;
    operation ??= { rowId: row.id, field, value: draft.value, expectedRevision: row.revision, operationId: crypto.randomUUID() };
    pending = true;
    message = "Wird gespeichert …";
    try {
      const result = await session.save(operation);
      operation = null;
      if (result === "saved") {
        finishDraft(trigger);
        message = "Gespeichert.";
      } else if (result === "invalid") {
        invalid = true;
        message = "Dieser Wert ist für das Feld nicht zulässig oder bereits vergeben.";
      } else if (result === "conflict") {
        message = "Der Datensatz wurde geändert. Prüfen und bestätigen Sie Ihren Entwurf erneut.";
      } else {
        message = "Die Schreibberechtigung hat sich geändert.";
      }
    } catch {
      message = "Speicherung unbestätigt. Sie können denselben Entwurf erneut speichern.";
    } finally {
      pending = false;
    }
  }

  function keydown(event: KeyboardEvent) {
    if (event.isComposing) return;
    if (event.key === "Escape") { event.preventDefault(); discard(); }
    if (event.key === "Enter" || event.key === "Tab") {
      if (event.key === "Enter") event.preventDefault();
      if (event.key === "Tab" && draft && event.target instanceof HTMLElement) {
        const region = event.target.closest(".live-editor");
        const cells = Array.from(region?.querySelectorAll<HTMLElement>("td input, td select") ?? []);
        const index = cells.indexOf(event.target);
        const candidates = event.shiftKey ? cells.slice(0, index).reverse() : cells.slice(index + 1);
        const next = candidates.find((cell) => cell.getClientRects().length > 0 && !cell.matches(':disabled, [readonly], [aria-disabled="true"]'));
        if (next) { event.preventDefault(); next.focus(); }
      }
      void confirm();
    }
  }
</script>

{#if editable || draft}
  <label class="cell-label" for={fieldId}>{label}</label>
  {#if field === "softwareType"}
    <select id={fieldId} value={value} aria-disabled={!editable || pending}
      onpointerdown={(event) => { if (!editable || pending) event.preventDefault(); }}
      onkeydown={(event) => {
        if (!editable || pending) {
          if (event.key === "Tab") keydown(event);
          else event.preventDefault();
        }
      }}
      aria-invalid={invalid} aria-describedby={message || conflict ? fieldId + "-note" : undefined}
      onchange={(event) => {
        if (!editable || pending) { event.currentTarget.value = value; return; }
        change(event.currentTarget.value);
        void confirm();
      }}>
      {#each objectTypes as type (type)}<option value={type}>{type}</option>{/each}
    </select>
  {:else}
    <input id={fieldId} type="text" inputmode={field === "softwareNumber" ? "numeric" : "text"}
      autocomplete="off" {value} readonly={!editable || pending}
      aria-invalid={invalid} aria-describedby={message || conflict ? fieldId + "-note" : undefined}
      oninput={(event) => change(event.currentTarget.value)} onkeydown={keydown} />
  {/if}
  <div class="cell-note" id={fieldId + "-note"} aria-live="polite">
    {#if conflict}
      <p>Konflikt · Serverstand: <strong>{current}</strong></p>
    {/if}
    {#if message}<p>{message}</p>{/if}
  </div>
  {#if draft}
    <div class="cell-actions">
      {#if editable}
        <button type="button" aria-disabled={pending || session.status !== "live"} onclick={(event) => confirm(conflict, event.currentTarget)}>
          {conflict ? "Entwurf übernehmen" : "Speichern"}
        </button>
      {/if}
      <button type="button" class="secondary" disabled={pending} onclick={(event) => discard(event.currentTarget)}>
        {conflict ? "Serverstand übernehmen" : "Verwerfen"}
      </button>
    </div>
  {/if}
{:else}
  <span>{current}</span>
{/if}
