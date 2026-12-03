<script lang="ts">
  import Sheet from "$lib/workspace/Sheet.svelte";
  import type { Workspace } from "$lib/workspace/api";
  import type { CompanyTemplate } from "$lib/templates/session.svelte";

  let { workspace }: { workspace: Workspace } = $props();
  let open = $state(false);
  let name = $state("");
  let templates = $state.raw<CompanyTemplate[]>([]);
  let chosen = $state<string[]>([]);
  let phaseId = $state("");
  let phases = $state.raw<{ id: string; name: string }[]>([]);
  let people = $state.raw<{ id: string; email: string }[]>([]);
  let roles = $state<Record<string, "" | "reader" | "editor">>({});
  let busy = $state(false);
  let createdHref = $state("");
  let message = $state("");
  let operation: string | undefined;
  // The command runs in the context of a project the person can already open.
  let context = $derived(workspace.projectId || workspace.projects[0]?.id || "");

  async function show() {
    open = true;
    createdHref = "";
    name = "";
    chosen = [];
    message = "";
    operation = undefined;
    phaseId = "";
    roles = {};
    const tenant = encodeURIComponent(workspace.tenantId);
    const [library, directory] = await Promise.all([
      fetch("/api/templates?tenant=" + tenant, { cache: "no-store" }),
      fetch("/api/organization?tenant=" + tenant, { cache: "no-store" }),
    ]);
    if (library.ok) templates = (await library.json()).templates;
    if (directory.ok) {
      const data = await directory.json();
      phases = data.phases ?? [];
      people = (data.people ?? []).filter((person: { email: string }) => person.email !== workspace.email);
    }
  }

  // Phase and participants use the existing organization commands once the project exists.
  async function complete(projectId: string) {
    const url = "/api/organization?" + new URLSearchParams({ tenant: workspace.tenantId, project: projectId });
    const commands: object[] = [];
    if (phaseId) commands.push({ action: "project.phase", phaseId });
    for (const [personId, accessRole] of Object.entries(roles))
      if (accessRole) commands.push({ action: "project.assign", personId, accessRole, roleIds: null });
    let failed = 0;
    for (const command of commands) {
      const response = await fetch(url, {
        method: "POST",
        mode: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(command),
      }).catch(() => null);
      if (!response?.ok) failed++;
    }
    return failed;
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
        const target = "/planung?project=" + encodeURIComponent(created.id);
        if ((await complete(created.id)) === 0) {
          window.location.assign(target);
          return;
        }
        createdHref = target;
        message = "Das Projekt ist erstellt. Phase oder Beteiligte konnten nicht vollständig gespeichert werden; prüfen Sie den Reiter «Beteiligte».";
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
      {#if phases.length}
        <label for="new-project-phase">Projektphase (optional)</label>
        <select id="new-project-phase" bind:value={phaseId}>
          <option value="">Keine</option>
          {#each phases as phase (phase.id)}<option value={phase.id}>{phase.name}</option>{/each}
        </select>
      {/if}
      {#if templates.length}
        <fieldset class="project-templates">
          <legend>Objektvorlagen übernehmen (optional)</legend>
          {#each templates as item (item.id)}
            <label><input type="checkbox" value={item.id} bind:group={chosen} onchange={() => (operation = undefined)} /> {item.name} · Version {item.activeVersion}</label>
          {/each}
        </fieldset>
      {/if}
      {#if people.length}
        <fieldset class="project-templates">
          <legend>Beteiligte (optional)</legend>
          {#each people as person (person.id)}
            <label class="project-person">{person.email}
              <select value={roles[person.id] ?? ""} onchange={(event) => (roles[person.id] = event.currentTarget.value as "" | "reader" | "editor")}>
                <option value="">Nicht beteiligt</option>
                <option value="reader">Lesen</option>
                <option value="editor">Bearbeiten</option>
              </select>
            </label>
          {/each}
        </fieldset>
      {/if}
      <p class="hint">Externe Personen laden Sie danach im Reiter «Beteiligte» ein.</p>
      <p role="status" class="planning-status">{message}</p>
      {#if createdHref}<a href={createdHref}>Zum neuen Projekt</a>{/if}
      <div class="planning-actions">
        <button type="submit" disabled={busy || !!createdHref}>Projekt erstellen</button>
        <button class="secondary" type="button" disabled={busy} onclick={() => (open = false)}>Abbrechen</button>
      </div>
    </form>
  </Sheet>
{/if}

<style>
  .project-person {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.25rem 0.75rem;
    overflow-wrap: anywhere;
  }
  .project-templates {
    display: grid;
    gap: 0.375rem;
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 0.75rem;
  }
</style>
