<script lang="ts">
  import type { Snippet } from "svelte";
  import { MediaQuery } from "svelte/reactivity";
  import BookOpen from "@lucide/svelte/icons/book-open";
  import BellRing from "@lucide/svelte/icons/bell-ring";
  import Copy from "@lucide/svelte/icons/copy";
  import History from "@lucide/svelte/icons/history";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import ClipboardList from "@lucide/svelte/icons/clipboard-list";
  import ClipboardCheck from "@lucide/svelte/icons/clipboard-check";
  import FileSpreadsheet from "@lucide/svelte/icons/file-spreadsheet";
  import FolderOpen from "@lucide/svelte/icons/folder-open";
  import Layers3 from "@lucide/svelte/icons/layers-3";
  import LogOut from "@lucide/svelte/icons/log-out";
  import Network from "@lucide/svelte/icons/network";
  import PanelLeft from "@lucide/svelte/icons/panel-left";
  import ReceiptText from "@lucide/svelte/icons/receipt-text";
  import X from "@lucide/svelte/icons/x";
  import ShieldCheck from "@lucide/svelte/icons/shield-check";
  import Users from "@lucide/svelte/icons/users";
  import { logout, sessionChannel, tabId, WorkspaceError, type Workspace } from "./api";
  import { clearEditorDraftStorage } from "$lib/editor/draft-storage";
  import NotificationBell from "$lib/notices/NotificationBell.svelte";
  import type { PlanningArea } from "./navigation";
  import "./shell.css";

  type Area = "editor" | "planning" | "jobs" | "teams" | "roles" | "access" | "profiles" | "catalogs" | "alarms" | "templates" | "notices";
  let {
    area, title, workspace, projectId = "", projectName, section = "structure", onSignOut, pending = false, children,
  }: {
    area: Area;
    title: string;
    workspace?: Workspace | null;
    projectId?: string;
    projectName?: string;
    section?: PlanningArea;
    onSignOut?: () => void;
    pending?: boolean;
    children: Snippet;
  } = $props();

  const compact = new MediaQuery("(max-width: 899px)");
  const sidebarId = $props.id();
  let collapsed = $state(false);
  let signingOut = $state(false);
  let signOutError = $state("");
  let tenant = $derived(workspace?.tenants.find((item) => item.id === workspace?.tenantId));
  let projectParam = $derived(projectId ? "?project=" + encodeURIComponent(projectId) : "");
  let editorHref = $derived("/workspace" + projectParam);
  let planningHref = $derived("/planung" + projectParam);
  let organizationHref = $derived("/organisation?" + (projectId ? "project=" + encodeURIComponent(projectId) + "&" : "") + "bereich=");
  let jobsHref = $derived("/auftraege" + projectParam);
  let profilesHref = $derived("/ga-pruefung" + projectParam);
  let accountBadge = $derived(workspace?.email.split("@")[0]?.split(/[._-]/).slice(0, 2).map((part) => part[0]?.toUpperCase()).join("") || "");

  function closeNavigation() {
    const drawer = document.getElementById(sidebarId);
    if (drawer instanceof HTMLDialogElement && drawer.open) drawer.close();
  }
  function toggleNavigation() {
    if (!compact.current) {
      collapsed = !collapsed;
      return;
    }
    const drawer = document.getElementById(sidebarId);
    if (drawer instanceof HTMLDialogElement) drawer.showModal();
  }

  async function signOut() {
    closeNavigation();
    if (onSignOut) { onSignOut(); return; }
    if (signingOut) return;
    signingOut = true;
    signOutError = "";
    try {
      await logout();
      window.location.assign("/workspace");
    } catch (error) {
      if (error instanceof WorkspaceError && error.status === 401) window.location.assign("/workspace");
      else signOutError = "Die Abmeldung ist fehlgeschlagen. Bitte versuchen Sie es erneut.";
    } finally {
      signingOut = false;
    }
  }
  // A sign-out in another tab ends this tab's session as well.
  $effect(() => {
    if (typeof BroadcastChannel === "undefined") return;
    const channel = new BroadcastChannel(sessionChannel);
    channel.onmessage = (event) => {
      if (event.data?.type !== "logout" || event.data.tab === tabId) return;
      clearEditorDraftStorage();
      location.assign("/");
    };
    return () => channel.close();
  });
</script>

