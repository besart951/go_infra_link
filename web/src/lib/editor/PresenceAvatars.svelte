<script lang="ts">
  import type { PresencePerson } from "./session.svelte";

  let { people, placeOf }: { people: PresencePerson[]; placeOf: (location: string) => string } = $props();
  const visible = 5;
  let shown = $derived(people.slice(0, visible));
  let more = $derived(people.slice(visible));
  const initials = (email: string) =>
    email.split("@")[0].split(/[._-]/).slice(0, 2).map((part) => part[0]?.toUpperCase() ?? "").join("") || "?";
</script>

{#if people.length}
  <ul class="presence-avatars" aria-label="Gerade im Projekt">
    {#each shown as person (person.id)}
      {@const place = placeOf(person.location)}
      <li title={person.email + " · " + place}>
        <span aria-hidden="true">{initials(person.email)}</span>
        <span class="infra-visually-hidden">{person.email}, {place}</span>
      </li>
    {/each}
    {#if more.length}
      <li class="presence-more" title={more.map((person) => person.email).join(", ")}>
        <span aria-hidden="true">+{more.length}</span>
        <span class="infra-visually-hidden">und {more.length} weitere</span>
      </li>
    {/if}
  </ul>
{/if}

<style>
  .presence-avatars {
    display: inline-flex;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: inline-grid;
    place-items: center;
    inline-size: 1.75rem;
    block-size: 1.75rem;
    border: 2px solid var(--surface);
    border-radius: 50%;
    background: var(--recessed, var(--border));
    color: var(--foreground);
    font-size: 0.6875rem;
    font-weight: 600;
  }
  li + li {
    margin-inline-start: -0.375rem;
  }
  .presence-more {
    background: var(--surface);
    color: var(--muted);
  }
</style>
