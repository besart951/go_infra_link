<script lang="ts">
  import { onMount } from "svelte";
  import BookOpen from "@lucide/svelte/icons/book-open";
  import BellRing from "@lucide/svelte/icons/bell-ring";
  import WorkspaceShell from "$lib/workspace/WorkspaceShell.svelte";
  import CatalogPage from "./CatalogPage.svelte";
  import { catalogAreas } from "./kinds";
  import { CatalogSession } from "./session.svelte";

  let { area }: { area: keyof typeof catalogAreas } = $props();
  const session = new CatalogSession();
  let config = $derived(catalogAreas[area]);
  let tenant = $derived(
    session.workspace?.tenants.find((entry) => entry.id === session.workspace?.tenantId),
  );
  onMount(() => {
    void session.load();
  });
</script>

<svelte:head><title>{config.title} · InfraLink</title></svelte:head>
<div class="workspace planning">
  <WorkspaceShell {area} title={config.title} workspace={session.workspace}>
    <div class="infra-page-heading">
      <div>
        <h1>
          {#if area === "alarms"}<BellRing size={22} aria-hidden="true" />{:else}<BookOpen size={22} aria-hidden="true" />{/if}{config.title}
        </h1>
        {#if tenant}<p>{tenant.name}</p>{/if}
      </div>
    </div>
    {#if session.phase === "loading"}<p role="status">Stammdaten werden geladen …</p>
    {:else if session.phase === "signed-out"}<p>Melden Sie sich an, um die Stammdaten zu öffnen.</p><a href="/workspace">Zur Anmeldung</a>
    {:else if session.phase === "choose"}<p>Wählen Sie zuerst Ihren Mandanten aus.</p><a href="/workspace">Zum Arbeitsbereich</a>
    {:else if session.phase === "denied"}<p role="alert">Sie haben keinen Zugriff auf diese Stammdaten.</p><a href="/workspace">Zum Arbeitsbereich</a>
    {:else if session.phase === "error"}<p role="alert">Die Stammdaten konnten nicht geladen werden.</p>
      <button class="secondary" type="button" onclick={() => session.load()}>Erneut laden</button>
    {:else}
      <CatalogPage {session} area={config} />
    {/if}
  </WorkspaceShell>
</div>
