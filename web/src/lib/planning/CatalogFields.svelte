<script lang="ts">
  import AlarmRulesInput from "./AlarmRulesInput.svelte";
  import AlarmOverrides from "./AlarmOverrides.svelte";
  import { alarmTypes, type CatalogMetadata, type AlarmField } from "./catalog";
  import type { Entry, EntryKind } from "./session.svelte";
  let {
    kind,
    metadata = $bindable(),
    entries,
    invalidField,
  }: {
    kind: EntryKind;
    metadata: CatalogMetadata;
    entries: Entry[];
    invalidField: string;
  } = $props();
  function errorId(field: string) {
    return invalidField === field ? "catalog-error-" + field : undefined;
  }
  function limitText(input: HTMLInputElement, limit: number) {
    input.setCustomValidity(
      [...input.value].length > limit
        ? "Verwenden Sie höchstens " + limit + " Zeichen."
        : "",
    );
  }
  const messages: Record<string, string> = {
    referenceNumber:
      "Geben Sie eine freie Referenznummer von 0 bis 4 294 967 295 ein.",
    number: "Geben Sie eine freie Meldeklassennummer von 0 bis 4 194 303 ein.",
    fieldId: "Wählen Sie ein vorhandenes, noch freies Alarmfeld.",
    defaultValue: "Der Vorgabewert muss zum Datentyp passen.",
    unitId: "Wählen Sie eine vorhandene Einheit.",
    symbol: "Geben Sie ein Symbol mit höchstens 20 Zeichen ein.",
  };
  let fieldOptions = $derived(
    entries.filter((entry) => entry.kind === "alarm_field"),
  );
  let units = $derived(entries.filter((entry) => entry.kind === "unit"));
  let alarmType = $derived(
    entries.find(
      (entry) =>
        entry.id === metadata.alarmTypeId && entry.kind === "alarm_type",
    ),
  );
  function chooseType(id: string) {
    const type = entries.find((entry) => entry.id === id);
    metadata.alarmTypeId = id;
    metadata.overrides = [];
    metadata.useTypeFields = !!type?.metadata?.fields?.length;
    metadata.typeRevision = metadata.useTypeFields ? type?.revision : undefined;
  }
  function chooseMode(enabled: boolean) {
    metadata.useTypeFields = enabled;
    metadata.typeRevision = enabled ? alarmType?.revision : undefined;
    metadata.overrides = [];
    metadata.fields = [];
  }
  function selectField(field: AlarmField, id: string) {
    field.fieldId = id;
    if (kind === "alarm_type") {
      const entry = fieldOptions.find((entry) => entry.id === id);
      field.unitId = entry?.metadata?.defaultUnitId ?? "";
    }
  }
  function addField() {
    metadata.fields = [
      ...(metadata.fields ?? []),
      { fieldId: "", required: false, defaultValue: "", unitId: "" },
    ];
  }
  function move(index: number, direction: number) {
    const all = [...(metadata.fields ?? [])];
    const [field] = all.splice(index, 1);
    all.splice(index + direction, 0, field);
    metadata.fields = all;
  }
  function remove(index: number) {
    metadata.fields = metadata.fields?.filter((_, i) => i !== index);
  }
  function hint(field: AlarmField) {
    const type = fieldOptions.find((entry) => entry.id === field.fieldId)
      ?.metadata?.type;
    if (type === "boolean") return "true oder false";
    if (type === "state_map") return '{"1":"Ein","2":"Aus"}';
    return type === "json" ? "Gültiges JSON" : "";
  }
  const priorities = [
    ["normNotNormal", "Priorität bei Abweichung"],
    ["normError", "Priorität bei Störung"],
    ["normNormal", "Priorität bei Normalzustand"],
  ] as const;
  const descriptions = [
    ["eventCategory", "Ereigniskategorie"],
    ["internalDescription", "Interne Beschreibung"],
    ["meaning", "Bedeutung"],
  ] as const;
</script>

