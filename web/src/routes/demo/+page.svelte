<script lang="ts">
  import { onMount } from "svelte";
  import "@fontsource-variable/geist/wght.css";
  import "@fontsource-variable/geist-mono/wght.css";
  import "../project.css";
  import { loadDemoProject, type Project } from "$lib/projects/demo";

  let project = $state<Project | null>(null);
  let status = $state<"loading" | "ready" | "empty" | "error">("loading");
  let controller: AbortController | undefined;

  async function reload() {
    controller?.abort();
    const request = new AbortController();
    controller = request;
    status = "loading";
    try {
      const result = await loadDemoProject(request.signal);
      if (request.signal.aborted) return;
      project = result;
      status = result ? "ready" : "empty";
    } catch {
      if (!request.signal.aborted) status = "error";
    }
  }

  onMount(() => {
    void reload();
    return () => controller?.abort();
  });
</script>

<svelte:head>
  <title>{project?.name ?? "Projektübersicht"} · InfraLink</title>
</svelte:head>

<header>
  <div class="topbar">
    <span class="wordmark">InfraLink</span>
    <span class="environment">Demoumgebung</span>
  </div>
</header>

<main>
  <h1>Projektübersicht</h1>
  <div class="project-panel">
    <div aria-live="polite" aria-atomic="true">
      {#if status === "ready" && project}
        <h2>{project.name}</h2>
        <dl>
          <dt>Projekt-ID</dt>
          <dd>{project.id}</dd>
        </dl>
      {:else if status === "loading"}
        <p>Projekt wird geladen …</p>
      {:else if status === "empty"}
        <p>Kein Demoprojekt vorhanden.</p>
      {:else}
        <p>Das Projekt konnte nicht geladen werden.</p>
      {/if}
    </div>
    {#if status === "error" || status === "empty"}
      <button type="button" onclick={reload}>Erneut laden</button>
    {/if}
  </div>
</main>
