<script lang="ts">
  import { onMount } from "svelte";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";
  import "$lib/workspace/workspace.css";
  import { startInvitationLogin, logout, readWorkspace, roleNames, selectTenant, WorkspaceError, type Workspace } from "$lib/workspace/api";
  import LiveEditor from "$lib/editor/LiveEditor.svelte";
  import InvitationForm from "$lib/workspace/InvitationForm.svelte";

  let workspace = $state.raw<Workspace | null>(null);
  let phase = $state<"loading" | "signed-out" | "ready" | "error">("loading");
  let pending = $state(false);
  let message = $state("");
  let tenantChoice = $state("");
  let projectChoice = $state("");
  let requestedProject = $state("");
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
  let project = $derived(workspace?.projects.find((entry) => entry.id === projectChoice));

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

  async function switchTenant(event: SubmitEvent) {
    event.preventDefault();
    if (pending || tenantChoice === workspace?.tenantId) return;
    message = "";
    pending = true;
    try {
      await selectTenant(tenantChoice);
      projectChoice = "";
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
    void refresh();
  });
</script>

<svelte:head>
  <title>{project?.name ?? "Arbeitsbereich"} · InfraLink</title>
  <meta name="referrer" content="no-referrer" />
</svelte:head>

<div class="workspace">
  <header>
    <div class="topbar">
      <span class="wordmark">InfraLink</span>
      <a class="billing-nav" href="/abo">Abonnemente</a>
      {#if phase === "ready" && workspace}
        <div class="account">
          <span>{workspace.email}</span>
          <button class="secondary" type="button" disabled={pending} onclick={signOut}>Abmelden</button>
        </div>
      {/if}
    </div>
  </header>
  <main>
    <h1>{phase === "signed-out" ? "Bei InfraLink anmelden" : "Arbeitsbereich"}</h1>
    {#if phase === "loading"}
      <p role="status">Arbeitsbereich wird geladen …</p>
    {:else if phase === "error"}
      <p role="alert">Der Arbeitsbereich konnte nicht geladen werden.</p>
      <button type="button" onclick={refresh}>Erneut laden</button>
    {:else if phase === "signed-out"}
      {#if inviteToken}
        <button type="button" disabled={pending} onclick={acceptInvitation}>Anmelden und Einladung annehmen</button>
      {:else}
        <a class="primary-link" href="/api/auth/login" data-sveltekit-reload>Anmelden</a>
      {/if}
    {:else if workspace}
      {#if inviteToken}
        <button type="button" disabled={pending} onclick={acceptInvitation}>Einladung annehmen</button>
      {/if}
      <div class="workspace-grid">
        <section class="workspace-panel" aria-labelledby="project-heading">
          {#if workspace.tenants.length > 1 || needsTenant}
            <form method="post" aria-label="Mandant wechseln" onsubmit={switchTenant}>
              <label for="tenant">Mandant</label>
              <div class="field-action">
                <select id="tenant" name="tenantId" bind:value={tenantChoice} disabled={pending}>
                  {#if !workspace.tenantId}<option value="" disabled>Mandant auswählen</option>{/if}
                  {#each workspace.tenants as tenant (tenant.id)}<option value={tenant.id}>{tenant.name}</option>{/each}
                </select>
                <button class="secondary" type="submit" disabled={pending || !tenantChoice || tenantChoice === workspace.tenantId}>Wechseln</button>
              </div>
            </form>
            {#if activeTenant && tenantChoice !== workspace.tenantId}
              <p class="access-note">Aktiver Mandant: {activeTenant.name}</p>
            {/if}
          {:else if activeTenant}
            <p>{activeTenant.name}</p>
          {/if}
          <h2 id="project-heading">{project?.name ?? "Projekte"}</h2>
          {#if workspace.projects.length > 1 && (!requestedProject || project)}
            <label for="project">Projekt auswählen</label>
            <select id="project" name="project" bind:value={projectChoice} disabled={pending}>
              {#each workspace.projects as entry (entry.id)}<option value={entry.id}>{entry.name}</option>{/each}
            </select>
          {/if}
          {#if project}
            <a href={"/planung?project=" + encodeURIComponent(project.id)}>Projektplanung öffnen</a>
            <dl><dt>Meine Rolle</dt><dd>{roleNames[project.role]}</dd></dl>
            {#if !project.canWrite}<p class="access-note">Dieses Projekt ist für Sie schreibgeschützt.</p>{/if}
          {:else}
            {#if requestedProject && workspace.tenantId}
              <p>Sie haben keinen Zugriff auf dieses Projekt.</p>
              <a href="/workspace" data-sveltekit-reload>Meine Projekte öffnen</a>
            {:else}
            <p>{needsTenant ? "Wählen Sie den Mandanten, dessen Projekte Sie öffnen möchten." : "Für Ihr Konto ist kein Projekt freigegeben."}</p>
            {/if}
          {/if}
        </section>
        {#if project?.role === "owner" && project.canWrite}
          {#key workspace.tenantId + "/" + project.id}
            <InvitationForm projectId={project.id} refreshAccess={refresh} />
          {/key}
        {/if}
      </div>
      {#if project}
        {#key workspace.tenantId + "/" + project.id}
          <LiveEditor projectId={project.id} onAccessChange={refreshAccess} />
        {/key}
      {/if}
    {/if}
    <p role="status">{message}</p>
  </main>
</div>

<style>
  .billing-nav {
    display: inline-flex;
    align-items: center;
    min-height: 40px;
    color: var(--muted);
    text-underline-offset: 0.2em;
  }
</style>
