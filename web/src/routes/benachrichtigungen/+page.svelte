<script lang="ts">
  import { onMount } from "svelte";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";
  import "$lib/workspace/workspace.css";
  import "$lib/planning/planning.css";
  import Bell from "@lucide/svelte/icons/bell";
  import WorkspaceShell from "$lib/workspace/WorkspaceShell.svelte";
  import { readWorkspace, WorkspaceError, type Workspace } from "$lib/workspace/api";
  import { describe, inboxChanged, markRead, noticeHref, readInbox, NoticeError, type Inbox } from "$lib/notices/api";

  let workspace = $state.raw<Workspace | null>(null);
  let inbox = $state.raw<Inbox>({ unread: 0, notices: [] });
  let phase = $state<"loading" | "ready" | "signed-out" | "error">("loading");
  let busy = $state(false);
  let issue = $state("");
  let notice = $state("");
  const formatDate = (text: string) =>
    new Intl.DateTimeFormat("de-CH", { dateStyle: "short", timeStyle: "short" }).format(new Date(text));

  async function load() {
    try {
      [workspace, inbox] = await Promise.all([readWorkspace(), readInbox()]);
      phase = "ready";
    } catch (error) {
      const status = error instanceof WorkspaceError || error instanceof NoticeError ? error.status : 0;
      phase = status === 401 || status === 403 ? "signed-out" : "error";
    }
  }
  async function read(ids: string[]) {
    if (busy) return;
    busy = true;
    issue = "";
    try {
      await markRead(ids);
      inbox = await readInbox();
      notice = ids.length ? "Als gelesen markiert." : "Alle Benachrichtigungen sind gelesen.";
      inboxChanged();
    } catch {
      issue = "Der Lesestatus konnte nicht gespeichert werden.";
    } finally {
      busy = false;
    }
  }
  onMount(() => {
    void load();
  });
</script>

<svelte:head><title>Benachrichtigungen · InfraLink</title></svelte:head>
<div class="workspace planning">
  <WorkspaceShell area="notices" title="Benachrichtigungen" {workspace} projectId={workspace?.projectId}>
    <div class="infra-page-heading">
      <div>
        <h1><Bell size={22} aria-hidden="true" />Benachrichtigungen</h1>
        {#if phase === "ready"}<p>{inbox.unread ? `${inbox.unread} ungelesen` : "Alles gelesen"}</p>{/if}
      </div>
      {#if phase === "ready" && inbox.unread}
        <button type="button" class="secondary" disabled={busy} onclick={() => read([])}>Alle als gelesen markieren</button>
      {/if}
    </div>
    <p class="live-notice" role="status">{notice}</p>
    {#if issue}<p role="alert">{issue}</p>{/if}
    {#if phase === "loading"}<p role="status">Benachrichtigungen werden geladen …</p>
    {:else if phase === "signed-out"}<p>Melden Sie sich an, um Ihre Benachrichtigungen zu sehen.</p><a href="/workspace">Zur Anmeldung</a>
    {:else if phase === "error"}<p role="alert">Die Benachrichtigungen konnten nicht geladen werden.</p>
      <button class="secondary" type="button" onclick={load}>Erneut laden</button>
    {:else if !inbox.notices.length}<p class="empty">Keine Benachrichtigungen.</p>
    {:else}
      <ul class="notices">
        {#each inbox.notices as item (item.id)}
          {@const href = noticeHref(item)}
          <li data-unread={!item.readAt}>
            <div class="notice-text">
              <strong>{describe(item)}</strong>
              <span>
                {#if href}<a {href} data-sveltekit-reload>{item.projectName}</a>{:else}Kein Zugriff mehr auf dieses Projekt{/if}
                · <time datetime={item.createdAt}>{formatDate(item.createdAt)}</time>
              </span>
            </div>
            {#if !item.readAt}
              <button type="button" class="secondary" disabled={busy} onclick={() => read([item.id])}
                aria-label={"Als gelesen markieren: " + describe(item)}>Als gelesen markieren</button>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
  </WorkspaceShell>
</div>

<style>
  .notices {
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
  }
  .notices li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 16px;
    padding: 12px 16px;
  }
  .notices li + li {
    border-top: 1px solid var(--border);
  }
  .notices li[data-unread="true"] {
    box-shadow: inset 3px 0 0 var(--primary, var(--foreground));
  }
  .notice-text {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .notice-text strong {
    font-size: 0.875rem;
    font-weight: 500;
    overflow-wrap: anywhere;
  }
  .notice-text span {
    color: var(--muted);
    font-size: 0.8125rem;
  }
  .notice-text time {
    font-variant-numeric: tabular-nums;
  }
  .notices li[data-unread="false"] strong {
    font-weight: 400;
    color: var(--muted);
  }
  .live-notice:empty {
    display: none;
  }
  .empty {
    color: var(--muted);
  }
  @media (pointer: coarse), (max-width: 760px) {
    .notices button {
      min-height: 44px;
    }
  }
</style>
