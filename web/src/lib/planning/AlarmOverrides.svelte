<script lang="ts">
  import AlarmRulesInput from "./AlarmRulesInput.svelte";
  import type { AlarmField, AlarmOverride, CatalogMetadata } from "./catalog";
  import type { Entry } from "./session.svelte";
  let {
    metadata = $bindable(),
    fields,
    entries,
    invalidField,
  }: {
    metadata: CatalogMetadata;
    fields: AlarmField[];
    entries: Entry[];
    invalidField: string;
  } = $props();
  const names = $derived(
    new Map(entries.map((entry) => [entry.id, entry.name])),
  );
  type Property = "required" | "defaultValue" | "unitId" | "validationJson";
  function apply(id: string, property: Property, value: unknown) {
    const changes = [...(metadata.overrides ?? [])];
    const index = changes.findIndex((change) => change.fieldId === id);
    const item: AlarmOverride = {
      ...(changes[index] ?? { fieldId: id }),
      [property]: value,
    };
    if (value === undefined) delete item[property];
    if (index >= 0) changes.splice(index, 1);
    if (Object.keys(item).length > 1) changes.push(item);
    metadata.overrides = changes;
  }
</script>

<fieldset>
  <legend>Abweichungen vom Alarmtyp</legend>
  {#each fields as field, i (field.fieldId)}
    {@const override = metadata.overrides?.find(
      (entry) => entry.fieldId === field.fieldId,
    )}
    <fieldset class="override">
      <legend>{i + 1}. {names.get(field.fieldId) ?? field.key}</legend>
      <label
        >Pflichtfeld<select
          value={override?.required === undefined
            ? ""
            : String(override.required)}
          onchange={(e) =>
            apply(
              field.fieldId,
              "required",
              e.currentTarget.value === ""
                ? undefined
                : e.currentTarget.value === "true",
            )}
        >
          <option value=""
            >Vom Typ übernehmen ({field.required ? "Ja" : "Nein"})</option
          ><option value="true">Ja</option><option value="false">Nein</option>
        </select></label
      >
      <label class="check"
        ><input
          type="checkbox"
          checked={override?.defaultValue !== undefined}
          onchange={(e) =>
            apply(
              field.fieldId,
              "defaultValue",
              e.currentTarget.checked ? field.defaultValue : undefined,
            )}
        /> Vorgabewert überschreiben</label
      >
      {#if override?.defaultValue !== undefined}<label
          >Abweichender Vorgabewert<input
            value={override.defaultValue}
            oninput={(e) =>
              apply(field.fieldId, "defaultValue", e.currentTarget.value)}
          /></label
        >
      {:else}<p>Vorgabewert: {field.defaultValue || "Kein Wert"}</p>{/if}
      <label
        >Einheit<select
          value={override?.unitId ?? "inherit"}
          onchange={(e) =>
            apply(
              field.fieldId,
              "unitId",
              e.currentTarget.value === "inherit"
                ? undefined
                : e.currentTarget.value,
            )}
        >
          <option value="inherit"
            >Vom Typ übernehmen ({names.get(field.unitId) ??
              "Ohne Einheit"})</option
          ><option value="">Ohne Einheit</option>
          {#each entries.filter((item) => item.kind === "unit") as unit (unit.id)}<option
              value={unit.id}>{unit.name}</option
            >{/each}
        </select></label
      >
      <label class="check"
        ><input
          type="checkbox"
          checked={!!override?.validationJson}
          onchange={(e) =>
            apply(
              field.fieldId,
              "validationJson",
              e.currentTarget.checked ? field.validationJson ?? "{}" : undefined,
            )}
        /> Prüfregeln überschreiben</label
      >
      {#if override?.validationJson}
        <AlarmRulesInput
          id={"override-rules-" + field.fieldId}
          bind:value={
            () => override?.validationJson,
            (value) => apply(field.fieldId, "validationJson", value ?? "{}")
          }
          invalid={invalidField === "fields." + i + ".validation" || invalidField === "overrides." + (metadata.overrides?.indexOf(override) ?? -1) + ".validation"}
        />
      {/if}
    </fieldset>
  {:else}<p>Dem Alarmtyp sind keine Felder zugeordnet.</p>{/each}
</fieldset>

<style>
  fieldset {
    min-width: 0;
    border: 0;
    margin: 0;
    padding: 0;
  }
  legend {
    font-weight: 600;
  }
  .override {
    border-top: 1px solid var(--border);
    padding-block: 0.7rem;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    min-height: 40px;
  }
  .check input {
    width: 18px;
    height: 18px;
    min-height: 18px;
  }
  p {
    font-size: 0.82rem;
    color: var(--muted);
  }
</style>
