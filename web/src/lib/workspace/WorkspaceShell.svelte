<script lang="ts">
  import type { Snippet } from "svelte";
  import { MediaQuery } from "svelte/reactivity";
  import BookOpen from "@lucide/svelte/icons/book-open";
  import Copy from "@lucide/svelte/icons/copy";
  import History from "@lucide/svelte/icons/history";
  import Bell from "@lucide/svelte/icons/bell";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import ClipboardList from "@lucide/svelte/icons/clipboard-list";
  import FileSpreadsheet from "@lucide/svelte/icons/file-spreadsheet";
  import FolderOpen from "@lucide/svelte/icons/folder-open";
  import Layers3 from "@lucide/svelte/icons/layers-3";
  import LogOut from "@lucide/svelte/icons/log-out";
  import Network from "@lucide/svelte/icons/network";
  import PanelLeft from "@lucide/svelte/icons/panel-left";
  import Users from "@lucide/svelte/icons/users";
  import type { Workspace } from "./api";
  import "./shell.css";

  type Area = "editor" | "planning" | "jobs";
  let {
    area, title, workspace, projectId = "", projectName, section = "structure", onSignOut, pending = false, children,
  }: {
    area: Area;
    title: string;
    workspace?: Workspace | null;
    projectId?: string;
    projectName?: string;
    section?: "structure" | "catalog" | "devices" | "templates" | "history";
    onSignOut?: () => void;
    pending?: boolean;
    children: Snippet;
  } = $props();

  const compact = new MediaQuery("(max-width: 899px)");
  const sidebarId = $props.id();
  let collapsed = $state(false);
  let tenant = $derived(workspace?.tenants.find((item) => item.id === workspace?.tenantId));
  let projectParam = $derived(projectId ? "?project=" + encodeURIComponent(projectId) : "");
  let editorHref = $derived("/workspace" + projectParam);
  let planningHref = $derived("/planung" + projectParam);
  let jobsHref = $derived("/auftraege" + projectParam);
  let accountBadge = $derived(workspace?.email.split("@")[0]?.split(/[._-]/).slice(0, 2).map((part) => part[0]?.toUpperCase()).join("") || "");
  let mayInvite = $derived(workspace?.projects.some((entry) => entry.id === projectId && entry.role === "owner" && entry.canWrite));

  function closeNavigation() {
    if (!compact.current) return;
    const drawer = document.getElementById(sidebarId);
    if (drawer?.matches(":popover-open")) drawer.hidePopover();
  }
</script>

