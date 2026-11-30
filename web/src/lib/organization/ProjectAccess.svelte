<script lang="ts">
  import {roleNames} from "$lib/workspace/api";
  import OrganizationDialog from "./OrganizationDialog.svelte";
  import type { Assignment, Organization, ProjectAccess, SeatPreview } from "./session.svelte";
  let { session, project }: {session: Organization; project: ProjectAccess} = $props();
  type Member = ProjectAccess["members"][number];
  let mode = $state<"phase" | "assign" | "remove" | null>(null);
  let phaseId = $state("");
  let kind = $state<"person" | "team">("person");
  let personId = $state("");
  let teamId = $state("");
  let accessRole = $state<"reader" | "editor">("reader");
  let custom = $state(false);
  let roleIds = $state<string[]>([]);
  let editing = $state(false);
  let hadArchived = $state(false);
  let preview = $state.raw<{key:string; seats:SeatPreview}>();
  let assignment: Assignment = $derived({
    ...(kind === "person" ? {personId} : {teamId}), accessRole, roleIds:custom ? [...roleIds].sort() : null,
  });
  let target = $derived(kind === "person" ? personId : teamId);
  let key = $derived(JSON.stringify(assignment));
  let seats = $derived(preview?.key === key ? preview.seats : undefined);
  let enough = $derived(seats && (seats.availableSeats === null || seats.additionalSeats <= seats.availableSeats));
  let candidates = $derived(session.data?.people.filter((person) => person.id !== session.selfId &&
    !project.members.some((member) => member.personId === person.id)) ?? []);
  function roleList(member:Member) {
    if (member.roleIds === null) return "Standardzugriff";
    if (member.roleIds.length === 0) return "Keine Phasenrechte";
    return member.roleIds.map((id) => session.data?.roles.find((role) => role.id === id)?.name ?? "Archivierte Firmenrolle").join(", ");
  }
  function open(next: NonNullable<typeof mode>, member?: Member) {
    session.clear();
    editing = !!member;
    preview = undefined;
    phaseId = project.phaseId ?? "";
    kind = "person"; personId = member?.personId ?? ""; teamId = "";
    accessRole = member?.role === "editor" ? "editor" : "reader";
    custom = member ? member.roleIds !== null : false;
    const activeIds = new Set(session.data?.roles.filter((role) => !role.archived).map((role) => role.id));
    roleIds = member?.roleIds?.filter((id) => activeIds.has(id)) ?? [];
    hadArchived = !!member?.roleIds?.some((id) => !activeIds.has(id));
    mode = next;
  }
  function close() { mode = null; session.error = ""; }
  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (!project.canManage) return;
    if (mode === "assign" && !seats) {
      const requestKey = key;
      const value = await session.submit({action:"project.preview", ...assignment}, "");
      if (value && value !== true && requestKey === key) preview = {key:requestKey,seats:value};
      return;
    }
    if (mode === "assign" && !enough) return;
    const payload = mode === "phase" ? {action:"project.phase", phaseId} :
      mode === "remove" ? {action:"project.remove", personId} : {action:"project.assign", ...assignment};
    if (await session.submit(payload, "Projektzugriff aktualisiert.")) close();
    else preview = undefined;
  }
</script>

