<script lang="ts">
  import { alarmIssue, effectiveFields } from "$lib/planning/catalog";
  import type { EditorRow } from "./model";
  import type { ProjectSession } from "./session.svelte";
  type Binding = {
    definitionId: string;
    revision: number;
    values: Record<string, string>;
    sources?: Record<string, string>;
    editedFields?: string[];
    resetFields?: string[];
  };
  const originNames: Record<string, string> = {
    default: "Vorgabe",
    user: "Manuell",
    import: "Import",
    legacy: "Bisher nicht erfasst",
  };
  let {
    row,
    session,
    fieldId,
    value,
    editable,
    inactive,
    error,
  }: {
    row: EditorRow;
    session: ProjectSession;
    fieldId: string;
    value: string;
    editable: boolean;
    inactive: boolean;
    error: string;
  } = $props();
  let binding = $derived.by((): Binding | null => {
    try {
      return value ? JSON.parse(value) : null;
    } catch {
      return null;
    }
  });
  let definitions = $derived(
    session.planning.catalog.filter(
      (entry) => entry.kind === "alarm_definition",
    ),
  );
  let definition = $derived(
    definitions.find((entry) => entry.id === binding?.definitionId),
  );
  let byId = $derived(
    new Map(session.planning.catalog.map((entry) => [entry.id, entry])),
  );
  let fields = $derived(definition ? effectiveFields(definition) : []);
  let stale = $derived(
    !!definition && definition.revision !== binding?.revision,
  );
  function choose(id: string, keep = false) {
    const next = definitions.find((entry) => entry.id === id);
    if (!next) {
      session.stage(row, "alarm", "");
      return;
    }
    const values = Object.fromEntries(
      effectiveFields(next).map((field) => [
        field.fieldId,
        keep && binding?.sources?.[field.fieldId] !== "default"
          ? (binding?.values[field.fieldId] ?? field.defaultValue)
          : field.defaultValue,
      ]),
    );
    const sources = Object.fromEntries(
      effectiveFields(next).map((field) => [
        field.fieldId,
        keep ? (binding?.sources?.[field.fieldId] ?? "default") : "default",
      ]),
    );
    session.stage(
      row,
      "alarm",
      JSON.stringify({
        definitionId: next.id,
        revision: next.revision,
        values,
        sources,
      }),
    );
  }
  function enter(id: string, text: string) {
    if (!binding || stale) return;
    session.stage(
      row,
      "alarm",
      JSON.stringify({
        ...binding,
        values: { ...binding.values, [id]: text },
        editedFields: [
          ...(binding.editedFields ?? []).filter((f) => f !== id),
          id,
        ],
        resetFields: binding.resetFields?.filter((f) => f !== id),
      }),
    );
  }
  function reset(id: string, value: string) {
    if (!binding || stale) return;
    session.stage(
      row,
      "alarm",
      JSON.stringify({
        ...binding,
        values: { ...binding.values, [id]: value },
        resetFields: [
          ...(binding.resetFields ?? []).filter((f) => f !== id),
          id,
        ],
        editedFields: binding.editedFields?.filter((f) => f !== id),
      }),
    );
  }
</script>

{#if editable}
  <label class="cell-label" for={fieldId}>Alarmdefinition</label>
  <select
    id={fieldId}
    data-editor-field="alarm"
    value={binding?.definitionId ?? ""}
    disabled={inactive}
    aria-invalid={!!error}
    aria-describedby={error ? fieldId + "-error" : undefined}
    onchange={(e) => choose(e.currentTarget.value)}
  >
    <option value="">Kein Alarm</option>
    {#if binding && !definition}<option value={binding.definitionId} disabled
        >Nicht verfügbar</option
      >{/if}
    {#each definitions as entry (entry.id)}<option value={entry.id}
        >{entry.name}</option
      >{/each}
  </select>
{:else}<span
    >{definition?.name ?? (binding ? "Nicht verfügbar" : "Kein Alarm")}</span
  >{/if}
{#if stale && editable}
  <p>Die Alarmdefinition hat sich geändert. Prüfen Sie die aktuellen Felder.</p>
  <button
    class="secondary"
    type="button"
    disabled={inactive}
    onclick={() => choose(definition!.id, true)}
    >Definition aktualisieren</button
  >
{/if}
{#each fields as assigned (assigned.fieldId)}
  {@const field = byId.get(assigned.fieldId)}
  {@const type = field?.metadata?.type ?? "string"}
  {@const unit = byId.get(assigned.unitId)}
  {@const id = fieldId + "-" + assigned.fieldId}
  {@const text = binding?.values[assigned.fieldId] ?? ""}
  {@const validation =
    alarmIssue(type, text, assigned.required) ||
    (error && session.error?.alarmFieldId === assigned.fieldId
      ? "Der Wert erfüllt die Prüfregeln dieses Alarmfeldes nicht."
      : "")}
  {@const writable = assigned.editable !== false && editable}
  {@const source = binding?.resetFields?.includes(assigned.fieldId)
    ? "default"
    : binding?.editedFields?.includes(assigned.fieldId)
      ? "user"
      : (binding?.sources?.[assigned.fieldId] ?? "legacy")}
  {#if assigned.group}<small>{assigned.group}</small>{/if}
  {#if writable}
    <label for={id}
      >{field?.name ?? "Alarmfeld"}{assigned.required
        ? " (Pflichtfeld)"
        : ""}{unit ? " · " + (unit.metadata?.symbol || unit.name) : ""}</label
    >
    {#if type === "boolean"}
      <select
        {id}
        value={text}
        required={assigned.required}
        disabled={inactive || stale}
        aria-invalid={!!validation}
        aria-describedby={validation ? id + "-error" : undefined}
        onchange={(e) => enter(assigned.fieldId, e.currentTarget.value)}
      >
        <option value="">Kein Wert</option><option value="true">Ja</option
        ><option value="false">Nein</option>
      </select>
    {:else}
      <input
        {id}
        type="text"
        value={text}
        required={assigned.required}
        readonly={inactive || stale}
        inputmode={type === "integer"
          ? "numeric"
          : ["duration", "number"].includes(type)
            ? "decimal"
            : "text"}
        aria-invalid={!!validation}
        aria-describedby={validation ? id + "-error" : undefined}
        oninput={(e) => enter(assigned.fieldId, e.currentTarget.value)}
      />
    {/if}
    {#if validation}<p id={id + "-error"}>{validation}</p>{/if}
  {:else}
    <span>
      · {field?.name ?? "Alarmfeld"}: {type === "boolean" && text
        ? text === "true"
          ? "Ja"
          : "Nein"
        : text || "Kein Wert"}
      {unit?.metadata?.symbol ?? ""}</span
    >
  {/if}
  <small>Herkunft: {originNames[source] ?? originNames.legacy}</small>
  {#if writable && source !== "default"}<button
      type="button"
      class="secondary"
      disabled={inactive || stale}
      onclick={() => reset(assigned.fieldId, assigned.defaultValue)}
      >Vorgabewert übernehmen</button
    >{/if}
{/each}
