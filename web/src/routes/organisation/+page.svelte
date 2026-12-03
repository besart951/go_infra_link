<script lang="ts">
  import { onMount } from "svelte";
  import Users from "@lucide/svelte/icons/users";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";
  import "$lib/workspace/workspace.css";
  import "$lib/organization/organization.css";
  import WorkspaceShell from "$lib/workspace/WorkspaceShell.svelte";
  import { Organization } from "$lib/organization/session.svelte";
  import Teams from "$lib/organization/Teams.svelte";
  import Roles from "$lib/organization/Roles.svelte";
  import ProjectAccess from "$lib/organization/ProjectAccess.svelte";
  import { projectHref } from "$lib/workspace/navigation";
  const areas = { teams: "Teams", roles: "Firmenrollen & Phasen", access: "Projektzugriff" };
  let area = $state<keyof typeof areas>("teams");
  let session = $state<Organization>();
  let project = $derived(session?.workspace?.projects.find((item) => item.id === session?.projectId));
  onMount(() => {
    const query = new URLSearchParams(location.search);
    if (query.get("bereich") === "rollen") area = "roles";
    if (query.get("bereich") === "projekt") {
      // Project access moved to the participants tab of the project.
      const project = query.get("project");
      if (project) {
        window.location.replace(projectHref(project, "participants"));
        return;
      }
      area = "access";
    }
    session = new Organization(query.get("project") ?? "");
    void session.load();
  });
</script>

<svelte:head><title>{areas[area]} · InfraLink</title></svelte:head>
<div class="workspace organisation">
  <WorkspaceShell {area} title={areas[area]} workspace={session?.workspace} projectId={project?.id} projectName={project?.name}>
    <div class="infra-page-heading">
      <div><h1><Users size={22} aria-hidden="true" />{areas[area]}</h1>
        {#if area === "access" && project}<p>{project.name}</p>
        {:else if session?.workspace}<p>{session.workspace.tenants.find((entry) => entry.id === session?.workspace?.tenantId)?.name ?? ""}</p>{/if}
      </div>
    </div>
    {#if !session || session.state === "loading"}<p role="status">Organisation wird geladen …</p>
    {:else if session.state === "signed-out"}<p>Melden Sie sich an, um die Organisation zu öffnen.</p><a href="/workspace">Zur Anmeldung</a>
    {:else if session.state === "choose"}<p>Wählen Sie zuerst Ihren Mandanten aus.</p><a href="/workspace">Zum Arbeitsbereich</a>
    {:else if session.state === "denied"}<p role="alert">Sie haben keinen Zugriff auf diesen Bereich.</p><a href="/workspace">Zum Arbeitsbereich</a>
    {:else if session.state === "error"}<p role="alert">Die Organisation konnte nicht geladen werden.</p>
      <button class="secondary" type="button" onclick={() => session?.load()}>Erneut laden</button>
    {:else if session.data}
      <p role="status" class="org-feedback">{session.message}</p>
      {#if area === "teams"}<Teams {session} />
      {:else if area === "roles"}<Roles {session} />
      {:else if session.data.project}<ProjectAccess {session} project={session.data.project} />
      {:else}<p>Wählen Sie ein Projekt, um dessen Zugriff zu öffnen.</p><a href="/workspace?ansicht=projekte">Alle Projekte</a>{/if}
    {/if}
  </WorkspaceShell>
</div>
