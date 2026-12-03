<script lang="ts">
  import { onMount } from "svelte";
  import { Organization } from "$lib/organization/session.svelte";

  let { projectId }: { projectId: string } = $props();
  // svelte-ignore state_referenced_locally
  const session = new Organization(projectId);
  let phaseId = $state("");
  let project = $derived(session.data?.project);
  let current = $derived(session.data?.phases.find((phase) => phase.id === project?.phaseId));

  onMount(() => {
    void session.load().then(() => (phaseId = session.data?.project?.phaseId ?? ""));
  });

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (!project?.canManage || !phaseId) return;
    await session.submit({ action: "project.phase", phaseId }, "Projektphase gespeichert.");
  }
</script>

<section class="planning-panel" aria-labelledby="settings-phase">
  <h2 id="settings-phase">Projektphase</h2>
  {#if session.state === "loading"}<p role="status">Projektphase wird geladen …</p>
  {:else if !project}<p>Die Projektphase ist nicht verfügbar.</p>
  {:else if project.canManage && session.data?.phases.length}
    <form class="planning-form" method="post" aria-label="Projektphase ändern" onsubmit={save}>
      <label for="settings-phase-select">Aktive Projektphase</label>
      <select id="settings-phase-select" required bind:value={phaseId}>
        <option disabled value="">Projektphase wählen</option>
        {#each session.data.phases as phase (phase.id)}<option value={phase.id}>{phase.name}</option>{/each}
      </select>
      <div class="planning-actions"><button type="submit" disabled={session.busy || !phaseId || phaseId === project.phaseId}>Phase speichern</button></div>
    </form>
  {:else}
    <p>{current?.name ?? "Keine Projektphase zugeordnet"}</p>
    {#if project.canManage}<p>Projektphasen legen Sie unter «Firmenrollen &amp; Phasen» an.</p>{/if}
  {/if}
  <p role="status" class="planning-status">{session.error || session.message}</p>
</section>
