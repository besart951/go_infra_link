<script lang="ts">
  import {onMount} from "svelte";
  import {replaceState} from "$app/navigation";
  import {page} from "$app/state";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";import "$lib/workspace/workspace.css";import "$lib/planning/planning.css";
  import Network from "@lucide/svelte/icons/network";
  import WorkspaceShell from "$lib/workspace/WorkspaceShell.svelte";
  import {PlanningSession} from "$lib/planning/session.svelte";
  import Structure from "$lib/planning/Structure.svelte";import Devices from "$lib/planning/Devices.svelte";
  import Templates from "$lib/planning/Templates.svelte";import History from "$lib/planning/History.svelte";
  const tabs={structure:"Projektstruktur",catalog:"Kataloge",devices:"Gerätezuordnungen",templates:"Objektvorlagen",history:"Historie"};
  let tab=$state<keyof typeof tabs>("structure");
  let session=$state<PlanningSession>();
  let missing=$state(false);
  onMount(()=>{
    const query = new URLSearchParams(location.search);
    const project = query.get("project");
    const requestedTab = query.get("bereich");
    if (requestedTab && Object.hasOwn(tabs, requestedTab)) tab = requestedTab as keyof typeof tabs;
    if(!project){missing=true;return;}
    session=new PlanningSession(project);void session.load();
  });
</script>
<svelte:head><title>Projektplanung · InfraLink</title></svelte:head>
<div class="workspace planning">
  <WorkspaceShell area="planning" title={tabs[tab]} section={tab} workspace={session?.workspace} projectId={session?.project?.id} projectName={session?.project?.name}>
    <div class="infra-page-heading">
      <div>
        <h1><Network size={22} aria-hidden="true" />Projektplanung</h1>
        {#if session?.project}<p>{session.project.name}{session.canWrite ? "" : " · Schreibgeschützt"}</p>{/if}
      </div>
      {#if session?.project}
        <a class="secondary infra-action" href={"/auftraege?project=" + encodeURIComponent(session.id)}>Aufträge öffnen</a>
      {/if}
    </div>
    {#if missing}<p>Wählen Sie ein Projekt im Arbeitsbereich aus.</p>
    {:else if !session || session.phase === "loading"}<p role="status">Projektplanung wird geladen …</p>
    {:else if session.phase === "denied"}<p role="alert">Sie haben keinen Zugriff auf diese Projektplanung.</p>
    {:else if session.phase === "error"}<p role="alert">Die Projektplanung ist momentan nicht verfügbar.</p><button type="button" onclick={() => session?.load()}>Erneut laden</button>
    {:else}
      <nav class="infra-project-tabs" aria-label="Planungsbereiche">
        <a href={"/workspace?project=" + encodeURIComponent(session.id) + "#projekteditor"} data-sveltekit-reload>Feldgeräte & BACnet</a>
        {#each Object.entries(tabs) as [id, label] (id)}
          <button type="button" aria-current={tab === id ? "page" : undefined} onclick={() => {
            tab = id as keyof typeof tabs;
            if (session) session.message = "";
            const url = new URL(page.url);
            if (tab === "structure") url.searchParams.delete("bereich");
            else url.searchParams.set("bereich", tab);
            replaceState(url, page.state);
          }}>{label}</button>
        {/each}
      </nav>
      <p role="status" class="planning-status">{session.message}</p>
      {#if tab === "structure"}<Structure {session} />
      {:else if tab === "catalog"}<Structure {session} catalog />
      {:else if tab === "devices"}<Devices {session} />
      {:else if tab === "templates"}<Templates {session} />
      {:else}<History {session} />{/if}
    {/if}
  </WorkspaceShell>
</div>
