<script lang="ts">
  import Bell from "@lucide/svelte/icons/bell";
  import { describe, noticeHref, readInbox, type Inbox } from "./api";

  const popoverId = $props.id();
  let inbox = $state.raw<Inbox>({ unread: 0, notices: [] });
  let failed = $state(false);
  let opened = $state(false);
  let request = 0;
  let label = $derived(inbox.unread ? `Benachrichtigungen, ${inbox.unread} ungelesen` : "Benachrichtigungen");
  let latest = $derived(inbox.notices.slice(0, 10));
  const formatDate = (text: string) =>
    new Intl.DateTimeFormat("de-CH", { dateStyle: "short", timeStyle: "short" }).format(new Date(text));

  // Only the newest answer counts; poll and opening the panel can overlap.
  async function load(signal?: AbortSignal) {
    const current = ++request;
    try {
      const next = await readInbox(signal);
      if (current !== request) return;
      inbox = next;
      failed = false;
    } catch {
      if (!signal?.aborted && current === request) failed = true;
    }
  }

  // Polls slowly and refreshes when the tab returns or the page changed the inbox.
  function watch(_: HTMLElement) {
    const life = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const run = async () => {
      clearTimeout(timer);
      if (document.hidden) return;
      await load(life.signal);
      if (!life.signal.aborted) timer = setTimeout(run, 30_000);
    };
    void run();
    document.addEventListener("visibilitychange", run, { signal: life.signal });
    addEventListener("infralink:inbox", run, { signal: life.signal });
    return () => {
      life.abort();
      clearTimeout(timer);
    };
  }
</script>

<button type="button" class="infra-icon-button notification-bell" popovertarget={popoverId} aria-label={label} title={label} {@attach watch}>
  <Bell size={17} aria-hidden="true" />
  {#if inbox.unread}<span class="notification-count" aria-hidden="true">{inbox.unread > 99 ? "99+" : inbox.unread}</span>{/if}
</button>
<div id={popoverId} class="notification-panel" popover role="dialog" aria-labelledby={popoverId + "-title"}
  ontoggle={(event) => {
    opened = event.newState === "open";
    if (opened) void load();
  }}>
  <p class="notification-title" id={popoverId + "-title"}>Benachrichtigungen</p>
  <!-- The list renders only while open, so the page holds each notice once. -->
  {#if opened && failed}<p class="notification-empty">Die Benachrichtigungen konnten nicht geladen werden.</p>
  {:else if opened && !latest.length}<p class="notification-empty">Keine Benachrichtigungen.</p>
  {:else if opened}
    <ul>
      {#each latest as item (item.id)}
        {@const href = noticeHref(item)}
        <li data-unread={!item.readAt}>
          {#if href}<a {href} data-sveltekit-reload>{describe(item)}</a>{:else}<span>{describe(item)}</span>{/if}
          <small>{item.projectName ?? "Kein Zugriff mehr auf dieses Projekt"} · <time datetime={item.createdAt}>{formatDate(item.createdAt)}</time></small>
        </li>
      {/each}
    </ul>
  {/if}
  <a class="notification-all" href="/benachrichtigungen" data-sveltekit-reload>Alle Benachrichtigungen</a>
</div>

<style>
  .notification-bell {
    position: relative;
    anchor-name: --notification-bell;
  }
  .notification-count {
    position: absolute;
    inset-block-start: 1px;
    inset-inline-end: 1px;
    min-inline-size: 1rem;
    padding-inline: 3px;
    border-radius: 0.5rem;
    background: var(--primary, var(--foreground));
    color: var(--background);
    font-size: 0.625rem;
    font-weight: 600;
    line-height: 1rem;
    text-align: center;
    font-variant-numeric: tabular-nums;
  }
  /* Opens below the bell where anchor positioning exists and centred elsewhere. */
  .notification-panel {
    position-anchor: --notification-bell;
    position-area: block-end span-inline-start;
    position-try-fallbacks: flip-inline;
    inline-size: min(22rem, calc(100vw - 1rem));
    max-block-size: min(28rem, 80dvh);
    overflow: auto;
    overscroll-behavior: contain;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    color: var(--foreground);
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.12);
  }
  @supports (position-area: block-end) {
    .notification-panel {
      margin: 4px 0 0;
    }
  }
  .notification-title {
    margin: 0;
    padding: 10px 14px;
    border-block-end: 1px solid var(--border);
    font-size: 0.875rem;
    font-weight: 600;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    gap: 2px;
    padding: 10px 14px;
    font-size: 0.875rem;
    overflow-wrap: anywhere;
  }
  li + li {
    border-block-start: 1px solid var(--border);
  }
  li[data-unread="true"] {
    box-shadow: inset 3px 0 0 var(--primary, var(--foreground));
  }
  small,
  .notification-empty {
    color: var(--muted);
    font-size: 0.8125rem;
  }
  .notification-empty {
    margin: 0;
    padding: 10px 14px;
  }
  .notification-all {
    display: block;
    padding: 10px 14px;
    border-block-start: 1px solid var(--border);
    font-size: 0.875rem;
    font-weight: 500;
  }
</style>