{#snippet feedback(field: string)}
  {#if invalidField === field}<p
      class="catalog-error"
      id={"catalog-error-" + field}
      role="alert"
    >
      {messages[field.split(".").at(-1) ?? ""] ?? "Prüfen Sie die Eingabe."}
    </p>{/if}
{/snippet}

{#if kind === "state_text"}
  <label for="catalog-referenceNumber">Referenznummer</label>
  <input
    id="catalog-referenceNumber"
    required
    type="number"
    min="0"
    max="4294967295"
    step="1"
    bind:value={metadata.referenceNumber}
    aria-invalid={invalidField === "referenceNumber"}
    aria-describedby={errorId("referenceNumber")}
  />
  {@render feedback("referenceNumber")}
  <fieldset>
    <legend>Zustände</legend>
    <div class="catalog-grid">
      {#each metadata.values ?? [] as value, i (value.position)}
        <label
          >Position {value.position}<input
            id={"catalog-values." + i}
            bind:value={value.text}
            oninput={(e) => limitText(e.currentTarget, 250)}
            aria-invalid={invalidField === "values." + i}
            aria-describedby={errorId("values." + i)}
          /></label
        >
        {@render feedback("values." + i)}
      {/each}
    </div>
  </fieldset>
{:else if kind === "unit"}
  <label for="catalog-symbol">Symbol</label><input
    id="catalog-symbol"
    required
    bind:value={metadata.symbol}
    oninput={(e) => limitText(e.currentTarget, 20)}
    aria-invalid={invalidField === "symbol"}
    aria-describedby={errorId("symbol")}
  />
  {@render feedback("symbol")}
{:else if kind === "notification_class"}
  <label for="catalog-number">Meldeklassennummer</label>
  <input
    id="catalog-number"
    required
    type="number"
    min="0"
    max="4194303"
    bind:value={metadata.number}
    aria-invalid={invalidField === "number"}
    aria-describedby={errorId("number")}
  />{@render feedback("number")}
  <div class="catalog-grid">
    {#each descriptions as [field, label] (field)}<label
        >{label}<input
          id={"catalog-" + field}
          required
          oninput={(e) => limitText(e.currentTarget, 250)}
          bind:value={metadata[field]}
          aria-invalid={invalidField === field}
          aria-describedby={errorId(field)}
        /></label
      >{@render feedback(field)}{/each}
    {#each priorities as [field, label] (field)}<label
        >{label}<input
          id={"catalog-" + field}
          required
          type="number"
          min="0"
          max="255"
          bind:value={metadata[field]}
          aria-invalid={invalidField === field}
          aria-describedby={errorId(field)}
        /></label
      >{@render feedback(field)}{/each}
  </div>
{:else if kind === "alarm_field"}
  <label for="catalog-type">Datentyp</label><select
    id="catalog-type"
    bind:value={metadata.type}
    required
    aria-invalid={invalidField === "type"}
    aria-describedby={errorId("type")}
  >
    {#each Object.entries(alarmTypes) as [id, label] (id)}<option value={id}
        >{label}</option
      >{/each}
  </select>{@render feedback("type")}
  <label for="catalog-defaultUnitId">Vorgabeeinheit</label><select
    id="catalog-defaultUnitId"
    bind:value={metadata.defaultUnitId}
  >
    <option value="">Ohne Einheit</option
    >{#each units as entry (entry.id)}<option value={entry.id}
        >{entry.name}</option
      >{/each}
  </select>{@render feedback("defaultUnitId")}
{:else if kind === "alarm_definition" || kind === "alarm_type"}
  {#if kind === "alarm_definition"}
    <label for="catalog-alarmTypeId">Alarmtyp</label><select
      id="catalog-alarmTypeId"
      value={metadata.alarmTypeId ?? ""}
      onchange={(event) => chooseType(event.currentTarget.value)}
      required
      aria-invalid={invalidField === "alarmTypeId"}
      aria-describedby={errorId("alarmTypeId")}
    >
      <option value="" disabled>Alarmtyp auswählen</option>
      {#each entries.filter((entry) => entry.kind === "alarm_type") as entry (entry.id)}<option
          value={entry.id}>{entry.name}</option
        >{/each}
    </select>{@render feedback("alarmTypeId")}
    {#if alarmType}
      <label class="catalog-check"
        ><input
          type="checkbox"
          checked={!!metadata.useTypeFields}
          onchange={(e) => chooseMode(e.currentTarget.checked)}
        /> Felder des Alarmtyps übernehmen</label
      >
    {/if}
  {/if}
  {#if kind === "alarm_definition" && metadata.useTypeFields}
    <AlarmOverrides
      bind:metadata
      fields={alarmType?.metadata?.fields ?? []}
      {entries}
      {invalidField}
    />
  {:else}
    <fieldset>
      <legend>Alarmfelder in Anzeigereihenfolge</legend>
      {#each metadata.fields ?? [] as field, i (field)}
        <fieldset class="catalog-field">
          <legend>Position {i + 1}</legend>
          <label for={"catalog-fields." + i + ".fieldId"}>Alarmfeld</label>
          <select
            id={"catalog-fields." + i + ".fieldId"}
            required
            value={field.fieldId}
            onchange={(e) => selectField(field, e.currentTarget.value)}
            aria-invalid={invalidField === "fields." + i + ".fieldId"}
            aria-describedby={errorId("fields." + i + ".fieldId")}
          >
            <option disabled value="">Alarmfeld auswählen</option>
            {#each fieldOptions as entry (entry.id)}
              <option
                value={entry.id}
                disabled={metadata.fields?.some(
                  (other, j) => i !== j && other.fieldId === entry.id,
                )}>{entry.name}</option
              >
            {/each}
          </select>{@render feedback("fields." + i + ".fieldId")}
          {#if kind === "alarm_type"}
            <label
              >Feldschlüssel<input
                required
                maxlength="100"
                bind:value={field.key}
              /></label
            >
            <label
              >Anzeigegruppe<input
                maxlength="100"
                bind:value={field.group}
              /></label
            >
            <label class="catalog-check"
              ><input
                type="checkbox"
                checked={field.editable !== false}
                onchange={(e) => (field.editable = e.currentTarget.checked)}
              /> Wert am BACnet-Objekt bearbeitbar</label
            >
          {/if}
          <label
            >Vorgabewert<input
              id={"catalog-fields." + i + ".defaultValue"}
              bind:value={field.defaultValue}
              placeholder={hint(field)}
              aria-invalid={invalidField === "fields." + i + ".defaultValue"}
              aria-describedby={errorId("fields." + i + ".defaultValue")}
            /></label
          >
          {@render feedback("fields." + i + ".defaultValue")}
          <label
            >Einheit<select
              id={"catalog-fields." + i + ".unitId"}
              bind:value={field.unitId}
              aria-invalid={invalidField === "fields." + i + ".unitId"}
              aria-describedby={errorId("fields." + i + ".unitId")}
            >
              <option value="">Ohne Einheit</option>
              {#each units as entry (entry.id)}<option value={entry.id}
                  >{entry.name} ({entry.metadata?.symbol})</option
                >{/each}
            </select></label
          >{@render feedback("fields." + i + ".unitId")}
          <label class="catalog-check"
            ><input type="checkbox" bind:checked={field.required} /> Pflichtfeld</label
          >
          <AlarmRulesInput
            id={"catalog-fields." + i + ".validation"}
            bind:value={field.validationJson}
            invalid={invalidField === "fields." + i + ".validation"}
          />
          <div class="planning-actions">
            <button
              class="secondary"
              type="button"
              disabled={i === 0}
              onclick={() => move(i, -1)}>Nach oben</button
            >
            <button
              class="secondary"
              type="button"
              disabled={i + 1 === metadata.fields?.length}
              onclick={() => move(i, 1)}>Nach unten</button
            >
            <button class="secondary" type="button" onclick={() => remove(i)}
              >Feld entfernen</button
            >
          </div>
        </fieldset>
      {/each}
      <button
        class="secondary"
        type="button"
        disabled={(metadata.fields?.length ?? 0) >= fieldOptions.length}
        onclick={addField}>Alarmfeld zuordnen</button
      >
      {#if !fieldOptions.length}<p>
          Erstellen Sie zuerst ein Alarmfeld im Katalog.
        </p>{/if}
    </fieldset>
  {/if}
{/if}

<style>
  fieldset {
    min-width: 0;
    margin: 0;
    border: 0;
    padding: 0;
  }
  legend {
    font-weight: 600;
    margin-block: 8px;
  }
  .catalog-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr));
    gap: 8px 16px;
  }
  .catalog-grid label,
  .catalog-field label {
    margin-top: 4px;
  }
  .catalog-field {
    border-top: 1px solid var(--border);
    padding-block: 8px 12px;
  }
  .catalog-check {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 40px;
  }
  .catalog-check input {
    width: 18px;
    height: 18px;
    min-height: 18px;
  }
  .catalog-error {
    color: var(--primary-text);
  }
</style>
