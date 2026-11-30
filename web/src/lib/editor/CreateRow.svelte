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
  let devices = $derived(session.displayed.filter((row) => row.kind === "device"));

  function clearError() {
    error = null;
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
    if (saving || !session.canWrite || session.locked) return;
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
    try {
      const id = session.add(kind, kind === "bacnet" ? parentId : "", {...values});
      if (id) {
        const firstField = columns[kind][0].field;
        if (kind === "bacnet" && !session.expanded.includes(parentId)) await session.toggleChildren(parentId);
        opened = false;
        resetFields();
        status = kind === "device" ? "Feldgerät als Entwurf hinzugefügt." : "BACnet-Objekt als Entwurf hinzugefügt.";
        await tick();
        document.getElementById("cell-" + id + "-" + firstField)?.focus();
      }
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
      <button type="submit" disabled={saving || session.locked}>{kind === "device" ? "Feldgerät als Entwurf hinzufügen" : "BACnet-Objekt als Entwurf hinzufügen"}</button>
    </form>
  {/if}
  <p role="status">{status}</p>
</div>


