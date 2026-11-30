<script lang="ts">
  import OrganizationDialog from "./OrganizationDialog.svelte";
  import { teamRoles, validateName, type Organization, type Team, type TeamRole } from "./session.svelte";
  let { session }: { session: Organization } = $props();
  let mode = $state<"create" | "edit" | "member" | "remove" | "delete" | null>(null);
  let selected = $state.raw<Team>();
  let name = $state("");
  let description = $state("");
  let personId = $state("");
  let memberRole = $state<TeamRole>("member");
  let existing = $state(false);
  let eligible = $derived(session.data?.people.filter((person) =>
    !selected?.members.some((member) => member.personId === person.id)) ?? []);
  let owner = $derived(session.data?.canAdmin || selected?.myRole === "owner");
  let title = $derived(mode === "create" ? "Team erstellen" : mode === "edit" ? "Team bearbeiten" :
    mode === "member" ? (existing ? "Teamrolle ändern" : "Mitglied hinzufügen") :
    mode === "remove" ? "Mitglied entfernen" : "Team löschen");
  function open(next: NonNullable<typeof mode>, team?: Team, person?: {personId: string; role: TeamRole}) {
    session.clear();
    selected = team;
    name = team?.name ?? "";
    description = team?.description ?? "";
    personId = person?.personId ?? "";
    memberRole = person?.role ?? "member";
    existing = !!person;
    mode = next;
  }
  function close() { mode = null; session.error = ""; }
  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (!mode) return;
    const key = {id: selected?.id, version: selected?.version};
    const input = (mode === "edit" || mode === "create") ? {name: name.trim(), description: description.trim()} :
      mode === "member" ? {personId, teamRole: memberRole} : mode === "remove" ? {personId} : {};
    const action = mode === "edit" ? "update" : mode;
    const saved = await session.submit({action: "team." + action, ...key, ...input}, "Team aktualisiert.");
    if (saved) close();
  }
</script>

<section class="org-panel" aria-labelledby="teams-heading">
  <div class="org-heading">
    <h2 id="teams-heading">Teams</h2>
    {#if session.data?.canAdmin}<button type="button" onclick={() => open("create")}>Team erstellen</button>{/if}
  </div>
  {#if !session.data?.teams.length}<p class="org-empty">Es sind keine Teams für Sie sichtbar.</p>{/if}
  <div class="org-card-list">
    {#each session.data?.teams ?? [] as team (team.id)}
      {@const canOwn = session.data?.canAdmin || team.myRole === "owner"}
      {@const canEdit = canOwn || team.myRole === "manager"}
      <article aria-label={team.name}>
        <div class="org-row">
          <div><h3>{team.name}</h3>{#if team.description}<p>{team.description}</p>{/if}</div>
          {#if canEdit}
            <div class="org-actions">
              <button class="secondary" type="button" onclick={() => open("edit",team)}>Bearbeiten</button>
              {#if canOwn}<button class="secondary" type="button" onclick={() => open("delete",team)}>Löschen</button>{/if}
            </div>
          {/if}
        </div>
        <div class="org-heading">
          <span class="org-status">Mitglieder ({team.members.length})</span>
          {#if canEdit}<button class="secondary" type="button" onclick={() => open("member",team)}>Mitglied hinzufügen</button>{/if}
        </div>
        <ul class="org-list" aria-label={"Mitglieder von " + team.name}>
          {#each team.members as member (member.personId)}
            <li class="org-row">
              <div>{session.person(member.personId)}<p>{teamRoles[member.role]}</p></div>
              {#if canEdit && (canOwn || member.role !== "owner")}
                <div class="org-actions">
                  <button class="secondary" type="button" onclick={() => open("member",team,member)}>Teamrolle ändern</button>
                  <button class="secondary" type="button" onclick={() => open("remove",team,member)}>Entfernen</button>
                </div>
              {/if}
            </li>
          {/each}
        </ul>
      </article>
    {/each}
  </div>
</section>

{#if mode}
  <OrganizationDialog {title} {session} {close}>
    <form onsubmit={save}>
      {#if mode === "create" || mode === "edit"}
        <label>Teamname<input required oninput={(event) => validateName(event.currentTarget, 200)} bind:value={name} aria-invalid={session.field === "name"} aria-describedby={session.field === "name" ? "organization-dialog-error" : undefined} /></label>
        <label>Beschreibung<textarea bind:value={description} rows="3" oninput={(event) => event.currentTarget.setCustomValidity([...event.currentTarget.value].length > 10000 ? "Die Beschreibung darf höchstens 10 000 Zeichen enthalten." : "")} aria-invalid={session.field === "description"} aria-describedby={session.field === "description" ? "organization-dialog-error" : undefined}></textarea></label>
      {:else if mode === "member"}
        {#if existing}<p>{session.person(personId)}</p>
        {:else}<label>Person<select required bind:value={personId}>
          <option value="" disabled>Person wählen</option>
          {#each eligible as person (person.id)}<option value={person.id}>{person.email}</option>{/each}
        </select></label>
          {#if !eligible.length}<p class="org-help">Alle verfügbaren Personen sind bereits im Team.</p>{/if}
        {/if}
        <label>Teamrolle<select required bind:value={memberRole}>
          {#each Object.entries(teamRoles) as [value,label] (value)}
            {#if value !== "owner" || owner}<option {value}>{label}</option>{/if}
          {/each}
        </select></label>
      {:else if mode === "delete"}
        <p>Das Team «{selected?.name}» und seine Teammitgliedschaften werden gelöscht.</p>
      {:else}
        <p>{session.person(personId)} aus «{selected?.name}» entfernen?</p>
      {/if}
      <div class="org-actions">
        <button type="button" class="secondary" onclick={close} disabled={session.busy}>Abbrechen</button>
        <button type="submit" disabled={session.busy || (mode === "member" && !personId)}>
          {mode === "delete" ? "Team löschen" : mode === "remove" ? "Mitglied entfernen" : "Speichern"}
        </button>
      </div>
    </form>
  </OrganizationDialog>
{/if}
