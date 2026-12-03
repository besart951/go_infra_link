<script lang="ts">
  import Sheet from "$lib/workspace/Sheet.svelte";
  import type { EditorRow } from "./model";
  import type { ProjectSession } from "./session.svelte";

  let { session, devices }: { session: ProjectSession; devices: EditorRow[] } = $props();

  type Group = { key: string; systemId: string; partId: string; apparatId: string; label: string; rows: EditorRow[] };
  let open = $state(false);
  let groupKey = $state("");
  let chosen = $state<string[]>([]);
  let start = $state(1);
  let plan = $state.raw<{ row: EditorRow; before: string; after: string }[]>([]);
  let loading = $state(false);
  let message = $state("");
  let request = 0;

  const nameOf = (id: string) => session.planning.catalog.find((entry) => entry.id === id)?.name ?? "—";
  // Devices on the current page that already have a full placement, grouped like the number check on the server.
  let groups = $derived.by(() => {
    const out = new Map<string, Group>();
    for (const row of devices) {
      if (row.revision === 0) continue;
      const systemId = session.systemOf(row)?.id ?? "";
      const partId = session.value(row, "systemPartId");
      const apparatId = session.value(row, "apparatId");
      if (!systemId || !partId || !apparatId) continue;
      const key = [systemId, partId, apparatId].join(":");
      const group = out.get(key) ?? {
        key, systemId, partId, apparatId, rows: [],
        label: `${session.systemOf(row)?.name ?? "—"} · ${nameOf(partId)} · ${nameOf(apparatId)}`,
      };
      group.rows.push(row);
      out.set(key, group);
    }
    return [...out.values()];
  });
  let group = $derived(groups.find((item) => item.key === groupKey));

  // Part, apparat and number are detail fields; load them before grouping.
  async function show() {
    open = true;
    loading = true;
    await session.loadDeviceDetails();
    loading = false;
    groupKey = groups[0]?.key ?? "";
    chosen = groups[0]?.rows.map((row) => row.id) ?? [];
    start = 1;
    plan = [];
    message = groups.length ? "" : "Auf dieser Seite gibt es keine Geräte mit SPS-System, Anlagenteil und Apparat.";
  }
  // Any change of the inputs drops the plan and an answer still on its way.
  function invalidate() {
    request++;
    loading = false;
    plan = [];
  }
  function pick(key: string) {
    invalidate();
    groupKey = key;
    chosen = groups.find((item) => item.key === key)?.rows.map((row) => row.id) ?? [];
  }

  // New numbers: free numbers on the server plus the numbers the chosen devices
  // release, minus unsaved drafts; the server checks the final placement on save.
  async function preview() {
    if (!group || !chosen.length || start < 1 || start > 99) return;
    const current = ++request;
    loading = true;
    message = "";
    try {
      const rows = group.rows.filter((row) => chosen.includes(row.id));
      const taken = session.draftNumbers(group.systemId, group.partId, group.apparatId, chosen);
      const free = await session.freeNumbers(group.systemId, group.partId, group.apparatId, start, Math.min(99, rows.length + taken.size));
      // Saved numbers count as taken on the server; the chosen rows release them.
      const released = rows
        .flatMap((row) => [Number(row.values.number), Number(session.value(row, "number"))])
        .filter((n) => n >= start);
      const candidates = [...new Set([...free, ...released])].filter((n) => !taken.has(n) && n <= 99).sort((a, b) => a - b);
      if (current !== request) return;
      if (candidates.length < rows.length) {
        plan = [];
        message = "Ab dieser Startnummer sind nicht genug Nummern frei.";
        return;
      }
      const ordered = rows.toSorted((a, b) => Number(session.value(a, "number")) - Number(session.value(b, "number")));
      plan = ordered.map((row, index) => ({ row, before: session.value(row, "number") || "—", after: String(candidates[index]) }));
    } catch {
      if (current === request) message = "Die freien Nummern konnten nicht geladen werden.";
    } finally {
      if (current === request) loading = false;
    }
  }
  function apply(event: SubmitEvent) {
    event.preventDefault();
    if (!plan.length) return void preview();
    for (const item of plan) session.stage(item.row, "number", item.after);
    message = "";
    open = false;
  }
</script>

<div class="create-row">
  <button class="secondary" type="button" onclick={show} disabled={session.locked || !devices.length}>Nummern neu vergeben</button>
</div>
{#if open}
  <Sheet title="Nummern neu vergeben" close={() => (open = false)}>
    <form class="planning-form" method="post" aria-label="Nummern neu vergeben" onsubmit={apply}>
      <label for="renumber-group">Gruppe</label>
      <select id="renumber-group" value={groupKey} onchange={(event) => pick(event.currentTarget.value)}>
        {#each groups as item (item.key)}<option value={item.key}>{item.label}</option>{/each}
      </select>
      {#if group}
        <fieldset class="renumber-devices">
          <legend>Geräte auf dieser Seite</legend>
          {#each group.rows as row (row.id)}
            <label><input type="checkbox" value={row.id} bind:group={chosen} onchange={invalidate} />
              <span class="technical">{session.designation(row) || session.value(row, "name")}</span></label>
          {/each}
        </fieldset>
      {/if}
      <label for="renumber-start">Startnummer</label>
      <input id="renumber-start" type="number" min="1" max="99" bind:value={start} oninput={invalidate} required aria-describedby="renumber-hint" />
      <p class="hint" id="renumber-hint">Fortlaufend ab der Startnummer, belegte Nummern werden übersprungen.</p>
      <button class="secondary" type="button" disabled={loading || !chosen.length} onclick={preview}>Vorschau</button>
      {#if plan.length}
        <ul class="renumber-plan" aria-label="Neue Nummern">
          {#each plan as item (item.row.id)}<li><span class="technical">{session.designation(item.row) || session.value(item.row, "name")}</span>: {item.before} → {item.after}</li>{/each}
        </ul>
      {/if}
      <p role="status" class="planning-status">{loading ? "Freie Nummern werden geladen …" : message}</p>
      <div class="planning-actions">
        <button type="submit" disabled={!plan.length || loading}>Als Entwurf übernehmen</button>
        <button class="secondary" type="button" onclick={() => (open = false)}>Abbrechen</button>
      </div>
    </form>
  </Sheet>
{/if}

<style>
  .renumber-devices {
    display: grid;
    gap: 4px;
    max-height: 14rem;
    overflow: auto;
    overscroll-behavior: contain;
    margin: 0;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: 6px;
  }
  .renumber-devices label {
    margin: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 36px;
  }
  .renumber-plan {
    margin: 0;
    padding-inline-start: 1.25rem;
    font-size: 0.875rem;
  }
</style>
