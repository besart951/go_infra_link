<script lang="ts">
  import { onMount, tick } from "svelte";
  import { replaceState } from "$app/navigation";
  import { page } from "$app/state";
  import { MediaQuery } from "svelte/reactivity";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";
  import "$lib/workspace/workspace.css";
  import { startInvitationLogin, logout, readWorkspace, roleNames, selectTenant, WorkspaceError, type Workspace } from "$lib/workspace/api";
  import Network from "@lucide/svelte/icons/network";
  import FolderOpen from "@lucide/svelte/icons/folder-open";
  import WorkspaceShell from "$lib/workspace/WorkspaceShell.svelte";
  import ProjectsView from "$lib/workspace/ProjectsView.svelte";
  import LiveEditor from "$lib/editor/LiveEditor.svelte";
  import { editorLink } from "$lib/editor/session.svelte";
  import InvitationForm from "$lib/workspace/InvitationForm.svelte";

  let workspace = $state.raw<Workspace | null>(null);
  let phase = $state<"loading" | "signed-out" | "ready" | "error">("loading");
  let pending = $state(false);
  let message = $state("");
  let tenantChoice = $state("");
  let projectChoice = $state("");
  let requestedProject = $state("");
  const compact = new MediaQuery("(max-width: 899px)");
  let showProjects = $state(false);
  let inviteToken = $state("");
  async function acceptInvitation() {
    if (pending) return;
    pending = true;
    try {
      const url = await startInvitationLogin(inviteToken);
      window.location.assign(url);
    } catch {
      message = "Die Anmeldung zur Einladung konnte nicht gestartet werden. Bitte versuchen Sie es erneut.";
      pending = false;
    }
  }
  let needsTenant = $derived(workspace && workspace.tenants.length > 0 && !workspace.tenantId);
  let activeTenant = $derived(workspace?.tenants.find((entry) => entry.id === workspace?.tenantId));
  let project = $derived(showProjects ? undefined : workspace?.projects.find((entry) => entry.id === projectChoice));

  async function refresh() {
    phase = "loading";
    try {
      workspace = await readWorkspace();
      tenantChoice = workspace.tenantId;
      if (requestedProject) {
        projectChoice = requestedProject;
      } else if (!workspace.projects.some((entry) => entry.id === projectChoice)) {
        projectChoice = workspace.projects.find((entry) => entry.id === workspace?.projectId)?.id ?? workspace.projects[0]?.id ?? "";
      }
      phase = "ready";
    } catch (error) {
      workspace = null;
      phase = error instanceof WorkspaceError && error.status === 401 ? "signed-out" : "error";
    }
  }

  async function refreshAccess() {
    const previous = workspace;
    try {
      const latest = await readWorkspace();
      if (workspace === previous) workspace = latest;
    } catch {
      if (workspace === previous) await refresh();
    }
  }

  let system = $derived.by(() => {
    const value = page.url.searchParams.get("system") ?? "";
    return value === "unassigned" || /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(value) ? value : "";
  });
  let link = $derived(editorLink(page.url.searchParams));
  let initialSearch = $derived((page.url.searchParams.get("suche") ?? "").slice(0, 250).replace(/\p{Cc}/gu, " "));

  function setSystem(id: string) {
    const url = new URL(page.url);
    if (project) url.searchParams.set("project", project.id);
    if (id) url.searchParams.set("system", id);
    else url.searchParams.delete("system");
    replaceState(url, page.state);
  }

  function setProject(id: string) {
    const changed = projectChoice !== id;
    projectChoice = id;
    requestedProject = id;
    const url = new URL(page.url);
    if (id) url.searchParams.set("project", id);
    else url.searchParams.delete("project");
    if (changed) {
      url.searchParams.delete("system");
      url.searchParams.delete("suche");
      for (const key of ["geraet", "objekt", "feld"]) url.searchParams.delete(key);
    }
    url.hash = "";
    replaceState(url, page.state);
  }

  async function switchTenant(event: SubmitEvent) {
    event.preventDefault();
    if (pending || tenantChoice === workspace?.tenantId) return;
    message = "";
    pending = true;
    try {
      await selectTenant(tenantChoice);
      setProject("");
    } catch {
      message = "Der Mandantenwechsel ist fehlgeschlagen. Bitte prüfen Sie den aktiven Mandanten.";
    } finally {
      await refresh();
      pending = false;
    }
  }

  async function signOut() {
    if (pending) return;
    pending = true;
    message = "";
    try {
      await logout();
      workspace = null;
      phase = "signed-out";
    } catch (error) {
      if (error instanceof WorkspaceError && error.status === 401) {
        workspace = null;
        phase = "signed-out";
      } else {
        message = "Die Abmeldung ist fehlgeschlagen. Bitte versuchen Sie es erneut.";
      }
    } finally {
      pending = false;
    }
  }

  onMount(() => {
    const query = new URLSearchParams(window.location.search);
    showProjects = query.get("ansicht") === "projekte";
    requestedProject = query.get("project") ?? "";
    const initial = window as Window & { infralinkInvite?: string };
    inviteToken = initial.infralinkInvite ?? "";
    delete initial.infralinkInvite;
    if (query.get("error") === "invitation") {
      message = "Die Einladung ist ungültig, abgelaufen oder gehört zu einem anderen Konto. Bitte fordern Sie eine neue Einladung an.";
    } else if (query.get("error") === "seats") {
      message = "Für diese Einladung ist kein Bearbeitungssitz frei. Bitte wenden Sie sich an die für das Abo verantwortliche Person.";
    } else if (query.get("error") === "login") {
      message = "Die Anmeldung konnte nicht abgeschlossen werden. Bitte melden Sie sich erneut an.";
    }
    const anchor = window.location.hash.slice(1);
    void refresh().then(async () => {
      if (anchor !== "beteiligte" && anchor !== "projekteditor") return;
      await tick();
      document.getElementById(anchor)?.scrollIntoView();
    });
  });
