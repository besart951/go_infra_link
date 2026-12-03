<script lang="ts">
  import type { PlanningSession } from "$lib/planning/session.svelte";
  import { projectHref } from "$lib/workspace/navigation";

  let { session }: { session: PlanningSession } = $props();
  // svelte-ignore state_referenced_locally
  let name = $state(session.data.project?.name ?? "");
  let confirmation = $state("");
  let project = $derived(session.data.project);

  async function rename(event: SubmitEvent) {
    event.preventDefault();
    if (!project) return;
    await session.change({ action: "project.rename", name: name.trim(), expectedRevision: project.revision });
  }

  async function remove(event: SubmitEvent) {
    event.preventDefault();
    if (!project || confirmation !== project.name) return;
    if (await session.change({ action: "project.delete", expectedRevision: project.revision }))
      window.location.assign("/workspace?ansicht=projekte");
  }
</script>

{#if project}
  <section class="planning-panel" aria-labelledby="settings-name">
    <h2 id="settings-name">Projektname</h2>
    {#if project.canManage}
      <form class="planning-form" method="post" aria-label="Projekt umbenennen" onsubmit={rename}>
        <label for="settings-project-name">Name</label>
        <input id="settings-project-name" required maxlength="160" bind:value={name} />
        <div class="planning-actions"><button type="submit" disabled={session.busy || name.trim() === project.name}>Umbenennen</button></div>
      </form>
    {:else}<p>{project.name}</p><p>Den Namen ändern Projektverantwortliche und Firmenadministratoren.</p>{/if}
  </section>
  <section class="planning-panel" aria-labelledby="settings-phase">
    <h2 id="settings-phase">Projektphase</h2>
    <p>Die aktive Phase und die Phasenrechte verwalten Sie im Reiter <a href={projectHref(session.id, "participants")} data-sveltekit-reload>Beteiligte</a>.</p>
  </section>
  {#if project.canManage}
    <section class="planning-panel" aria-labelledby="settings-delete">
      <h2 id="settings-delete">Projekt löschen</h2>
      <p>Das Projekt verschwindet für alle Beteiligten. Gemeinsame Anlagen und Feldgeräte anderer Projekte bleiben erhalten.</p>
      <form class="planning-form" method="post" aria-label="Projekt löschen" onsubmit={remove}>
        <label for="settings-confirm">Geben Sie zur Bestätigung «{project.name}» ein</label>
        <input id="settings-confirm" autocomplete="off" bind:value={confirmation} />
        <div class="planning-actions"><button type="submit" disabled={session.busy || confirmation !== project.name}>Projekt endgültig löschen</button></div>
      </form>
    </section>
  {/if}
{/if}
