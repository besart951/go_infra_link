<script lang="ts">
  import { tick } from "svelte";
  import { columns, objectTypes, validation, type Field, type Kind, type ProjectSession } from "./session.svelte";
  let { session }: { session: ProjectSession } = $props();
  let opened = $state(false);
  let kind = $state<Kind>("device");
  let values = $state<Partial<Record<Field, string>>>({});
  let parentId = $state("");
  let error = $state<{field:string;message:string} | null>(null);
  let status = $state("");
  let saving = $state(false);
  let operation: string | undefined;
  let devices = $derived(session.rows.filter((row) => row.kind === "device"));

  function clearError() {
    error = null;
    operation = undefined;
    status = "";
  }

  function resetFields() {
    values = kind === "bacnet" ? {softwareType: "AI"} : {};
    parentId = devices[0]?.id ?? "";
    clearError();
  }

  async function fail(field: string, message: string) {
    error = {field, message};
    await tick();
    document.getElementById("add-" + field)?.focus();
  }

  async function add(event: SubmitEvent) {
    event.preventDefault();
    if (saving || !session.canWrite || session.status !== "live") return;
    if (kind === "bacnet" && !devices.some((row) => row.id === parentId)) {
      await fail("parentId", "Wählen Sie ein Feldgerät aus.");
      return;
    }
    for (const {field} of columns[kind]) {
      const issue = validation(field, values[field] ?? "");
      if (issue) { await fail(field, issue); return; }
    }
    saving = true;
    error = null;
    status = "Wird gespeichert …";
    operation ??= crypto.randomUUID();
    try {
      const result = await session.create({kind, parentId: kind === "bacnet" ? parentId : "", values: {...values}, operationId: operation});
      if ("row" in result) {
        const firstField = columns[kind][0].field;
        opened = false;
        resetFields();
        status = kind === "device" ? "Feldgerät hinzugefügt." : "BACnet-Objekt hinzugefügt.";
        await tick();
        document.getElementById("cell-" + result.row.id + "-" + firstField)?.focus();
      } else {
        operation = undefined;
        status = "";
        saving = false;
        await fail(result.field, "Dieser Wert ist nicht zulässig oder bereits vergeben.");
      }
    } catch {
      status = "Speicherung unbestätigt. Sie können den Eintrag erneut speichern.";
    } finally {
      saving = false;
    }
  }
</script>

<div class="create-row">
  <button class="secondary" type="button" aria-expanded={opened} aria-controls={opened ? "create-row-form" : undefined} disabled={saving}
    onclick={async () => { opened = !opened; if (opened) { resetFields(); await tick(); document.getElementById("add-kind")?.focus(); } }}>
    {opened ? "Hinzufügen schliessen" : "Eintrag hinzufügen"}
  </button>
  {#if opened}
    <form id="create-row-form" class="workspace-panel" aria-label="Eintrag hinzufügen" method="post" onsubmit={add} novalidate>
      <label for="add-kind">Eintragstyp</label>
      <select id="add-kind" name="kind" value={kind} onchange={(event) => { kind = event.currentTarget.value === "bacnet" ? "bacnet" : "device"; resetFields(); }} disabled={saving}>
        <option value="device">Feldgerät</option>
        <option value="bacnet" disabled={devices.length === 0}>BACnet-Objekt</option>
      </select>
      {#if kind === "bacnet"}
        <label for="add-parentId">Zugehöriges Feldgerät</label>
        <select id="add-parentId" name="parentId" bind:value={parentId} onchange={clearError} disabled={saving}
          aria-invalid={error?.field === "parentId"} aria-describedby={error?.field === "parentId" ? "create-error-parent" : undefined}>
          {#each devices as device (device.id)}<option value={device.id}>{device.values.designation} · {device.values.name}</option>{/each}
        </select>
        {#if error?.field === "parentId"}<p id="create-error-parent">{error.message}</p>{/if}
      {/if}
      {#each columns[kind] as {field, label} (field)}
        <label for={"add-" + field}>{label}</label>
        {#if field === "softwareType"}
          <select id={"add-" + field} name={field} bind:value={values[field]} onchange={clearError} disabled={saving}>
            {#each objectTypes as type (type)}<option value={type}>{type}</option>{/each}
          </select>
        {:else}
          <input id={"add-" + field} type="text" name={field} inputmode={field === "softwareNumber" ? "numeric" : "text"}
            bind:value={values[field]} required autocomplete="off" disabled={saving} oninput={clearError}
            aria-invalid={error?.field === field} aria-describedby={error?.field === field ? "create-error-" + field : undefined}/>
        {/if}
        {#if error?.field === field}<p id={"create-error-" + field}>{error.message}</p>{/if}
      {/each}
      <button type="submit" disabled={saving || session.status !== "live"}>{kind === "device" ? "Feldgerät hinzufügen" : "BACnet-Objekt hinzufügen"}</button>
    </form>
  {/if}
  <p role="status">{status}</p>
</div>
