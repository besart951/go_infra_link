<script lang="ts">
  import { tick } from "svelte";
  import type { EditorRow } from "$lib/editor/session.svelte";
  import type { PlanningSession } from "./session.svelte";
  let { session, row }: { session: PlanningSession; row: EditorRow } = $props();
  let target = $state("");
  let confirmRemoval = $state("");
  let disclosure = $state<HTMLDetailsElement>();
  let summary = $state<HTMLElement>();
  let confirmation = $state<HTMLButtonElement>();

  async function askToRemove(project: string) {
    confirmRemoval = project;
    await tick();
    confirmation?.focus();
  }

  async function cancelRemoval(project: string) {
    confirmRemoval = "";
    await tick();
    document.getElementById(removeButtonId(project))?.focus();
  }

  function removeButtonId(project: string) {
    return "unlink-" + row.id + "-" + project;
  }
  let links = $derived((session.data.deviceLinks ?? []).filter((item) => item.deviceId === row.id));
  let owned = $derived(session.workspace?.projects.filter((p) => p.role === "owner" && p.canWrite) ?? []);
  let choices = $derived(owned.filter((p) => !links.some((l) => l.projectId === p.id && l.direct)));
  let canManage = $derived(owned.some((p) => p.id === session.id));
  async function change(action: "device.link" | "device.unlink", project: string) {
    const ownedFocus = disclosure?.contains(document.activeElement);
    if (await session.change({ action, id: row.id, targetProjectId: project, expectedRevision: row.revision }, "device-links")) {
      target = "";
      confirmRemoval = "";
      await tick();
      if (ownedFocus && (document.activeElement === document.body || disclosure?.contains(document.activeElement))) {
        const next = summary?.isConnected ? summary : document.getElementById("devices-title");
        next?.focus();
      }
    }
  }
</script>
<details bind:this={disclosure}>
  <summary bind:this={summary}>Projektzuordnungen ({links.length})</summary>
  <ul aria-label={"Projekte von " + row.values.designation}>
    {#each links as link (link.projectId)}
      <li>{link.name} · {link.direct ? "Direkt verknüpft" : "Über die Anlage"}{link.direct && link.inherited ? " und über die Anlage" : ""}
        {#if canManage && link.direct && owned.some((p) => p.id === link.projectId)}
          {#if confirmRemoval === link.projectId}
            <button type="button" class="secondary" disabled={session.busy} bind:this={confirmation} onclick={() => change("device.unlink", link.projectId)}>Verknüpfung entfernen</button>
            <button type="button" class="secondary" onclick={() => cancelRemoval(link.projectId)}>Abbrechen</button>
          {:else}
            <button type="button" class="secondary" id={removeButtonId(link.projectId)} onclick={() => askToRemove(link.projectId)}>Direkte Zuordnung lösen</button>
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