</script>

<svelte:head>
  <title>{project?.name ?? "Arbeitsbereich"} · InfraLink</title>
  <meta name="referrer" content="no-referrer" />
</svelte:head>

{#if phase === "ready" && workspace}
  {#snippet tenantContext()}
    {#if workspace && (workspace.tenants.length > 1 || needsTenant)}
      <form method="post" aria-label="Mandant wechseln" onsubmit={switchTenant} class="infra-tenant-switch">
        <label for="tenant">Mandant</label>
        <div class="field-action">
          <select id="tenant" name="tenantId" bind:value={tenantChoice} disabled={pending}>
            {#if !workspace.tenantId}<option value="" disabled>Mandant auswählen</option>{/if}
            {#each workspace.tenants as tenant (tenant.id)}<option value={tenant.id}>{tenant.name}</option>{/each}
          </select>
          <button class="secondary" type="submit" disabled={pending || !tenantChoice || tenantChoice === workspace.tenantId}>Wechseln</button>
        </div>
        {#if activeTenant && tenantChoice !== workspace.tenantId}
          <p class="access-note">Aktiver Mandant: {activeTenant.name}</p>
        {/if}
      </form>
    {/if}
  {/snippet}

  <div class="workspace">
    <WorkspaceShell
      area="editor"
      title={project?.name ?? "Projekte"}
      {workspace}
      projectId={project?.id}
      onSignOut={signOut}
      {pending}
    >
      <div class="infra-page-heading">
        <div>
          <h1><FolderOpen size={22} aria-hidden="true" />{project?.name ?? "Projekte"}</h1>
          {#if project}
            <p><span>{roleNames[project.role]}</span></p>
          {/if}
        </div>
        {#if inviteToken}
          <button type="button" disabled={pending} onclick={acceptInvitation}>Einladung annehmen</button>
        {/if}
      </div>

      {#if workspace.tenants.length > 1 || needsTenant}
        <div class="infra-tenant-toolbar">{@render tenantContext()}</div>
      {:else if compact.current && activeTenant}
        <p class="infra-mobile-tenant">{activeTenant.name}</p>
      {/if}
      {#if project && workspace.projects.length > 1}
        <div class="infra-tenant-toolbar">
          <label for="project">Projekt auswählen</label>
          <select id="project" name="project" value={projectChoice} onchange={(event) => setProject(event.currentTarget.value)} disabled={pending}>
            {#each workspace.projects as entry (entry.id)}<option value={entry.id}>{entry.name}</option>{/each}
          </select>
        </div>
      {/if}
      {#if project}
        <nav class="infra-project-tabs" aria-label="Projektbereiche">
          <a href="#projekteditor" aria-current="page">Feldgeräte & BACnet</a>
          <a href={"/planung?project=" + encodeURIComponent(project.id)} aria-label="Projektplanung öffnen">Projektplanung</a>
          {#if project.role === "owner" && project.canWrite}<a href="#beteiligte">Beteiligte</a>{/if}
          <a href={"/auftraege?project=" + encodeURIComponent(project.id)}>Excel & Aufträge</a>
        </nav>
        {#if !project.canWrite}<p class="infra-readonly">Dieses Projekt ist für Sie schreibgeschützt.</p>{/if}
        {#key workspace.tenantId + "/" + project.id}
          <LiveEditor projectId={project.id} {system} {initialSearch} {link} onSystemChange={setSystem} onAccessChange={refreshAccess} />
        {/key}
        {#if project.role === "owner" && project.canWrite}
          {#key workspace.tenantId + "/" + project.id}
            <div id="beteiligte"><InvitationForm projectId={project.id} refreshAccess={refresh} /></div>
          {/key}
        {/if}
      {:else if requestedProject && workspace.tenantId}
        <section class="workspace-panel"><p>Sie haben keinen Zugriff auf dieses Projekt.</p><a href="/workspace" data-sveltekit-reload>Meine Projekte öffnen</a></section>
      {:else if needsTenant}
        <section class="workspace-panel"><p>Wählen Sie den Mandanten, dessen Projekte Sie öffnen möchten.</p></section>
      {:else}
        <ProjectsView projects={workspace.projects} />
      {/if}
      <p role="status">{message}</p>
    </WorkspaceShell>
  </div>
{:else}
  <div class="workspace infra-access">
    <header class="infra-public-header">
      <a class="infra-brand" href="/"><span class="infra-mark"><Network size={18} aria-hidden="true" /></span><span class="infra-brand-name">InfraLink</span></a>
      <a href="/abo">Abonnemente</a>
    </header>
    <main>
      <section class="workspace-panel infra-access-panel">
        <h1>{phase === "signed-out" ? "Bei InfraLink anmelden" : "Arbeitsbereich"}</h1>
        {#if phase === "loading"}
          <p role="status">Arbeitsbereich wird geladen …</p>
        {:else if phase === "error"}
          <p role="alert">Der Arbeitsbereich konnte nicht geladen werden.</p>
          <button type="button" onclick={refresh}>Erneut laden</button>
        {:else}
          {#if inviteToken}
            <button type="button" disabled={pending} onclick={acceptInvitation}>Anmelden und Einladung annehmen</button>
          {:else}
            <a class="primary-link" href="/api/auth/login" data-sveltekit-reload>Anmelden</a>
          {/if}
        {/if}
        <p role="status">{message}</p>
      </section>
    </main>
  </div>
{/if}
