<script lang="ts">
  import {onMount} from "svelte";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";import "$lib/workspace/workspace.css";import "$lib/planning/planning.css";
  import {PlanningSession} from "$lib/planning/session.svelte";
  import Structure from "$lib/planning/Structure.svelte";import Devices from "$lib/planning/Devices.svelte";
  import Templates from "$lib/planning/Templates.svelte";import History from "$lib/planning/History.svelte";
  const tabs={structure:"Projektstruktur",catalog:"Katalog",devices:"Gerätezuordnungen",templates:"Vorlagen",history:"Verlauf"};
  let tab=$state<keyof typeof tabs>("structure");
  let session=$state<PlanningSession>();
  let missing=$state(false);
  onMount(()=>{
    const project=new URLSearchParams(location.search).get("project");
    if(!project){missing=true;return;}
    session=new PlanningSession(project);void session.load();
  });
</script>
<svelte:head><title>Projektplanung · InfraLink</title></svelte:head>
<div class="workspace planning"><header><div class="topbar"><span class="wordmark">InfraLink</span>
  <a href={session?"/workspace?project="+encodeURIComponent(session.id):"/workspace"} data-sveltekit-reload>Zum Arbeitsbereich</a></div></header>
  <main><h1>Projektplanung</h1>
    {#if missing}<p>Wählen Sie ein Projekt im Arbeitsbereich aus.</p>
    {:else if !session || session.phase==="loading"}<p role="status">Projektplanung wird geladen …</p>
    {:else if session.phase==="denied"}<p role="alert">Sie haben keinen Zugriff auf diese Projektplanung.</p>
    {:else if session.phase==="error"}<p role="alert">Die Projektplanung ist momentan nicht verfügbar.</p><button type="button" onclick={()=>session?.load()}>Erneut laden</button>
    {:else}
      <a class="planning-link" href={"/auftraege?project="+encodeURIComponent(session.id)}>Aufträge öffnen</a>
      <p class="planning-project">{session.project?.name}{session.canWrite?"":" · Schreibgeschützt"}</p>
      <nav class="planning-sections" aria-label="Planungsbereiche">
        {#each Object.entries(tabs) as [id,label] (id)}
          <button type="button" class="secondary" aria-current={tab===id?"page":undefined} onclick={()=>{tab=id as keyof typeof tabs; if(session)session.message="";}}>{label}</button>
        {/each}
      </nav>
      <p role="status" class="planning-status">{session.message}</p>
      {#if tab==="structure"}<Structure {session}/>
      {:else if tab==="catalog"}<Structure {session} catalog/>
      {:else if tab==="devices"}<Devices {session}/>
      {:else if tab==="templates"}<Templates {session}/>
      {:else}<History {session}/>{/if}
    {/if}
  </main>
</div>
