<script lang="ts">
  import type { Snippet } from "svelte";
  import FolderOpen from "@lucide/svelte/icons/folder-open";
  import { projectHref, projectSections, type ProjectSection } from "./navigation";
  import PresenceAvatars from "./PresenceAvatars.svelte";
  import { beat, projectChanged, type PresencePerson } from "./presence";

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
  let people = $state.raw<PresencePerson[]>([]);
  // Tabs without live stream announce themselves every 10 seconds. The field
  // device tab shows presence from its stream instead.
  function heartbeat(_: HTMLElement) {
    if (active === "devices") return;
    const life = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    let cursor = -1;
    const run = async () => {
      clearTimeout(timer);
      if (document.hidden) return;
      try {
        const result = await beat(projectId, active, life.signal);
        people = result.people;
        // A higher cursor means someone changed the project; the page reloads its data.
        if (cursor >= 0 && result.cursor > cursor)
          dispatchEvent(new CustomEvent(projectChanged, { detail: { projectId } }));
        cursor = result.cursor;
      } catch {
        if (!life.signal.aborted) people = [];
      }
      if (!life.signal.aborted) timer = setTimeout(run, 10_000);
    };
    void run();
    document.addEventListener("visibilitychange", run, { signal: life.signal });
    return () => {
      life.abort();
      clearTimeout(timer);
    };
  }
  function revealCurrent(node: HTMLElement) {
    node.querySelector<HTMLElement>('[aria-current="page"]')?.scrollIntoView(reveal);
  }
</script>

<div class="infra-page-heading" {@attach heartbeat}>
  <div>
    <h1><FolderOpen size={22} aria-hidden="true" />{name}</h1>
    {#if detail || readOnly}
      <p>{detail}{detail && readOnly ? " · " : ""}{readOnly ? "Schreibgeschützt" : ""}</p>
    {/if}
  </div>
  <PresenceAvatars {people} />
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
