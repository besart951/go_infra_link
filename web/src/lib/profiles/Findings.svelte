<script lang="ts">
  import { findingLink, type Finding, type Rule } from "./model";
  let { project, rule, findings }: { project: string; rule: Rule; findings: Finding[] } = $props();
  let open = $state(false);
  let page = $state(0);
  const size = 30;
  const range = $derived(findings.slice(page * size, (page + 1) * size));
</script>

<details ontoggle={(event) => open = event.currentTarget.open} class="ga-finding-group">
  <summary>{rule.title} <span>{findings.length}</span></summary>
  {#if open}
    <ul>
      {#each range as finding, index (index)}
        <li>
          <div><strong>{finding.target}</strong><p>{finding.detail}</p></div>
          <a href={findingLink(project, finding)} data-sveltekit-reload aria-label={"Datensatz öffnen für " + finding.target}>Datensatz öffnen</a>
        </li>
      {/each}
    </ul>
    {#if findings.length > size}
      <div class="ga-page-actions">
        <button type="button" class="secondary" disabled={page === 0} onclick={() => page--}>Zurück</button>
        <span role="status">{page * size + 1}–{Math.min((page + 1) * size, findings.length)} von {findings.length}</span>
        <button type="button" class="secondary" disabled={(page + 1) * size >= findings.length} onclick={() => page++}>Weiter</button>
      </div>
    {/if}
  {/if}
</details>
