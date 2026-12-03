<script lang="ts">
  import Sheet from "$lib/workspace/Sheet.svelte";
  import type { Workspace } from "$lib/workspace/api";
  import type { CompanyTemplate } from "$lib/templates/session.svelte";

  let { workspace }: { workspace: Workspace } = $props();
  let open = $state(false);
  let name = $state("");
  let templates = $state.raw<CompanyTemplate[]>([]);
  let chosen = $state<string[]>([]);
  let busy = $state(false);
  let message = $state("");
  let operation: string | undefined;
  // The command runs in the context of a project the person can already open.
  let context = $derived(workspace.projectId || workspace.projects[0]?.id || "");

  async function show() {
    open = true;
    name = "";
    chosen = [];
    message = "";
    operation = undefined;
    const response = await fetch("/api/templates?tenant=" + encodeURIComponent(workspace.tenantId), { cache: "no-store" });
    if (response.ok) templates = (await response.json()).templates;
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (busy || !context) return;
    busy = true;
    message = "";
    operation ??= crypto.randomUUID();
    try {
      const response = await fetch("/api/projects/" + encodeURIComponent(context) + "/planning", {
        method: "POST",
        mode: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action: "project.create", name: name.trim(), templateIds: chosen, operationId: operation }),
      });
      if (response.ok) {
        const created: { id: string } = await response.json();
        window.location.assign("/planung?project=" + encodeURIComponent(created.id));
        return;
      }
      if (response.status < 500) operation = undefined;
      message =
        response.status === 403
          ? "Projekte erstellen Firmenadministratoren."
          : response.status === 422 || response.status === 400
            ? "Prüfen Sie den Projektnamen."
            : "Das Projekt konnte nicht erstellt werden.";
    } catch {
      message = "Das Projekt konnte nicht erstellt werden. Prüfen Sie Ihre Verbindung.";
    } finally {
      busy = false;
    }
  }
</script>

{#if context}
  <button type="button" onclick={show}>Projekt erstellen</button>
{/if}
{#if open}
  <Sheet title="Projekt erstellen" {busy} close={() => (open = false)}>
    <form class="planning-form" method="post" aria-label="Projekt erstellen" onsubmit={submit}>
      <label for="new-project-name">Projektname</label>
      <!-- svelte-ignore a11y_autofocus -->
      <input id="new-project-name" required maxlength="160" bind:value={name} autofocus oninput={() => (operation = undefined)} />
      {#if templates.length}
        <fieldset class="project-templates">
          <legend>Objektvorlagen übernehmen (optional)</legend>
          {#each templates as item (item.id)}
            <label><input type="checkbox" value={item.id} bind:group={chosen} onchange={() => (operation = undefined)} /> {item.name} · Version {item.activeVersion}</label>
          {/each}
        </fieldset>
      {/if}
      <p class="hint">Beteiligte laden Sie danach im Reiter «Beteiligte» ein.</p>
      <p role="status" class="planning-status">{message}</p>
      <div class="planning-actions">
        <button type="submit" disabled={busy}>Projekt erstellen</button>
        <button class="secondary" type="button" disabled={busy} onclick={() => (open = false)}>Abbrechen</button>
      </div>
    </form>
  </Sheet>
{/if}

<style>
  .project-templates {
    display: grid;
    gap: 0.375rem;
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 0.75rem;
  }
</style>