<section class="org-panel" aria-labelledby="current-phase">
  <div class="org-heading"><h2 id="current-phase">Aktive Projektphase</h2>
    {#if project.canManage}<button class="secondary" type="button" onclick={() => open("phase")}>Projektphase ändern</button>{/if}
  </div>
  <p>{project.phaseName ?? session.data?.phases.find((phase) => phase.id === project.phaseId)?.name ?? (project.phaseId ? "Eine Projektphase ist zugeordnet." : "Keine Projektphase zugeordnet")}</p>
</section>
<section class="org-panel" aria-labelledby="project-members">
  <div class="org-heading"><h2 id="project-members">Projektbeteiligte</h2>
    {#if project.canManage}<button type="button" onclick={() => open("assign")}>Person oder Team zuordnen</button>{/if}
  </div>
  {#if project.canManage}
    <ul class="org-list">
      {#each project.members as member (member.personId)}
        <li class="org-row">
          <div>{session.person(member.personId)}<p>{roleNames[member.role]} · {roleList(member)}</p></div>
          {#if member.role !== "owner" && member.personId !== session.selfId}
            <div class="org-actions">
              <button type="button" class="secondary" onclick={() => open("assign",member)}>Zugriff bearbeiten</button>
              <button type="button" class="secondary" onclick={() => open("remove",member)}>Entfernen</button>
            </div>
          {/if}
        </li>
      {:else}<li class="org-empty">Diesem Projekt sind keine Personen zugeordnet.</li>{/each}
    </ul>
  {:else}<p class="org-empty">Die Projektverantwortlichen verwalten die Beteiligten und deren Zugriff.</p>{/if}
</section>

{#if mode && project.canManage}
  <OrganizationDialog title={mode === "phase" ? "Projektphase ändern" : mode === "remove" ? "Projektzugriff entfernen" :
    editing ? "Zugriff bearbeiten" : "Person oder Team zuordnen"} {session} {close}>
    <form onsubmit={save}>
      {#if mode === "phase"}
        <label>Projektphase<select required bind:value={phaseId}>
          <option disabled value="">Projektphase wählen</option>
          {#each session.data?.phases ?? [] as phase (phase.id)}<option value={phase.id}>{phase.name}</option>{/each}
        </select></label>
      {:else if mode === "remove"}
        <p>Den Projektzugriff von {session.person(personId)} entfernen?</p>
      {:else}
        {#if editing}<p>{session.person(personId)}</p>
        {:else}
          <label>Zuordnung für<select bind:value={kind}><option value="person">Person</option><option value="team">Team</option></select></label>
          {#if kind === "person"}
            <label>Person<select bind:value={personId} required><option value="" disabled>Person wählen</option>
              {#each candidates as person (person.id)}<option value={person.id}>{person.email}</option>{/each}
            </select></label>
            {#if !candidates.length}<p class="org-help">Alle verfügbaren Personen sind bereits zugeordnet.</p>{/if}
          {:else}
            <label>Team<select bind:value={teamId} required><option value="" disabled>Team wählen</option>
              {#each session.data?.teams ?? [] as team (team.id)}<option value={team.id}>{team.name}</option>{/each}
            </select></label>
            <p class="org-help">Die Zuordnung gilt für die aktuellen Teammitglieder.</p>
          {/if}
        {/if}
        <label>Projektzugriff<select bind:value={accessRole}><option value="reader">Lesen</option><option value="editor">Bearbeiten</option></select></label>
        <label>Phasenrechte<select bind:value={custom}>
          <option value={false}>Standardzugriff übernehmen</option><option value={true}>Auf Firmenrollen beschränken</option>
        </select></label>
        {#if custom}<fieldset><legend>Firmenrollen</legend>
          {#each session.data?.roles.filter((role) => !role.archived) ?? [] as role (role.id)}
            <label class="org-choice"><input type="checkbox" value={role.id} bind:group={roleIds} />{role.name}</label>
          {/each}
          {#if hadArchived}<p class="org-help">Archivierte Firmenrollen entfallen beim Speichern.</p>{/if}
          <p class="org-help">Ohne ausgewählte Firmenrolle erhält die Person keine Phasenrechte.</p>
        </fieldset>{/if}
        {#if seats}
          <div class="org-preview" role="status">
            <p>Zusätzlich benötigte Bearbeitungssitze: {seats.additionalSeats}.</p>
            <p>{seats.availableSeats === null ? "Kein Sitzplatzlimit." : "Verfügbare Bearbeitungssitze: " + seats.availableSeats + "."}</p>
            {#if !enough}<p>Es fehlen freie Sitze. Wählen Sie Lesezugriff oder passen Sie das Abo an.</p>{/if}
          </div>
        {/if}
      {/if}
      <div class="org-actions"><button class="secondary" type="button" onclick={close} disabled={session.busy}>Abbrechen</button>
        <button type="submit" disabled={session.busy || (mode === "assign" && (!target || (!!seats && !enough)))}>
          {mode === "assign" ? (seats ? "Zuordnung speichern" : "Sitzplätze prüfen") : mode === "remove" ? "Zugriff entfernen" : "Speichern"}
        </button>
      </div>
    </form>
  </OrganizationDialog>
{/if}
