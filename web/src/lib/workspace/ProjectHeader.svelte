<script lang="ts">
  import type { Snippet } from "svelte";
  import FolderOpen from "@lucide/svelte/icons/folder-open";
  import { projectHref, projectSections, type ProjectSection } from "./navigation";

  let {
    projectId,
    name,
    detail = "",
    readOnly = false,
    active,
    actions,
  }: {
    projectId: string;
    name: string;
    detail?: string;
    readOnly?: boolean;
    active: ProjectSection;
    actions?: Snippet;
  } = $props();

  // A narrow screen scrolls the tab row; keep the current area visible on arrival.
  // `container` keeps the page itself still; browsers without it ignore the key.
  const reveal = { block: "nearest", inline: "nearest", container: "nearest" } as ScrollIntoViewOptions;
  function revealCurrent(node: HTMLElement) {
    node.querySelector<HTMLElement>('[aria-current="page"]')?.scrollIntoView(reveal);
  }
</script>

<div class="infra-page-heading">
  <div>
    <h1><FolderOpen size={22} aria-hidden="true" />{name}</h1>
    {#if detail || readOnly}
      <p>{detail}{detail && readOnly ? " · " : ""}{readOnly ? "Schreibgeschützt" : ""}</p>
    {/if}
  </div>
  {#if actions}{@render actions()}{/if}
</div>
<nav class="infra-project-tabs" aria-label="Projektbereiche" {@attach revealCurrent}>
  {#each Object.entries(projectSections) as [section, label] (section)}
    <a
      href={projectHref(projectId, section as ProjectSection)}
      data-sveltekit-reload
      aria-current={section === active ? "page" : undefined}>{label}</a
    >
  {/each}
</nav>
