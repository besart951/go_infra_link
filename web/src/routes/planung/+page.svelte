<script lang="ts">
  import {onMount} from "svelte";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";import "$lib/workspace/workspace.css";import "$lib/planning/planning.css";
  import WorkspaceShell from "$lib/workspace/WorkspaceShell.svelte";
  import {PlanningSession} from "$lib/planning/session.svelte";
  import Structure from "$lib/planning/Structure.svelte";
  import Templates from "$lib/planning/Templates.svelte";import History from "$lib/planning/History.svelte";
  import ProjectHeader from "$lib/workspace/ProjectHeader.svelte";
  import {projectChanged} from "$lib/workspace/presence";
  import ProjectSettings from "$lib/projects/ProjectSettings.svelte";
  import {planningArea, planningAreas, projectHref, projectSections, type PlanningArea} from "$lib/workspace/navigation";
  let tab=$state<PlanningArea>("structure");
  let title=$derived(projectSections[planningAreas[tab]]);
  let session=$state<PlanningSession>();
  let missing=$state(false);
  onMount(()=>{
    const query = new URLSearchParams(location.search);
    const project = query.get("project");
    // The company catalogue moved to the master data pages.
    if (query.get("bereich") === "catalog") { location.replace("/stammdaten/kataloge"); return; }
    // Device assignments moved into the field device grid.
    if (query.get("bereich") === "devices" && project) { location.replace(projectHref(project, "devices")); return; }
    tab = planningArea(query.get("bereich"));
    if(!project){missing=true;return;}
    session=new PlanningSession(project);void session.load();
    // Changes from other people arrive with the header's heartbeat cursor.
    const reload = () => { if (session && !session.busy) void session.load(true); };
    addEventListener(projectChanged, reload);
    return () => removeEventListener(projectChanged, reload);
  });
</script>
<svelte:head><title>{title} · InfraLink</title></svelte:head>
<div class="workspace planning">
  <WorkspaceShell area="planning" {title} section={tab} workspace={session?.workspace} projectId={session?.project?.id} projectName={session?.project?.name}>
    {#if session?.project}
      <ProjectHeader projectId={session.id} name={session.project.name} detail={session.project.phase ? "Phase · " + session.project.phase : undefined} readOnly={!session.canWrite} active={planningAreas[tab]} />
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
      {:else if tab === "templates"}<Templates {session} />
      {:else if tab === "settings"}<ProjectSettings {session} />
      {:else}<History {session} />{/if}
    {/if}
  </WorkspaceShell>
</div>
