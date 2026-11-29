<script lang="ts">
  import { tick } from "svelte";
  import { createInvitation, WorkspaceError, type Role } from "./api";
  let { projectId, refreshAccess }: { projectId: string; refreshAccess: () => Promise<void> } = $props();

  let email = $state("");
  let role = $state<Exclude<Role, "owner">>("reader");
  let pending = $state(false);
  let invalidEmail = $state(false);
  let url = $state("");
  let message = $state("");

  async function invite(event: SubmitEvent) {
    event.preventDefault();
    if (pending) return;
    pending = true;
    url = "";
    message = "";
    try {
      url = await createInvitation(projectId, email.trim(), role);
      message = "Einladungslink erstellt.";
    } catch (error) {
      if (error instanceof WorkspaceError && (error.status === 401 || error.status === 403)) {
        message = "Die Berechtigung hat sich geändert.";
        await refreshAccess();
      } else if (error instanceof WorkspaceError && error.status === 422) {
        invalidEmail = true;
        pending = false;
        await tick();
        document.getElementById("invite-email")?.focus();
      } else {
        message = "Die Einladung konnte nicht erstellt werden. Bitte versuchen Sie es erneut.";
      }
    } finally {
      pending = false;
    }
  }

  function clearResult() {
    url = "";
    message = "";
  }

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(url);
      message = "Einladungslink kopiert.";
    } catch {
      const field = document.getElementById("invite-url");
      if (field instanceof HTMLInputElement) {
        field.focus();
        field.select();
      }
      message = "Bitte kopieren Sie den markierten Link.";
    }
  }
</script>

<section class="workspace-panel" aria-labelledby="invite-heading">
  <h2 id="invite-heading">Person einladen</h2>
  <form method="post" aria-labelledby="invite-heading" onsubmit={invite}>
    <label for="invite-email">E-Mail-Adresse (erforderlich)</label>
    <input
      id="invite-email" name="email" type="email" autocomplete="off" autocapitalize="none"
      spellcheck="false" required maxlength="254" bind:value={email} disabled={pending}
      aria-invalid={invalidEmail} aria-describedby={invalidEmail ? "invite-error" : undefined}
      oninvalid={() => invalidEmail = true}
      onblur={(event) => { if (event.currentTarget.value) invalidEmail = !event.currentTarget.validity.valid; }}
      oninput={(event) => { if (event.currentTarget.validity.valid) invalidEmail = false; clearResult(); }}
    />
    {#if invalidEmail}<p id="invite-error">Geben Sie eine gültige E-Mail-Adresse ein.</p>{/if}
    <label for="invite-role">Zugriff auf das Projekt</label>
    <select id="invite-role" name="role" bind:value={role} onchange={clearResult} disabled={pending}>
      <option value="reader">Lesen</option>
      <option value="editor">Bearbeiten</option>
    </select>
    <button type="submit" disabled={pending}>{pending ? "Wird erstellt …" : "Einladungslink erstellen"}</button>
  </form>
  <p role="status">{message}</p>
  {#if url}
    <label for="invite-url">Einladungslink</label>
    <div class="field-action">
      <input id="invite-url" type="text" readonly value={url} />
      <button type="button" class="secondary" onclick={copyLink}>Link kopieren</button>
    </div>
  {/if}
</section>
