<script lang="ts">
  import type { Entry, Facility, NodeKind, StructureDetails } from "./session.svelte";
  import { invalidMessage } from "$lib/validation";

  let {
    kind, details = $bindable(), address = $bindable(), systemType = $bindable(), catalog, nodes,
    parent, id, busy, invalidField, invalidReason = "",
  }: {
    kind: NodeKind;
    details: StructureDetails;
    address: string;
    systemType: string;
    catalog: Entry[];
    nodes: Facility[];
    parent: string;
    id?: string;
    busy: boolean;
    invalidField: string;
    invalidReason?: string;
  } = $props();

  const types = $derived(catalog.filter((entry) => entry.kind === "system_type"));
  const selectedType = $derived(types.find((entry) => entry.id === systemType));
  const siblings = $derived(nodes.filter((node) => node.parentId === parent && node.kind === kind && node.id !== id));
  const cabinet = $derived(nodes.find((node) => node.id === parent));
  const building = $derived(nodes.find((node) => node.id === cabinet?.parentId));
  const usedNumbers = $derived(new Set(siblings.filter((sibling) => kind !== "system" || sibling.systemTypeId === systemType).map((sibling) => sibling.details?.number)));
  const usedGA = $derived(new Set(siblings.map((sibling) => sibling.details?.gaDevice)));
  const nextNumber = $derived.by(() => {
    const min = selectedType?.numberMin ?? 1;
    const max = selectedType?.numberMax ?? 99_999_999_999;
    return firstNumber(min, max);
  });
  const nextGA = $derived.by(() => {
    for (let i = 0; i < 26 ** 3; i++) {
      const value = String.fromCharCode(65 + i % 26, 65 + Math.floor(i / 26) % 26, 65 + Math.floor(i / 676));
      if (!usedGA.has(value)) return value;
    }
    return "";
  });
  const deviceName = $derived([
    building?.details?.code,
    cabinet?.details?.number,
    details.gaDevice?.trim().toUpperCase() || nextGA,
  ].filter(Boolean).join("_"));

  // Advice while typing, before the server confirms: taken values, formats and ranges.
  const advice = $derived.by((): Record<string, string> => {
    const out: Record<string, string> = {};
    const number = details.number?.trim();
    if (kind === "building" && details.code) {
      const code = details.code.trim().toUpperCase();
      if (!/^[A-Z0-9]{4}$/.test(code)) out.code = "Der IWS-Code hat genau vier Buchstaben oder Ziffern.";
      else if (nodes.some((node) => node.kind === "building" && node.id !== id && node.details?.code === code && node.details?.buildingGroup === details.buildingGroup))
        out.code = `Der IWS-Code ${code}-${details.buildingGroup} ist bereits vergeben.`;
    }
    if (kind === "cabinet" && number && usedNumbers.has(number)) out.number = `Die Nummer ${number} ist in diesem Gebäude bereits vergeben.`;
    if (kind === "controller") {
      const ga = details.gaDevice?.trim().toUpperCase();
      if (ga && !/^[A-Z]{3}$/.test(ga)) out.gaDevice = "Das GA-Gerät hat genau drei Buchstaben, z. B. AAA.";
      else if (ga && usedGA.has(ga)) out.gaDevice = `Das GA-Gerät ${ga} ist in diesem Schaltschrank bereits vergeben.`;
      const ip = address.trim();
      if (ip && nodes.some((node) => node.kind === "controller" && node.id !== id && "address" in node && node.address === ip && (node.details?.vlan ?? "") === (details.vlan ?? "")))
        out.address = `Die IP-Adresse ${ip} ist im selben VLAN bereits vergeben.`;
    }
    if (kind === "system" && number && selectedType) {
      const value = Number(number);
      if (!Number.isInteger(value) || value < selectedType.numberMin || value > selectedType.numberMax)
        out.number = `Die Nummer liegt ausserhalb des Bereichs ${selectedType.numberMin}–${selectedType.numberMax}.`;
      else if (usedNumbers.has(String(value))) out.number = `Die Systemnummer ${value} ist für diesen Anlagentyp bereits vergeben.`;
    }
    return out;
  });
  const problem = (field: string) =>
    invalidField === field ? advice[field] ?? invalidMessage(invalidReason, errors[field]) : advice[field];

  function firstNumber(min: number, max: number) {
    for (let value = min; value <= max; value++) {
      if (!usedNumbers.has(String(value))) return String(value);
    }
    return "";
  }

  const errors: Record<string, string> = {
    code: "Verwenden Sie einen freien, vierstelligen IWS-Code mit Buchstaben oder Ziffern.",
    buildingGroup: "Geben Sie eine ganze Gebäudegruppe ab 1 ein.",
    number: "Verwenden Sie eine freie Nummer im angegebenen Bereich.",
    gaDevice: "Verwenden Sie einen freien Code aus drei Buchstaben.",
    address: "Geben Sie eine gültige IPv4-Adresse ein.",
    subnet: "Geben Sie eine Netzmaske (255.255.255.0) oder Präfixlänge (24) ein.",
    gateway: "Geben Sie eine gültige IPv4-Adresse ein.",
    vlan: "Geben Sie eine VLAN-ID von 1 bis 4094 ein.",
    systemTypeId: "Wählen Sie einen verfügbaren Anlagentyp.",
    description: "Prüfen Sie die Beschreibung.",
    location: "Prüfen Sie den Standort.",
    documentName: "Prüfen Sie den Dokumentnamen.",
  };
