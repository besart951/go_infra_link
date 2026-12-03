<script lang="ts">
  import { tick } from "svelte";
  import Sheet from "$lib/workspace/Sheet.svelte";
  import type { ProjectSession, TemplateBody } from "./session.svelte";

  let { session, system }: { session: ProjectSession; system: string } = $props();

  // A batch save accepts at most 500 rows: devices plus their objects.
  const batchLimit = 500;
  let open = $state(false);
  let systemId = $state("");
  let partId = $state("");
  let apparatId = $state("");
  let templateId = $state("");
  let count = $state(1);
  let start = $state<number>();
  let body = $state.raw<TemplateBody | null>(null);
  let numbers = $state.raw<number[]>([]);
  let loading = $state(false);
  let message = $state("");
  let request = 0;

  let systems = $derived(session.planning.nodes.filter((node) => node.kind === "system"));
  let parts = $derived(session.planning.catalog.filter((entry) => entry.kind === "system_part"));
  let apparats = $derived(
    session.planning.catalog.filter(
      (entry) => entry.kind === "device_type" && (!entry.parentId || entry.parentId === partId),
    ),
  );
  let apparat = $derived(apparats.find((entry) => entry.id === apparatId));
  let template = $derived(session.planning.templates.find((item) => item.id === templateId));
  let limit = $derived(Math.min(99, Math.floor((batchLimit - session.count) / (1 + (body?.children.length ?? 0)))));
  let ready = $derived(!!systemId && !!partId && !!apparatId && count >= 1 && count <= limit);
  let preview = $derived(
    numbers.map((number) => ({
      number,
      designation:
        session.designationFor(systemId, partId, apparatId, String(number)) ||
        fallbackDesignation(number),
    })),
  );

  function code(id: string) {
    return session.planning.catalog.find((entry) => entry.id === id)?.code ?? "";
  }

  function fallbackDesignation(number: number) {
    return code(partId) + code(apparatId) + String(number).padStart(2, "0");
  }

  function softwareLabel(values: Record<string, string | undefined>) {
    const number = values.softwareNumber ?? "";
    return (values.softwareType ?? "") + (number.length < 2 ? number.padStart(2, "0") : number);
  }

  async function show() {
    open = true;
    message = "";
    systemId = system && system !== "unassigned" ? system : (systems[0]?.id ?? "");
    partId = "";
    apparatId = "";
    templateId = "";
    body = null;
    count = 1;
    start = undefined;
    numbers = [];
  }

  // Free numbers come from the server; numbers held by unsaved drafts are skipped too.
  async function refreshNumbers() {
    const current = ++request;
    numbers = [];
    if (!systemId || !partId || !apparatId || count < 1 || count > 99) return;
    loading = true;
    try {
      const held = session.draftNumbers(systemId, partId, apparatId);
      const free = await session.freeNumbers(systemId, partId, apparatId, start ?? 1, Math.min(99, count + held.size));
      if (current !== request) return;
      numbers = free.filter((number) => !held.has(number)).slice(0, count);
      message = numbers.length < count ? `Es sind nur noch ${numbers.length} Nummern frei.` : "";
    } catch {
      if (current === request) message = "Die freien Nummern konnten nicht geladen werden.";
    } finally {
      if (current === request) loading = false;
    }
  }

  async function chooseTemplate(id: string) {
    templateId = id;
    body = null;
    const chosen = session.planning.templates.find((item) => item.id === id);
    if (!chosen) return;
    try {
      body = await session.templateBody(chosen);
    } catch {
      message = "Die Objektvorlage konnte nicht geladen werden.";
      templateId = "";
    }
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!ready || loading || !preview.length || !apparat) return;
    const ids = session.addDevices(
      preview.map((item) => ({
        designation: item.designation,
        name: apparat.name,
        systemPartId: partId,
        apparatId,
        number: String(item.number),
      })),
      systemId,
      body ?? undefined,
      template,
    );
    if (!ids.length) return;
    open = false;
    session.message = `${ids.length} Feldgeräte als Entwurf hinzugefügt. Speichern Sie den Entwurf, um sie anzulegen.`;
    await tick();
    document.getElementById("cell-" + ids[0] + "-name")?.focus();
  }

  $effect(() => {
    void [systemId, partId, apparatId, count, start];
    if (open) void refreshNumbers();
  });
