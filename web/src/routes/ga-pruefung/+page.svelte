<script lang="ts">
  import { onMount } from "svelte";
  import { replaceState } from "$app/navigation";
  import { page } from "$app/state";
  import ClipboardCheck from "@lucide/svelte/icons/clipboard-check";
  import WorkspaceShell from "$lib/workspace/WorkspaceShell.svelte";
  import { readWorkspace, type Workspace } from "$lib/workspace/api";
  import ReportView from "$lib/profiles/Report.svelte";
  import type { Report } from "$lib/profiles/model";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";
  import "$lib/workspace/workspace.css";
  import "$lib/profiles/profiles.css";

  let workspace = $state.raw<Workspace | null>(null);
  let report = $state.raw<Report | null>(null);
  let projectId = $state("");
  let profileId = $state("");
  let loading = $state(true);
  let error = $state("");
  let handle: AbortController | undefined;
  const project = $derived(workspace?.projects.find((entry) => entry.id === projectId));

  async function load(id: string) {
    handle?.abort();
    const current = new AbortController();
    handle = current;
    loading = true;
    error = "";
    try {
      const query = id ? "?" + new URLSearchParams({ profil: id }) : "";
      const response = await fetch("/api/projects/" + encodeURIComponent(projectId) + "/profiles" + query, {
        cache: "no-store", signal: current.signal,
      });
      if (!response.ok) {
        const body: { code?: string } = await response.json().catch(() => ({}));
        if ([401, 403].includes(response.status)) {
          report = null;
          error = "Dieses Projekt ist für Sie derzeit nicht zugänglich.";
        } else if (body.code === "profile_not_found") {
          error = "Diese Profilversion ist nicht verfügbar.";
        } else if (body.code === "report_too_large") {
          error = "Der Datenbestand überschreitet die Grenze von 25’000 Datensätzen für die Projektprüfung.";
        } else {
          error = "Die Projektdaten konnten nicht geprüft werden.";
        }
        return;
      }
      const result: Report = await response.json();
      if (current.signal.aborted) return;
      report = result;
      profileId = result.profile.id;
    } catch {
      if (!current.signal.aborted) error = "Die Projektdaten konnten nicht geladen werden.";
    } finally {
      if (!current.signal.aborted) loading = false;
    }
  }

  function choose(event: Event & { currentTarget: HTMLSelectElement }) {
    const id = event.currentTarget.value;
    const url = new URL(page.url);
    url.searchParams.set("profil", id);
    replaceState(url, page.state);
    void load(id);
  }

  function defaultProfile() {
    const url = new URL(page.url);
    url.searchParams.delete("profil");
    replaceState(url, page.state);
    void load("");
  }

  onMount(() => {
    const query = new URLSearchParams(location.search);
    projectId = query.get("project") ?? "";
    profileId = query.get("profil") ?? "";
    if (projectId) void load(profileId);
    else loading = false;
    let active = true;
    void readWorkspace().then((value) => {
      if (active) workspace = value;
    }, () => undefined);
    return () => {
      active = false;
      handle?.abort();
    };
  });
</script>

<svelte:head><title>GA-Planungsprüfung · InfraLink</title></svelte:head>

<div class="workspace ga-report">
  <WorkspaceShell area="profiles" title="GA-Planungsprüfung" {workspace} projectId={project?.id} projectName={project?.name}>
    <div class="infra-page-heading">
      <div>
        <h1><ClipboardCheck size={22} aria-hidden="true" />GA-Planungsprüfung</h1>
        {#if project}<p>{project.name}</p>{/if}
      </div>
    </div>
    {#if !projectId && !loading}
      <p>Öffnen Sie zuerst ein Projekt.</p>
      <a href="/workspace?ansicht=projekte" class="secondary infra-action">Projekte öffnen</a>
    {:else}
      {#if report}
        <section class="ga-card ga-profile-selector" aria-labelledby="ga-profile-title">
          <h2 id="ga-profile-title">Prüfprofil</h2>
          <div>
            <label for="ga-profile">Profilversion</label>
            <select id="ga-profile" value={profileId} onchange={choose} disabled={loading}>
              {#each report.choices as option (option.id)}
                <option value={option.id}>{option.name} · v{option.revision}</option>
              {/each}
            </select>
          </div>
          <p>{report.profile.scope}</p>
          <nav aria-label="Abschnitte der GA-Planungsprüfung">
            <a href="#ga-befunde">Prüfbefunde</a>
            <a href="#ga-datenpunkte">Datenpunktliste</a>
            <a href="#ga-vorlagen">Vorlagen</a>
            <a href="#ga-quellen">Quellen</a>
          </nav>
        </section>
      {/if}
      {#if loading}<p role="status">Projektdaten werden geprüft …</p>
      {:else if error}
        <p role="alert">{error}</p>
        <button type="button" class="secondary" onclick={defaultProfile}>Standardprofil laden</button>
      {:else if report}
        {#key report.profile.id}<ReportView {report} project={projectId} />{/key}
      {/if}
    {/if}
  </WorkspaceShell>
</div>
