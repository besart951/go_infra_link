<script lang="ts">
  import FolderOpen from "@lucide/svelte/icons/folder-open";
  import Search from "@lucide/svelte/icons/search";
  import ProjectCreate from "$lib/projects/ProjectCreate.svelte";
  import { roleNames, type Workspace } from "./api";

  let { workspace }: { workspace: Workspace } = $props();
  let projects = $derived(workspace.projects);
  let search = $state("");
  let phase = $state("");
  let sort = $state<"name" | "phase">("name");
  let phases = $derived([...new Set(projects.map((project) => project.phase).filter(Boolean))].sort((a, b) => a!.localeCompare(b!, "de")) as string[]);
  let filtered = $derived(projects
    .filter((project) =>
      (!phase || project.phase === phase) &&
      project.name.toLocaleLowerCase("de-CH").includes(search.trim().toLocaleLowerCase("de-CH")))
    .toSorted((a, b) => (sort === "phase" ? (a.phase ?? "").localeCompare(b.phase ?? "", "de") : 0) || a.name.localeCompare(b.name, "de")));
</script>

<section class="workspace-panel infra-project-list" aria-label="Projektliste">
  <div class="infra-project-toolbar">
    <label for="project-search" class="infra-visually-hidden">Projekte suchen</label>
    <div class="infra-search">
      <Search size={16} aria-hidden="true" />
      <input type="search" id="project-search" placeholder="Suchen …" bind:value={search} />
    </div>
    {#if phases.length}
      <label class="infra-visually-hidden" for="project-phase">Nach Phase filtern</label>
      <select id="project-phase" class="infra-project-filter" bind:value={phase}>
        <option value="">Alle Phasen</option>
        {#each phases as item (item)}<option value={item}>{item}</option>{/each}
      </select>
    {/if}
    <ProjectCreate {workspace} />
  </div>
  {#if filtered.length}
    <table>
      <thead><tr>
        <th scope="col" aria-sort={sort === "name" ? "ascending" : undefined}><button type="button" class="infra-sort" onclick={() => (sort = "name")}>Name</button></th>
        <th scope="col" aria-sort={sort === "phase" ? "ascending" : undefined}><button type="button" class="infra-sort" onclick={() => (sort = "phase")}>Phase</button></th>
        <th scope="col">Rolle</th><th scope="col">Zugriff</th></tr></thead>
      <tbody>
        {#each filtered as project (project.id)}
          <tr>
            <th scope="row"><a href={"/workspace?project=" + encodeURIComponent(project.id)} data-sveltekit-reload><FolderOpen size={16} aria-hidden="true"/>{project.name}</a></th>
            <td>{project.phase || "–"}</td>
            <td>{roleNames[project.role]}</td>
            <td>{project.canWrite ? "Bearbeiten" : "Lesen"}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {:else}
    <p>{search.trim() ? "Keine passenden Projekte." : "Für Ihr Konto ist kein Projekt freigegeben."}</p>
  {/if}
  <p class="infra-project-count" aria-live="polite">{filtered.length} {filtered.length === 1 ? "Eintrag" : "Einträge"}</p>
</section>

<style>
  .infra-project-list {
    min-width: 0;
  }
  .infra-project-filter {
    max-width: 12rem;
  }
  .infra-sort {
    min-height: 0;
    margin: 0;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  .infra-project-toolbar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 0.75rem;
    flex-wrap: wrap;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.875rem;
    text-align: start;
    margin-top: 0.75rem;
  }
  :is(th, td) {
    padding: 0.5rem;
    text-align: start;
    border-bottom: 1px solid var(--border);
    overflow-wrap: anywhere;
  }
  thead th {
    color: var(--muted);
    font-weight: 550;
  }
  tbody th {
    font-weight: 500;
    width: 55%;
  }
  tbody a {
    color: var(--foreground);
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    text-decoration: none;
  }
  tbody a:hover {
    text-decoration: underline;
  }
  .infra-project-count {
    color: var(--muted);
    margin-top: 0.75rem;
    font-size: 0.8125rem;
  }
  .infra-project-toolbar + p {
    margin-top: 0.75rem;
  }
  @media (pointer: coarse) {
    tbody a {
      min-height: 2.75rem;
    }
  }
</style>
