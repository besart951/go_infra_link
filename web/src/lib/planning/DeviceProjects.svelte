<script lang="ts">
  import type { EditorRow } from "$lib/editor/session.svelte";
  import type { PlanningSession } from "./session.svelte";
  let { session, row }: { session: PlanningSession; row: EditorRow } = $props();
  let target = $state("");
  let confirmRemoval = $state("");
  let links = $derived((session.data.deviceLinks ?? []).filter((item) => item.deviceId === row.id));
  let owned = $derived(session.workspace?.projects.filter((p) => p.role === "owner" && p.canWrite) ?? []);
  let choices = $derived(owned.filter((p) => !links.some((l) => l.projectId === p.id && l.direct)));
  let canManage = $derived(owned.some((p) => p.id === session.id));
  async function change(action: "device.link" | "device.unlink", project: string) {
    if (await session.change({ action, id: row.id, targetProjectId: project, expectedRevision: row.revision }, "device-links")) {
      target = "";
      confirmRemoval = "";
    }
  }
</script>
<details>
  <summary>Projektzuordnungen ({links.length})</summary>
  <ul aria-label={"Projekte von " + row.values.designation}>
    {#each links as link (link.projectId)}
      <li>{link.name} · {link.direct ? "Direkt verknüpft" : "Über die Anlage"}{link.direct && link.inherited ? " und über die Anlage" : ""}
        {#if canManage && link.direct && owned.some((p) => p.id === link.projectId)}
          {#if confirmRemoval === link.projectId}
            <button type="button" class="secondary" disabled={session.busy} onclick={() => change("device.unlink", link.projectId)}>Verknüpfung entfernen</button>
            <button type="button" class="secondary" onclick={() => confirmRemoval = ""}>Abbrechen</button>
          {:else}
            <button type="button" class="secondary" onclick={() => confirmRemoval = link.projectId}>Direkte Zuordnung lösen</button>
          {/if}
        {/if}
      </li>
    {/each}
  </ul>
  {#if canManage && choices.length}
    <form class="planning-form" onsubmit={(event) => { event.preventDefault(); void change("device.link", target); }}>
      <label>Projekt für dieses Feldgerät
        <select required bind:value={target}><option value="">Projekt wählen</option>
          {#each choices as project (project.id)}<option value={project.id}>{project.name}</option>{/each}
        </select>
      </label>
      <button type="submit" disabled={session.busy || !target}>Projekt zuweisen</button>
    </form>
  {/if}
</details>
