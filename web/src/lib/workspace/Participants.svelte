<script lang="ts">
  import { onMount } from "svelte";
  import "$lib/organization/organization.css";
  import { Organization } from "$lib/organization/session.svelte";
  import ProjectAccess from "$lib/organization/ProjectAccess.svelte";
  import InvitationForm from "./InvitationForm.svelte";

  let {
    projectId,
    canInvite,
    refreshAccess,
  }: { projectId: string; canInvite: boolean; refreshAccess: () => Promise<void> } = $props();

  // The project is fixed for the lifetime of this view; the page remounts it on a change.
  // svelte-ignore state_referenced_locally
  const session = new Organization(projectId);
  onMount(() => {
    void session.load();
  });
</script>

<div class="organisation">
  {#if session.state === "loading"}<p role="status">Beteiligte werden geladen …</p>
  {:else if session.state === "error"}
    <p role="alert">Die Beteiligten konnten nicht geladen werden.</p>
    <button class="secondary" type="button" onclick={() => session.load()}>Erneut laden</button>
  {:else if session.data?.project}
    <p role="status" class="org-feedback">{session.message}</p>
    <ProjectAccess {session} project={session.data.project} />
  {/if}
  {#if canInvite}
    <div id="beteiligte"><InvitationForm {projectId} {refreshAccess} /></div>
  {/if}
</div>
