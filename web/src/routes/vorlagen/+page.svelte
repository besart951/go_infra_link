<script lang="ts">
  import { onMount } from "svelte";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";
  import "$lib/workspace/workspace.css";
  import "$lib/planning/planning.css";
  import Copy from "@lucide/svelte/icons/copy";
  import WorkspaceShell from "$lib/workspace/WorkspaceShell.svelte";
  import ObjectDataPage from "$lib/templates/ObjectDataPage.svelte";
  import { TemplatesSession } from "$lib/templates/session.svelte";

  const session = new TemplatesSession();
  let tenant = $derived(session.workspace?.tenants.find((entry) => entry.id === session.workspace?.tenantId));
  onMount(() => {
    void session.load();
  });
</script>

<svelte:head><title>Objektdaten · InfraLink</title></svelte:head>
<div class="workspace planning">
  <WorkspaceShell area="templates" title="Objektdaten" workspace={session.workspace}>
    <div class="infra-page-heading">
      <div>
        <h1><Copy size={22} aria-hidden="true" />Objektdaten</h1>
        {#if tenant}<p>{tenant.name}</p>{/if}
      </div>
    </div>
    {#if session.phase === "loading"}<p role="status">Objektdaten werden geladen …</p>
    {:else if session.phase === "signed-out"}<p>Melden Sie sich an, um die Objektdaten zu öffnen.</p><a href="/workspace">Zur Anmeldung</a>
    {:else if session.phase === "choose"}<p>Wählen Sie zuerst Ihren Mandanten aus.</p><a href="/workspace">Zum Arbeitsbereich</a>
    {:else if session.phase === "denied"}<p role="alert">Sie haben keinen Zugriff auf diese Objektdaten.</p><a href="/workspace">Zum Arbeitsbereich</a>
    {:else if session.phase === "error"}<p role="alert">Die Objektdaten konnten nicht geladen werden.</p>
      <button class="secondary" type="button" onclick={() => session.load()}>Erneut laden</button>
    {:else}
      <ObjectDataPage {session} />
    {/if}
  </WorkspaceShell>
</div>
