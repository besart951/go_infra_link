<script lang="ts">
  import OrganizationDialog from "./OrganizationDialog.svelte";
  import { phaseRights, validateName, type CompanyRole, type Organization, type Phase, type PhaseRight } from "./session.svelte";
  let { session }: { session: Organization } = $props();
  type Mode = "role.create" | "role.update" | "role.archive" | "phase.create" | "phase.update" | "phase.delete";
  let mode = $state<Mode | null>(null);
  let target = $state.raw<CompanyRole | Phase>();
  let name = $state("");
  let rights = $state<Record<string,PhaseRight | "">>({});
  const titles: Record<Mode,string> = {
    "role.create": "Firmenrolle erstellen", "role.update": "Firmenrolle bearbeiten", "role.archive": "Firmenrolle archivieren",
    "phase.create": "Projektphase erstellen", "phase.update": "Projektphase umbenennen", "phase.delete": "Projektphase löschen",
  };
  let roleForm = $derived(mode === "role.create" || mode === "role.update");
  let destructive = $derived(mode === "role.archive" || mode === "phase.delete");
  function open(next: Mode, entry?: CompanyRole | Phase) {
    session.clear();
    target = entry;
    name = entry?.name ?? "";
    rights = entry && "rights" in entry ? {...entry.rights} : {};
    mode = next;
  }
  function close() { mode = null; session.error = ""; }
  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (!mode) return;
    const fields = destructive ? {} : {name: name.trim()};
    const permissions = roleForm ? {rights:Object.fromEntries(Object.entries(rights).filter(([,level]) => level))} : {};
    if (await session.submit({action:mode, id:target?.id, version:target?.version, ...fields, ...permissions},
      mode.startsWith("phase.") ? "Projektphasen aktualisiert." : "Firmenrollen aktualisiert.")) close();
  }
</script>

<section class="org-panel" aria-labelledby="company-roles">
  <div class="org-heading"><h2 id="company-roles">Firmenrollen</h2>
    {#if session.data?.canAdmin}<button type="button" onclick={() => open("role.create")}>Firmenrolle erstellen</button>{/if}
  </div>
  {#if !session.data?.roles.length}<p class="org-empty">Es sind keine Firmenrollen hinterlegt.</p>{/if}
  <ul class="org-list">
    {#each session.data?.roles ?? [] as role (role.id)}
      <li class="org-row">
        <div><h3>{role.name}{role.archived ? " · Archiviert" : ""}</h3>
          {#if session.data?.phases.length}
            {#each session.data.phases as phase (phase.id)}<p>{phase.name} · {phaseRights[role.rights?.[phase.id]] ?? "Kein Zugriff"}</p>{/each}
          {:else}<p>Keine Projektphasen hinterlegt.</p>{/if}
        </div>
        {#if session.data?.canAdmin && !role.archived}
          <div class="org-actions"><button class="secondary" type="button" onclick={() => open("role.update",role)}>Bearbeiten</button>
          <button class="secondary" type="button" onclick={() => open("role.archive",role)}>Archivieren</button></div>
        {/if}
      </li>
    {/each}
  </ul>
</section>
<section class="org-panel" aria-labelledby="company-phases">
  <div class="org-heading"><h2 id="company-phases">Projektphasen</h2>
    {#if session.data?.canAdmin}<button class="secondary" type="button" onclick={() => open("phase.create")}>Projektphase erstellen</button>{/if}
  </div>
  <ul class="org-list">
    {#each session.data?.phases ?? [] as phase (phase.id)}
      <li class="org-row"><div>{phase.name}</div>
        {#if session.data?.canAdmin}<div class="org-actions">
          <button type="button" class="secondary" onclick={() => open("phase.update",phase)}>Umbenennen</button>
          <button type="button" class="secondary" onclick={() => open("phase.delete",phase)}>Löschen</button>
        </div>{/if}
      </li>
    {:else}<li class="org-empty">Es sind keine Projektphasen hinterlegt.</li>{/each}
  </ul>
</section>

{#if mode}
  <OrganizationDialog title={titles[mode]} {session} {close}>
    <form onsubmit={save}>
      {#if destructive}
        <p>{mode === "role.archive" ? "Firmenrolle" : "Projektphase"} «{target?.name}» {mode === "role.archive" ? "archivieren" : "löschen"}?</p>
      {:else}
        <label>{roleForm ? "Rollenname" : "Phasenname"}<input required oninput={(event) => validateName(event.currentTarget, 160)} bind:value={name} aria-invalid={session.field === "name"} aria-describedby={session.field === "name" ? "organization-dialog-error" : undefined} /></label>
        {#if roleForm}
          <fieldset><legend>Rechte je Projektphase</legend>
            <div class="org-matrix">
              {#each session.data?.phases ?? [] as phase (phase.id)}
                <label>{phase.name}<select value={rights[phase.id] ?? ""} onchange={(event) =>
                  rights[phase.id] = event.currentTarget.value as PhaseRight | ""}>
                  <option value="">Kein Zugriff</option><option value="read">Lesen</option><option value="write">Bearbeiten</option>
                </select></label>
              {:else}<p class="org-help">Erstellen Sie eine Projektphase, um Rechte zu vergeben.</p>{/each}
            </div>
          </fieldset>
        {/if}
      {/if}
      <div class="org-actions"><button class="secondary" type="button" onclick={close} disabled={session.busy}>Abbrechen</button>
        <button type="submit" disabled={session.busy}>{destructive ? titles[mode] : "Speichern"}</button>
      </div>
    </form>
  </OrganizationDialog>
{/if}