</script>

<div class="create-row">
  <button class="secondary" type="button" onclick={show} disabled={session.locked}>Feldgeräte erzeugen</button>
</div>

{#if open}
  <Sheet title="Feldgeräte erzeugen" close={() => (open = false)}>
    <form class="planning-form" method="post" aria-label="Feldgeräte erzeugen" onsubmit={submit} novalidate>
      <label for="bulk-system">SPS-System</label>
      <select id="bulk-system" bind:value={systemId} required>
        <option value="">Bitte auswählen</option>
        {#each systems as item (item.id)}<option value={item.id}>{item.name}</option>{/each}
      </select>
      <label for="bulk-part">Anlagenteil</label>
      <select id="bulk-part" bind:value={partId} required onchange={() => (apparatId = "")}>
        <option value="">Bitte auswählen</option>
        {#each parts as item (item.id)}<option value={item.id}>{item.name} ({item.code})</option>{/each}
      </select>
      <label for="bulk-apparat">Apparat</label>
      <select id="bulk-apparat" bind:value={apparatId} required disabled={!partId}>
        <option value="">Bitte auswählen</option>
        {#each apparats as item (item.id)}<option value={item.id}>{item.name} ({item.code})</option>{/each}
      </select>
      <label for="bulk-template">Objektvorlage</label>
      <select id="bulk-template" value={templateId} onchange={(event) => chooseTemplate(event.currentTarget.value)}>
        <option value="">Keine</option>
        {#each session.planning.templates as item (item.id)}<option value={item.id}>{item.name} · Version {item.version}</option>{/each}
      </select>
      <label for="bulk-count">Anzahl</label>
      <input id="bulk-count" type="number" min="1" max={limit} bind:value={count} required aria-describedby="bulk-limit" />
      <p class="hint" id="bulk-limit">Höchstens {limit} Geräte in einem Entwurf.</p>
      <label for="bulk-start">Startnummer (optional)</label>
      <input id="bulk-start" type="number" min="1" max="99" bind:value={start} />

      <section aria-labelledby="bulk-preview-title" class="bulk-preview">
        <h2 id="bulk-preview-title">Vorschau</h2>
        {#if loading}<p role="status">Freie Nummern werden geladen …</p>
        {:else if preview.length}
          <ul>
            {#each preview as item (item.number)}<li class="technical">{item.designation}</li>{/each}
          </ul>
          {#if body?.children.length}
            <p>Je Gerät {body.children.length} BACnet-Objekte:</p>
            <ul>
              {#each body.children as child, index (index)}<li><span class="technical">{softwareLabel(child)}</span> · {child.fixedText}</li>{/each}
            </ul>
          {/if}
        {:else if ready}<p>Keine freien Nummern in diesem Bereich.</p>
        {:else}<p>Wählen Sie SPS-System, Anlagenteil und Apparat.</p>{/if}
      </section>
      <p role="status" class="planning-status">{message}</p>
      <div class="planning-actions">
        <button type="submit" disabled={!ready || loading || !preview.length}>Als Entwurf hinzufügen</button>
        <button class="secondary" type="button" onclick={() => (open = false)}>Abbrechen</button>
      </div>
    </form>
  </Sheet>
{/if}

<style>
  .bulk-preview {
    margin-top: 0.75rem;
  }
  .bulk-preview h2 {
    margin: 0 0 0.375rem;
    font-size: 0.9375rem;
  }
  .bulk-preview ul {
    margin: 0 0 0.5rem;
    padding-inline-start: 1.125rem;
    max-height: 12rem;
    overflow: auto;
  }
</style>
