<script lang="ts">
  import type { Entry } from "$lib/planning/session.svelte";
  import { gridKey } from "./grid-keys";
  let {
    id,
    types,
    definitions,
    typeId,
    definitionId,
    editable,
    disabled,
    error,
    choose,
  }: {
    id: string;
    types: Entry[];
    definitions: Entry[];
    typeId: string;
    definitionId: string;
    editable: boolean;
    disabled: boolean;
    error: string;
    choose: (id: string) => void;
  } = $props();
  let selectedType = $derived(types.find((entry) => entry.id === typeId));
  let selectedDefinition = $derived(
    definitions.find((entry) => entry.id === definitionId),
  );
  let choices = $derived(
    typeId
      ? definitions.filter((entry) => entry.metadata?.alarmTypeId === typeId)
      : definitions,
  );
</script>

{#if editable}
  <label class="cell-label" for={id + "-type"}>Alarmtyp</label>
  <select
    id={id + "-type"}
    value={typeId}
    {disabled}
    onchange={(event) => choose(event.currentTarget.value)}
  >
    <option value="">Kein Alarmtyp</option>
    {#if typeId && !selectedType}<option value={typeId} disabled
        >Typ nicht verfügbar</option
      >{/if}
    {#each types as entry (entry.id)}<option value={entry.id}
        >{entry.name}</option
      >{/each}
  </select>
  <label class="cell-label" for={id}>Alarmdefinition</label>
  <select
    {id}
    data-editor-field="alarm"
    value={definitionId}
    {disabled}
    aria-invalid={!!error}
    aria-describedby={error ? id + "-error" : undefined}
    onkeydown={(event) => {
      if (gridKey(event)) event.preventDefault();
    }}
    onchange={(event) => choose(event.currentTarget.value || typeId)}
  >
    <option value="">{typeId ? "Ohne Alarmdefinition" : "Kein Alarm"}</option>
    {#if definitionId && !selectedDefinition}<option
        value={definitionId}
        disabled>Definition nicht verfügbar</option
      >{/if}
    {#each choices as entry (entry.id)}<option value={entry.id}
        >{entry.name}</option
      >{/each}
  </select>
{:else}
  {#if selectedType}<span>Alarmtyp · {selectedType.name}</span>{/if}
  {#if selectedDefinition}<span
      >Alarmdefinition · {selectedDefinition.name}</span
    >
  {:else if !selectedType}<span
      >{typeId || definitionId ? "Nicht verfügbar" : "Kein Alarm"}</span
    >{/if}
{/if}