{#snippet account()}
  {#if workspace}
        <div class="infra-account">
          <span class="infra-avatar" aria-hidden="true">{accountBadge}</span>
          <span class="infra-email" title={workspace.email}>{workspace.email}</span>
          <button class="infra-icon-button" aria-label="Abmelden" type="button" title="Abmelden" disabled={pending || signingOut} onclick={signOut}><LogOut size={16} aria-hidden="true" /></button>
        </div>
      {/if}
{/snippet}

{#snippet sidebar()}
    <div class="infra-sidebar-brand">
    <a class="infra-brand" href="/workspace" data-sveltekit-reload onclick={closeNavigation}>
      <span class="infra-mark"><Network size={18} aria-hidden="true" /></span>
      <span class="infra-brand-name">InfraLink</span>
    </a>
    {#if compact.current}
      <button class="infra-icon-button" type="button" aria-label="Navigation schliessen" title="Navigation schliessen" onclick={closeNavigation}><X size={17} aria-hidden="true" /></button>
    {/if}
    </div>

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
          <li><a href="/workspace?ansicht=projekte" data-sveltekit-reload onclick={closeNavigation} aria-current={area === "editor" && !projectId ? "page" : undefined}><FolderOpen size={16} aria-hidden="true" /><span class="infra-nav-label">Alle Projekte</span></a></li>
          {#each workspace?.projects ?? [] as entry (entry.id)}
            <li class="infra-project-nav">
              <a href={"/workspace?project=" + encodeURIComponent(entry.id)} data-sveltekit-reload onclick={closeNavigation}
                aria-current={(area === "editor" || area === "access") && entry.id === projectId ? "page" : undefined}>{entry.name}</a>
            </li>
          {/each}
        </ul>
      </div>
      {#if projectId}
        <div class="infra-nav-group">
          <p class="infra-caption">Anlagen</p>
          <ul>
            <li><a href={planningHref} data-sveltekit-reload onclick={closeNavigation} aria-current={area === "planning" && section === "structure" ? "page" : undefined}><Layers3 size={16} aria-hidden="true" /><span class="infra-nav-label">Anlagenstruktur</span></a></li>
          </ul>
        </div>
      {/if}
      {#if tenant}
        <div class="infra-nav-group">
          <p class="infra-caption">Vorlagen</p>
          <ul>
            <li><a href="/vorlagen" data-sveltekit-reload onclick={closeNavigation} aria-current={area === "templates" ? "page" : undefined}><Copy size={16} aria-hidden="true" /><span class="infra-nav-label">Objektdaten</span></a></li>
          </ul>
        </div>
      {/if}
      {#if tenant}
        <div class="infra-nav-group">
          <p class="infra-caption">Stammdaten</p>
          <ul>
            <li><a href="/stammdaten/kataloge" data-sveltekit-reload onclick={closeNavigation} aria-current={area === "catalogs" ? "page" : undefined}><BookOpen size={16} aria-hidden="true" /><span class="infra-nav-label">Kataloge</span></a></li>
            <li><a href="/stammdaten/alarme" data-sveltekit-reload onclick={closeNavigation} aria-current={area === "alarms" ? "page" : undefined}><BellRing size={16} aria-hidden="true" /><span class="infra-nav-label">Alarme</span></a></li>
            <li><a href={organizationHref + "rollen"} data-sveltekit-reload onclick={closeNavigation} aria-current={area === "roles" ? "page" : undefined}><ShieldCheck size={16} aria-hidden="true" /><span class="infra-nav-label">Firmenrollen &amp; Phasen</span></a></li>
            <li><a href={organizationHref + "teams"} data-sveltekit-reload onclick={closeNavigation} aria-current={area === "teams" ? "page" : undefined}><Users size={16} aria-hidden="true" /><span class="infra-nav-label">Teams</span></a></li>
          </ul>
        </div>
      {/if}
      {#if projectId}
        <div class="infra-nav-group">
          <p class="infra-caption">Werkzeuge</p>
          <ul>
            <li><a href={jobsHref} data-sveltekit-reload onclick={closeNavigation} aria-current={area === "jobs" ? "page" : undefined}><FileSpreadsheet size={16} aria-hidden="true" /><span class="infra-nav-label">Excel</span></a></li>
            <li><a href={planningHref + "&bereich=history"} data-sveltekit-reload onclick={closeNavigation} aria-current={area === "planning" && section === "history" ? "page" : undefined}><History size={16} aria-hidden="true" /><span class="infra-nav-label">Historie</span></a></li>
            <li><a href={profilesHref} data-sveltekit-reload onclick={closeNavigation} aria-current={area === "profiles" ? "page" : undefined}><ClipboardCheck size={16} aria-hidden="true" /><span class="infra-nav-label">GA-Planungsprüfung</span></a></li>
          </ul>
        </div>
      {/if}
    </nav>

    <div class="infra-sidebar-footer">
      <a class="infra-subscriptions" href="/abo" onclick={closeNavigation}><ReceiptText size={16} aria-hidden="true" /><span class="infra-nav-label">Abonnemente</span></a>
      {#if !compact.current}{@render account()}{/if}
    </div>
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
      aria-haspopup={compact.current ? "dialog" : undefined}
      onclick={toggleNavigation}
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
    {#if workspace}
      <div class="infra-header-tools">
        {#if projectId}<a class="infra-icon-button" href={jobsHref} aria-label="Aufträge" title="Aufträge"><ClipboardList size={17} aria-hidden="true" /></a>{/if}
        <NotificationBell />
      </div>
    {/if}
    {#if compact.current}{@render account()}{/if}
  </header>

  {#if compact.current}
    <dialog id={sidebarId} class="infra-drawer" aria-label="Arbeitsbereich" closedby="any">
      <div class="infra-drawer-content">{@render sidebar()}</div>
    </dialog>
  {:else}
    <aside id={sidebarId} class="infra-sidebar" aria-label="Arbeitsbereich">{@render sidebar()}</aside>
  {/if}

  <main class="infra-main" id="main-content" tabindex="-1">
    {#if signOutError}<p role="alert">{signOutError}</p>{/if}
    {@render children()}
  </main>
</div>
