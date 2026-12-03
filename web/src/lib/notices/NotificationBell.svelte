<script lang="ts">
  import Bell from "@lucide/svelte/icons/bell";
  import { readInbox } from "./api";

  let unread = $state(0);
  let label = $derived(unread ? `Benachrichtigungen, ${unread} ungelesen` : "Benachrichtigungen");

  // Polls slowly and refreshes when the tab returns or the page changed the inbox.
  function watch(_: HTMLElement) {
    const life = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const load = async () => {
      clearTimeout(timer);
      if (document.hidden) return;
      try {
        unread = (await readInbox(life.signal)).unread;
      } catch {
        // The count is a hint; the page itself reports errors.
      }
      if (!life.signal.aborted) timer = setTimeout(load, 30_000);
    };
    void load();
    document.addEventListener("visibilitychange", load, { signal: life.signal });
    addEventListener("infralink:inbox", load, { signal: life.signal });
    return () => {
      life.abort();
      clearTimeout(timer);
    };
  }
</script>

<a class="infra-icon-button notification-bell" href="/benachrichtigungen" data-sveltekit-reload aria-label={label} title={label} {@attach watch}>
  <Bell size={17} aria-hidden="true" />
  {#if unread}<span class="notification-count" aria-hidden="true">{unread > 99 ? "99+" : unread}</span>{/if}
</a>

<style>
  .notification-bell {
    position: relative;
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
</style>
