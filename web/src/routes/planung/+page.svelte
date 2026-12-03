<script lang="ts">
  import {onMount} from "svelte";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";import "$lib/workspace/workspace.css";import "$lib/planning/planning.css";
  import BookOpen from "@lucide/svelte/icons/book-open";
  import WorkspaceShell from "$lib/workspace/WorkspaceShell.svelte";
  import {PlanningSession} from "$lib/planning/session.svelte";
  import Structure from "$lib/planning/Structure.svelte";import Devices from "$lib/planning/Devices.svelte";
  import Templates from "$lib/planning/Templates.svelte";import History from "$lib/planning/History.svelte";
  import ProjectHeader from "$lib/workspace/ProjectHeader.svelte";
  import {planningArea, planningAreas, projectSections, type PlanningArea} from "$lib/workspace/navigation";
  let tab=$state<PlanningArea>("structure");
  let title=$derived(tab==="catalog"?"Kataloge & Alarme":projectSections[planningAreas[tab]]);
  let session=$state<PlanningSession>();
  let missing=$state(false);
  onMount(()=>{
    const query = new URLSearchParams(location.search);
    const project = query.get("project");
    tab = planningArea(query.get("bereich"));
    if(!project){missing=true;return;}
    session=new PlanningSession(project);void session.load();
  });
</script>
<svelte:head><title>{title} · InfraLink</title></svelte:head>
<div class="workspace planning">
  <WorkspaceShell area="planning" {title} section={tab} workspace={session?.workspace} projectId={session?.project?.id} projectName={session?.project?.name}>
    {#if tab === "catalog"}
      <div class="infra-page-heading">
        <div>
          <h1><BookOpen size={22} aria-hidden="true" />Kataloge &amp; Alarme</h1>
          {#if session?.workspace}<p>{session.workspace.tenants.find((entry) => entry.id === session?.workspace?.tenantId)?.name ?? ""}</p>{/if}
        </div>
      </div>
    {:else if session?.project}
      <ProjectHeader projectId={session.id} name={session.project.name} readOnly={!session.canWrite} active={planningAreas[tab]} />
    {:else}
      <div class="infra-page-heading"><h1>{title}</h1></div>
    {/if}
    {#if missing}<p>Wählen Sie ein Projekt im Arbeitsbereich aus.</p>
    {:else if !session || session.phase === "loading"}<p role="status">Projektplanung wird geladen …</p>
    {:else if session.phase === "denied"}<p role="alert">Sie haben keinen Zugriff auf diese Projektplanung.</p>
    {:else if session.phase === "error"}<p role="alert">Die Projektplanung ist momentan nicht verfügbar.</p><button type="button" onclick={() => session?.load()}>Erneut laden</button>
    {:else}
      <p role="status" class="planning-status">{session.message}</p>
      {#if tab === "structure"}<Structure {session} />
      {:else if tab === "catalog"}<Structure {session} catalog />
      {:else if tab === "devices"}<Devices {session} />
      {:else if tab === "templates"}<Templates {session} />
      {:else}<History {session} />{/if}
    {/if}
  </WorkspaceShell>
</div>
