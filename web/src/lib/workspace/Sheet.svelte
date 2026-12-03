<script lang="ts">
  import type { Snippet } from "svelte";
  import X from "@lucide/svelte/icons/x";

  let {
    title,
    busy = false,
    close,
    children,
  }: { title: string; busy?: boolean; close: () => void; children: Snippet } = $props();
  const titleId = $props.id();

  // A modal dialog makes the page inert and returns focus to the invoker on close.
  function open(element: HTMLDialogElement) {
    element.showModal();
    return () => element.close();
  }
</script>

<dialog
  {@attach open}
  class="infra-sheet"
  aria-labelledby={titleId}
  oncancel={(event) => {
    event.preventDefault();
    if (!busy) close();
  }}
>
  <div class="infra-sheet-heading">
    <h1 id={titleId}>{title}</h1>
    <button class="infra-icon-button" type="button" aria-label="Schliessen" title="Schliessen" disabled={busy} onclick={close}><X size={17} aria-hidden="true" /></button>
  </div>
  {@render children()}
</dialog>
