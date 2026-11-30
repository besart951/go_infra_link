<script lang="ts">
  import { tick } from "svelte";
  import { page } from "$app/state";
  import { replaceState } from "$app/navigation";
  import { validation } from "./model";
  import type { ProjectSession } from "./session.svelte";

  let { session }: { session: ProjectSession } = $props();
  let open = $state(false);
  let templateId = $state("");
  let designation = $state("");
  let pending = $state(false);
  let message = $state("");
  let profileOpen = $state(false);
  let profilePreview = $state.raw<Awaited<ReturnType<ProjectSession["readProfileTemplate"]>>>();
  const profile = $derived(page.url.searchParams.get("gaProfil") ?? "");
  const profileTemplate = $derived(page.url.searchParams.get("gaVorlage") ?? "");
  const profileVersion = $derived(page.url.searchParams.get("gaVersion") ?? "");
  const hasProfile = $derived(/^[a-z0-9-]{1,80}$/.test(profile) && /^[a-z0-9-]{1,80}$/.test(profileTemplate) && /^[1-9][0-9]{0,8}$/.test(profileVersion));

  async function openProfile() {
    if (pending || session.locked) return;
    pending = true;
    profileOpen = true;
    open = false;
    designation = "";
    message = "";
    try {
      profilePreview = await session.readProfileTemplate(profile, profileTemplate, profileVersion);
      await tick();
      document.getElementById("editor-assistant-profile-designation")?.focus();
    } catch {
      message = "Die ausgewählte GA-Vorlagenversion ist für dieses Projekt nicht verfügbar.";
    } finally {
      pending = false;
    }
  }

  async function applyProfile(event: SubmitEvent) {
    event.preventDefault();
    if (pending || session.locked || !profilePreview) return;
    message = validation("designation", designation);
    if (message) {
      document.getElementById("editor-assistant-profile-designation")?.focus();
      return;
    }
    const id = session.addTemplateDraft(profilePreview, designation);
    if (!id) return;
    profileOpen = false;
    profilePreview = undefined;
    const url = new URL(page.url);
    for (const key of ["gaProfil", "gaVorlage", "gaVersion"]) url.searchParams.delete(key);
    replaceState(url, page.state);
    await tick();
    document.getElementById("cell-" + id + "-designation")?.focus();
  }

  async function toggle() {
    open = !open;
    if (!open) return;
    profileOpen = false;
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

{#if hasProfile}
  <div class="create-row">
    {#if !profileOpen}
      <button id="editor-assistant-profile" class="secondary" type="button" onclick={openProfile} disabled={pending || session.locked}>GA-Vorlage prüfen</button>
    {:else}
      <section class="workspace-panel" aria-label="GA-Vorlagenentwurf">
        {#if pending}<p role="status">GA-Vorlage wird geladen …</p>{/if}
        {#if profilePreview}
          <h3>{profilePreview.name} · Version {profilePreview.revision}</h3>
          <ul>
            {#each profilePreview.children as point (`${point.softwareType ?? ""}:${point.softwareNumber ?? ""}`)}
              <li>{point.softwareType} {point.softwareNumber} · {point.fixedText}</li>
            {/each}
          </ul>
          <form onsubmit={applyProfile}>
            <label for="editor-assistant-profile-designation">Kennzeichen des neuen Feldgeräts</label>
            <input id="editor-assistant-profile-designation" bind:value={designation} required maxlength="160" />
            <button type="submit" disabled={pending || session.locked}>GA-Vorlage als Entwurf laden</button>
          </form>
        {/if}
        <p role="status">{message}</p>
        <button class="secondary" type="button" disabled={pending} onclick={async () => {
          profileOpen = false;
          profilePreview = undefined;
          await tick();
          document.getElementById("editor-assistant-profile")?.focus();
        }}>Abbrechen</button>
      </section>
    {/if}
  </div>
{/if}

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