</script>

{#snippet label(field: string, text: string)}
  <label for={"structure-" + field}>{text}</label>
{/snippet}

{#snippet error(field: string)}
  {#if problem(field)}
    <p class="structure-field-error" id={"structure-error-" + field}>{problem(field)}</p>
  {/if}
{/snippet}

{#snippet text(
  field: "code" | "number" | "gaDevice" | "description" | "location" | "subnet" | "gateway" | "vlan" | "documentName",
  title: string,
  maxlength: number,
  placeholder = "",
  required = false,
  pattern?: string,
)}
  {@render label(field, title)}
  <input id={"structure-" + field} name={field} bind:value={details[field]} {maxlength}
    {placeholder} {required} {pattern} disabled={busy} aria-invalid={!!problem(field) || undefined}
    aria-describedby={problem(field) ? "structure-error-" + field : undefined} />
  {@render error(field)}
{/snippet}

{#if kind === "building"}
  {@render text("code", "IWS-Code", 4, "SONN", true, "[A-Za-z0-9]{4}")}
  {@render label("buildingGroup", "Gebäudegruppe")}
  <input id="structure-buildingGroup" name="buildingGroup" type="number" min="1" max="2147483647"
    bind:value={details.buildingGroup} required disabled={busy}
    aria-invalid={!!problem("buildingGroup") || undefined} aria-describedby={problem("buildingGroup") ? "structure-error-buildingGroup" : undefined} />
  {@render error("buildingGroup")}
  {@render text("description", "Beschreibung (optional)", 250)}
{:else if kind === "cabinet"}
  {@render text("number", "Schaltschranknummer", 11, nextNumber)}
  <p class="structure-field-hint">Leer lassen, um eine freie Nummer zu übernehmen.</p>
{:else if kind === "controller"}
  {@render text("gaDevice", "GA-Gerät", 3, nextGA, false, "[A-Za-z]{3}")}
  <p class="structure-field-hint">Leer lassen, um einen freien GA-Code zu übernehmen.</p>
  <span class="structure-field-hint">Gerätename <output>{deviceName}</output></span>
  {@render text("description", "Beschreibung (optional)", 250)}
  {@render text("location", "Standort (optional)", 250)}
  <fieldset>
    <legend>Netzwerk</legend>
    {@render label("address", "IP-Adresse (optional)")}
    <input id="structure-address" name="address" bind:value={address} disabled={busy}
      aria-invalid={!!problem("address") || undefined} aria-describedby={problem("address") ? "structure-error-address" : undefined} />
    {@render error("address")}
    {@render text("subnet", "Subnetzmaske (optional)", 15)}
    {@render text("gateway", "Gateway (optional)", 15)}
    {@render text("vlan", "VLAN (optional)", 4, "", false, "[0-9]{1,4}")}
  </fieldset>
{:else}
  {@render label("systemTypeId", "Anlagentyp")}
  <select id="structure-systemTypeId" name="systemTypeId" bind:value={systemType} disabled={busy}
    required aria-invalid={!!problem("systemTypeId") || undefined} aria-describedby={problem("systemTypeId") ? "structure-error-systemTypeId" : undefined}>
    <option value="">Bitte auswählen</option>
    {#each types as entry (entry.id)}
      <option value={entry.id}>{entry.name} · {entry.numberMin}–{entry.numberMax}</option>
    {/each}
  </select>
  {@render error("systemTypeId")}
  {#if !types.length}<p class="structure-field-hint">Anlagentypen werden in den Katalogen angelegt.</p>{/if}
  {@render text("number", "Systemnummer", 10, selectedType ? nextNumber : "", false, "[0-9]{1,10}")}
  {#if selectedType}<p class="structure-field-hint">Bereich {selectedType.numberMin}–{selectedType.numberMax}. Leer lassen, um eine freie Nummer zu übernehmen.</p>{/if}
  {@render text("documentName", "Dokumentname (optional)", 250)}
{/if}

<style>
  fieldset {
    display: grid;
    gap: 0.5rem;
    border: 1px solid var(--border);
    border-radius: 0.5rem;
    padding: 0.75rem;
    min-width: 0;
  }
  .structure-field-hint, .structure-field-error { margin: 0; font-size: 0.875rem; }
  .structure-field-hint { color: var(--muted); }
  .structure-field-error { color: var(--danger, #9a2828); }
  output { margin-inline-start: 0.5rem; font-family: monospace; color: var(--foreground); }
</style>
