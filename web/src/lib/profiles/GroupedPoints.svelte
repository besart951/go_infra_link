<script lang="ts">
  import type { Group } from "./model";

  let { group, show }: { group: Group; show: boolean } = $props();
  let opened = $state<boolean>();
  let page = $state(0);
  const limit = 30;
  const visible = $derived(opened ?? show);
  const points = $derived(group.points.slice(page * limit, (page + 1) * limit));
  const title = $props.id();

  function toggle(event: Event & { currentTarget: HTMLDetailsElement }) {
    opened = event.currentTarget.open;
  }
</script>

<details open={visible} ontoggle={toggle} class="ga-point-group">
  <summary>
    <strong id={title}>{group.name}</strong>
    <span>{group.points.length} {group.points.length === 1 ? "Datenpunkt" : "Datenpunkte"}</span>
  </summary>
  {#if visible}
    {#if points.length}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (Die Tabellenregion ist horizontal scrollbar.) -->
      <div class="ga-table-scroll" role="region" aria-labelledby={title} tabindex="0">
        <table aria-labelledby={title}>
          <thead><tr>
            <th scope="col">Kennzeichen</th>
            <th scope="col">Feldgerät und Datenpunkt</th>
            <th scope="col">Software</th>
            <th scope="col">Hardware</th>
            <th scope="col">GMS</th>
          </tr></thead>
          <tbody>
            {#each points as point (point.id)}
              <tr>
                <td class="ga-mono">{point.designation}</td>
                <td><strong>{point.text}</strong><small>{point.device}</small></td>
                <td class="ga-mono">{point.softwareType} {point.softwareNumber}</td>
                <td class="ga-mono">{point.hardwareType || "–"}{point.hardwareQuantity ? " · " + point.hardwareQuantity : ""}</td>
                <td>{point.gmsVisible === "true" ? "Sichtbar" : point.gmsVisible === "false" ? "Ausgeblendet" : "–"}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if group.points.length > limit}
        <div class="ga-page-actions">
          <button type="button" class="secondary" disabled={page === 0} onclick={() => page--}>Zurück</button>
          <span role="status">{page * limit + 1}–{Math.min((page + 1) * limit, group.points.length)} von {group.points.length}</span>
          <button type="button" class="secondary" disabled={(page + 1) * limit >= group.points.length} onclick={() => page++}>Weiter</button>
        </div>
      {/if}
    {:else}
      <p class="ga-empty">Für diese Anlage sind keine BACnet-Datenpunkte erfasst.</p>
    {/if}
  {/if}
</details>
