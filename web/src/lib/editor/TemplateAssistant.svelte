<script lang="ts">
  import { tick } from "svelte";
  import { validation } from "./model";
  import type { ProjectSession } from "./session.svelte";

  let { session }: { session: ProjectSession } = $props();
  let open = $state(false);
  let templateId = $state("");
  let designation = $state("");
  let pending = $state(false);
  let message = $state("");
  async function toggle() {
    open = !open;
    if (!open) return;
    templateId = session.planning.templates[0]?.id ?? "";
    designation = "";
    message = "";
    await tick();
    document.getElementById("editor-assistant-template")?.focus();
  }

  async function useTemplate(event: SubmitEvent) {
    event.preventDefault();
    if (pending || session.locked) return;
    const template = session.planning.templates.find((item) => item.id === templateId);
    if (!template) return;
    message = validation("designation", designation);
    if (message) {
      document.getElementById("editor-assistant-designation")?.focus();
      return;
    }
    pending = true;
    try {
      const id = await session.useTemplate(template, designation);
      if (id) {
        open = false;
        await tick();
        (document.getElementById("cell-" + id + "-designation") ??
          document.getElementById("editor-assistant-toggle"))?.focus();
      }
    } catch {
      message = "Die Vorlage konnte nicht geladen werden.";
    } finally {
      pending = false;
    }
  }
</script>

{#if session.planning.templates.length}
  <div class="create-row">
    <button id="editor-assistant-toggle" class="secondary" type="button" aria-expanded={open}
      aria-controls={open ? "editor-assistant" : undefined} onclick={toggle} disabled={pending || session.locked}>
      Vorlagenassistent
    </button>
    {#if open}
      <form id="editor-assistant" class="workspace-panel" onsubmit={useTemplate}>
        <label for="editor-assistant-template">Vorlagenversion</label>
        <select id="editor-assistant-template" bind:value={templateId} disabled={pending}>
          {#each session.planning.templates as template (template.id)}
            <option value={template.id}>{template.name} · Version {template.version}</option>
          {/each}
        </select>
        <label for="editor-assistant-designation">Kennzeichen des neuen Feldgeräts</label>
        <input id="editor-assistant-designation" bind:value={designation} readonly={pending} required />
        <button type="submit" disabled={pending || session.locked}>Vorlage als Entwurf laden</button>
        <p role="status">{message}</p>
      </form>
    {/if}
  </div>
{/if}
