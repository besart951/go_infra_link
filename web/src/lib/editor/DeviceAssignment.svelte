<script lang="ts">
  import { onMount } from "svelte";
  import DeviceProjects from "$lib/planning/DeviceProjects.svelte";
  import { PlanningSession } from "$lib/planning/session.svelte";
  import Sheet from "$lib/workspace/Sheet.svelte";
  import type { EditorRow } from "./model";

  let {
    projectId,
    row,
    title,
    close,
    changed,
  }: { projectId: string; row: EditorRow; title: string; close: () => void; changed: () => Promise<void> } =
    $props();

  // svelte-ignore state_referenced_locally
  const planning = new PlanningSession(projectId);
  let systemId = $state("");
  let alarmId = $state("");
  let revision = $state(0);
  let ready = $state(false);

  function read() {
    const assignment = planning.data.assignments.find((item) => item.deviceId === row.id);
    systemId = assignment?.systemId ?? "";
    alarmId = assignment?.alarmId ?? "";
    revision = assignment?.revision ?? 0;
  }

  onMount(() => {
    void planning.load().then(() => {
      read();
      ready = true;
    });
  });

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    const result = await planning.change({
      action: "device.assign",
      id: row.id,
      parentId: systemId,
      alarmId,
      expectedRevision: revision,
    });
    read();
    if (result) {
      await changed();
      close();
    }
  }
</script>

<Sheet {title} busy={planning.busy} {close}>
  {#if planning.phase === "loading" || !ready}<p role="status">Zuordnung wird geladen …</p>
  {:else if planning.phase !== "ready"}<p role="alert">Die Zuordnung ist nicht verfügbar.</p>
  {:else}
    <form class="planning-form" method="post" aria-label="Gerät zuordnen" onsubmit={submit}>
      <label for="device-system">SPS-System</label>
      <select id="device-system" name="system" bind:value={systemId} disabled={!planning.canWrite || planning.busy}>
        <option value="">Keines</option>
        {#each planning.data.nodes.filter((item) => item.kind === "system") as item (item.id)}<option value={item.id}>{item.name}</option>{/each}
      </select>
      <label for="device-alarm">Alarmdefinition</label>
      <select id="device-alarm" name="alarm" bind:value={alarmId} disabled={!planning.canWrite || planning.busy}>
        <option value="">Keine</option>
        {#each planning.data.catalog.filter((item) => item.kind === "alarm_definition") as item (item.id)}<option value={item.id}>{item.name}</option>{/each}
      </select>
      <p role="status" class="planning-status">{planning.message}</p>
      {#if planning.canWrite}
        <div class="planning-actions">
          <button type="submit" disabled={planning.busy}>Zuordnung speichern</button>
          <button class="secondary" type="button" disabled={planning.busy} onclick={close}>Abbrechen</button>
        </div>
      {/if}
    </form>
    {@const current = planning.rows.find((item) => item.id === row.id)}
    {#if current}<DeviceProjects session={planning} row={current} />{/if}
  {/if}
</Sheet>