{#snippet account()}
  {#if workspace}
        <div class="infra-account">
          <span class="infra-avatar" aria-hidden="true">{accountBadge}</span>
          <span class="infra-email" title={workspace.email}>{workspace.email}</span>
          {#if onSignOut}
            <button class="infra-icon-button" aria-label="Abmelden" type="button" title="Abmelden" disabled={pending} onclick={() => { closeNavigation(); onSignOut?.(); }}><LogOut size={16} aria-hidden="true" /></button>
          {/if}
        </div>
      {/if}
{/snippet}

<div class={["infra-shell", { "sidebar-collapsed": collapsed }]}>
  <a class="infra-skip" href="#main-content">Zum Inhalt springen</a>
  <header class="infra-header">
    <button
      class="infra-icon-button"
      type="button"
      aria-label="Navigation umschalten"
      title="Navigation umschalten"
      aria-controls={sidebarId}
      aria-expanded={compact.current ? undefined : !collapsed}
      popovertarget={compact.current ? sidebarId : undefined}
      onclick={() => { if (!compact.current) collapsed = !collapsed; }}
    ><PanelLeft size={17} aria-hidden="true" /></button>
    <nav aria-label="Navigationspfad" class="infra-breadcrumb">
      <ol>
        <li class="infra-crumb-root"><a href="/workspace" data-sveltekit-reload>InfraLink</a></li>
        {#if projectName && area !== "editor"}
          <li class="infra-crumb-project"><ChevronRight size={13} aria-hidden="true" /><a href={editorHref}>{projectName}</a></li>
        {/if}
        <li class="infra-crumb-current"><ChevronRight size={13} aria-hidden="true" /><span aria-current="page">{title}</span></li>
      </ol>
    </nav>
    {#if projectId}
      <div class="infra-header-tools">
        <a class="infra-icon-button" href={jobsHref} aria-label="Aufträge" title="Aufträge"><ClipboardList size={17} aria-hidden="true" /></a>
        <a class="infra-icon-button" href={jobsHref + "#mitteilungen"} aria-label="Benachrichtigungen" title="Benachrichtigungen"><Bell size={17} aria-hidden="true" /></a>
      </div>
    {/if}
    {#if compact.current}{@render account()}{/if}
  </header>

  <aside id={sidebarId} popover={compact.current ? "auto" : undefined} class="infra-sidebar" aria-label="Arbeitsbereich">
    <a class="infra-brand" href="/workspace" data-sveltekit-reload onclick={closeNavigation}>
      <span class="infra-mark"><Network size={18} aria-hidden="true" /></span>
      <span class="infra-brand-name">InfraLink</span>
    </a>

    {#if tenant && (!compact.current || area !== "editor")}
      <div class="infra-context">
        <span class="infra-caption">Organisation</span>
        <p class="infra-tenant">{tenant.name}</p>
      </div>
    {/if}

    <nav class="infra-navigation" aria-label="Navigation">
      <div class="infra-nav-group">
        <p class="infra-caption">Projekte</p>
        <ul>
          <li><a href="/workspace?ansicht=projekte" data-sveltekit-reload onclick={closeNavigation} aria-current={area === "editor" && !projectId ? "page" : undefined}><FolderOpen size={16} aria-hidden="true" />Alle Projekte</a></li>
          {#each workspace?.projects ?? [] as entry (entry.id)}
            <li class="infra-project-nav">
              <a href={"/workspace?project=" + encodeURIComponent(entry.id)} data-sveltekit-reload onclick={closeNavigation}
                aria-current={area === "editor" && entry.id === projectId ? "page" : undefined}>{entry.name}</a>
            </li>
          {/each}
        </ul>
      </div>
      {#if projectId}
        <div class="infra-nav-group">
          <p class="infra-caption">Anlagen</p>
          <ul>
            <li><a href={planningHref} data-sveltekit-reload onclick={closeNavigation} aria-current={area === "planning" && section === "structure" ? "page" : undefined}><Layers3 size={16} aria-hidden="true" />Anlagenstruktur</a></li>
            <li><a href={planningHref + "&bereich=catalog"} data-sveltekit-reload onclick={closeNavigation} aria-current={area === "planning" && section === "catalog" ? "page" : undefined}><BookOpen size={16} aria-hidden="true" />Katalog & Alarme</a></li>
            <li><a href={planningHref + "&bereich=templates"} data-sveltekit-reload onclick={closeNavigation} aria-current={area === "planning" && section === "templates" ? "page" : undefined}><Copy size={16} aria-hidden="true" />Vorlagen</a></li>
            {#if mayInvite}
              <li><a href={editorHref + "#beteiligte"} onclick={closeNavigation}><Users size={16} aria-hidden="true" />Beteiligte</a></li>
            {/if}
          </ul>
        </div>
        <div class="infra-nav-group">
          <p class="infra-caption">Werkzeuge</p>
          <ul>
            <li><a href={planningHref + "&bereich=history"} data-sveltekit-reload onclick={closeNavigation} aria-current={area === "planning" && section === "history" ? "page" : undefined}><History size={16} aria-hidden="true" />Historie</a></li>
            <li><a href={jobsHref} onclick={closeNavigation} aria-current={area === "jobs" ? "page" : undefined}><FileSpreadsheet size={16} aria-hidden="true" />Excel & Aufträge</a></li>
          </ul>
        </div>
      {/if}
    </nav>

    <div class="infra-sidebar-footer">
      <a class="infra-subscriptions" href="/abo" onclick={closeNavigation}>Abonnemente</a>
      {#if !compact.current}{@render account()}{/if}
    </div>
  </aside>

  <main class="infra-main" id="main-content" tabindex="-1">
    {@render children()}
  </main>
</div>
