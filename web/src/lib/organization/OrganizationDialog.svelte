<script lang="ts">
  import { type Snippet } from "svelte";
  import X from "@lucide/svelte/icons/x";
  import type { Organization } from "./session.svelte";
  let { title, session, close, children }: {
    title: string; session: Organization; close: () => void; children: Snippet;
  } = $props();
  const titleId = $props.id();
  function openDialog(element: HTMLDialogElement) {
    const lastFocus = document.activeElement;
    element.showModal();
    return () => {
      element.close();
      queueMicrotask(() => {
        if (lastFocus instanceof HTMLElement && lastFocus.isConnected) lastFocus.focus();
        else document.querySelector<HTMLElement>("#main-content")?.focus();
      });
    };
  }
</script>

<dialog {@attach openDialog} class="org-dialog" aria-labelledby={titleId}
  oncancel={(event) => { event.preventDefault(); if (!session.busy) close(); }}>
  <div class="org-dialog-heading">
    <h2 id={titleId}>{title}</h2>
    <button class="infra-icon-button" type="button" aria-label="Schliessen" disabled={session.busy} onclick={close}><X size={17} aria-hidden="true" /></button>
  </div>
  {#if session.error}<p id="organization-dialog-error" role="alert" class="org-error">{session.error}</p>{/if}
  {@render children()}
</dialog>
