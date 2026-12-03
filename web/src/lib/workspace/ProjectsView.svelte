<script lang="ts">
  import FolderOpen from "@lucide/svelte/icons/folder-open";
  import Search from "@lucide/svelte/icons/search";
  import ProjectCreate from "$lib/projects/ProjectCreate.svelte";
  import { roleNames, type Workspace } from "./api";

  let { workspace }: { workspace: Workspace } = $props();
  let projects = $derived(workspace.projects);
  let search = $state("");
  let filtered = $derived(projects.filter((project) =>
    project.name.toLocaleLowerCase("de-CH").includes(search.trim().toLocaleLowerCase("de-CH")),
  ));
</script>

<section class="workspace-panel infra-project-list" aria-label="Projektliste">
  <div class="infra-project-toolbar">
    <label for="project-search" class="infra-visually-hidden">Projekte suchen</label>
    <div class="infra-search">
      <Search size={16} aria-hidden="true" />
      <input type="search" id="project-search" placeholder="Suchen …" bind:value={search} />
    </div>
    <ProjectCreate {workspace} />
  </div>
  {#if filtered.length}
    <table>
      <thead><tr><th scope="col">Name</th><th scope="col">Rolle</th><th scope="col">Zugriff</th></tr></thead>
      <tbody>
        {#each filtered as project (project.id)}
          <tr>
            <th scope="row"><a href={"/workspace?project=" + encodeURIComponent(project.id)} data-sveltekit-reload><FolderOpen size={16} aria-hidden="true"/>{project.name}</a></th>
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
