<script lang="ts">
  import { tick, untrack } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import FacilityFields from "./FacilityFields.svelte";
  import Building2 from "@lucide/svelte/icons/building-2";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Plus from "@lucide/svelte/icons/plus";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import Copy from "@lucide/svelte/icons/copy";
  import { SvelteSet } from "svelte/reactivity";
  import Network from "@lucide/svelte/icons/network";
  import PanelsTopLeft from "@lucide/svelte/icons/panels-top-left";
  import Search from "@lucide/svelte/icons/search";
  import Server from "@lucide/svelte/icons/server";
  import { nodeLabels, type PlanningSession, type Facility, type NodeKind, type StructureDetails } from "./session.svelte";
  let {session}: {session:PlanningSession}=$props();
  type Item = Facility;
  const parents:Partial<Record<NodeKind,NodeKind>>={cabinet:"building",controller:"cabinet",system:"controller"};
  let items=$derived<Item[]>(session.data.nodes);
  const labels: Record<string,string> = nodeLabels;
  let writable=$derived(session.canWrite);
  const prefix="node";
  let editing=$state(false);
  let deleting=$state<Item|null>(null);
  let saved=$state<Item|null>(null);
  let kind=$state<NodeKind>("building");
  let parent=$state("");
  let name=$state("");
  let address=$state("");
  let details = $state<StructureDetails>({});
  let systemType = $state("");
  let requiredParent=$derived(parents[kind]);
  let candidates=$derived(items.filter((entry)=>entry.kind===requiredParent));
  let parentNames=$derived(new Map(items.map((item)=>[item.id,item.name])));
  const nextKind = {building:"cabinet", cabinet:"controller", controller:"system"} as const;
  const itemsById = $derived(new Map(items.map((item) => [item.id, item])));
  const selection = $derived(page.url.searchParams.get("anlage"));
  const selected = $derived(session.data.nodes.find((node) => node.id === selection));
  const catalogById = $derived(new Map(session.data.catalog.map((entry) => [entry.id, entry])));
  const selectedType = $derived(selected && catalogById.get(selected.systemTypeId));
  const path = $derived.by(() => {
    const chain: Facility[] = [];
    let item = selected;
    while (item) {
      chain.unshift(item);
      const parent = itemsById.get(item.parentId);
      item = parent && "address" in parent ? parent : undefined;
    }
    return chain;
  });
  const nodeIcons = { building: Building2, cabinet: PanelsTopLeft, controller: Server, system: Network };
  let search = $state("");
  let query = $derived(search.trim().toLocaleLowerCase("de-CH"));
  const children = $derived.by(() => {
    const grouped = new Map<string, Item[]>();
    for (const item of items) {
      const parentId = itemsById.has(item.parentId) ? item.parentId : "";
      const siblings = grouped.get(parentId);
      if (siblings) siblings.push(item);
      else grouped.set(parentId, [item]);
    }
    return grouped;
  });
  const searchMatches = $derived(new Set(items.filter((item) => !query ||
    [item.name, labels[item.kind], parentNames.get(item.parentId),
      "address" in item ? [item.address, item.details?.number, item.details?.code, item.details?.gaDevice,
        item.details?.documentName, catalogById.get(item.systemTypeId)?.name].join(" ") : ""]
      .some((text) => text?.toLocaleLowerCase("de-CH").includes(query))
  ).map((item) => item.id)));
  const shown = $derived.by(() => {
    const withAncestors = new Set(searchMatches);
    for (const id of searchMatches) {
      let parent = itemsById.get(id)?.parentId;
      while (parent && itemsById.has(parent) && !withAncestors.has(parent)) {
        withAncestors.add(parent);
        parent = itemsById.get(parent)?.parentId;
      }
    }
    return withAncestors;
  });
  function structureLink(id: string) {
    const query = new URLSearchParams({ project: session.id, anlage: id });
    return "/planung?" + query;
  }
  function workspaceLink(system: string) {
    const query = new URLSearchParams({ project: session.id, system });
    return "/workspace?" + query;
  }
  function deviceName(item: Facility) {
    const cabinet = itemsById.get(item.parentId);
    const building = cabinet && itemsById.get(cabinet.parentId);
    const ga = item.details?.gaDevice;
    return ga && building && "address" in building && building.details?.code &&
      cabinet && "address" in cabinet && cabinet.details?.number
      ? [building.details.code, cabinet.details.number, ga].join("_").toUpperCase()
      : ga;
  }
  // Field devices per system, for the row badges and the delete preview.
  const devicesBySystem = $derived.by(() => {
    const counts = new Map<string, number>();
    for (const item of session.data.assignments) if (item.systemId) counts.set(item.systemId, (counts.get(item.systemId) ?? 0) + 1);
    return counts;
  });
  function devicesBelow(id: string): number {
    return (devicesBySystem.get(id) ?? 0) + (children.get(id) ?? []).reduce((sum, child) => sum + devicesBelow(child.id), 0);
  }
  const kindCounts = $derived.by(() => {
    const counts: Record<string, number> = {};
    for (const item of items) counts[item.kind] = (counts[item.kind] ?? 0) + 1;
    return counts;
  });
  const kindPlurals: Record<string, string> = { building: "Gebäude", cabinet: "Schaltschränke", controller: "SPS-Controller", system: "SPS-Systeme" };
  // A new selection ends a form for another element and reveals the selected element in the tree.
  let lastSelection: string | null | undefined;
  $effect(() => {
    const current = selection;
    if (lastSelection === undefined || current === lastSelection) {
      lastSelection = current;
      return;
    }
    lastSelection = current;
    editing = false;
    deleting = null;
  });
  // Runs when the selected id changes, not on every reload of the data.
  const selectedId = $derived(selected?.id);
  $effect(() => {
    const id = selectedId;
    if (!id) return;
    untrack(() => {
      for (let parentId = itemsById.get(id)?.parentId; parentId && itemsById.has(parentId); parentId = itemsById.get(parentId)?.parentId)
        collapsed.delete(parentId);
    });
    void tick().then(() => document.querySelector(`[data-facility-id="${CSS.escape(id)}"] > .structure-row`)?.scrollIntoView({ block: "nearest" }));
  });
  function linkSelected(id: string) {
    linkId = id;
    linkOpen = true;
    void tick().then(() => document.getElementById("link-project")?.focus());
  }
  // Collapsed branches; a search shows every match regardless.
  const collapsed = new SvelteSet<string>();
  const open = (id: string) => query !== "" || !collapsed.has(id);
  function toggle(id: string) {
    if (collapsed.has(id)) collapsed.delete(id);
    else collapsed.add(id);
  }
  function expandAll() { collapsed.clear(); }
  function collapseAll() { for (const item of items) if (children.has(item.id)) collapsed.add(item.id); }
  let linkId=$state("");
  let linkOpen=$state(false);
  let target=$state("");
  let linkAction=$state("node.link");
  let options=$derived(session.workspace?.projects.filter((item)=>item.canWrite && item.id!==session.id)??[]);

  async function edit(item: Item | null, context?: Facility) {
    const child = context && context.kind !== "system" ? nextKind[context.kind] : undefined;
    saved = item;
    kind = item?.kind ?? child ?? "building";
    name = item?.name ?? "";
    parent = item?.parentId ?? context?.id ?? "";
    address = item && "address" in item ? item.address : "";
    details = item && "address" in item ? { ...item.details } : {};
    if (kind === "building" && !details.buildingGroup) details.buildingGroup = 1;
    systemType = item && "address" in item ? item.systemTypeId : "";
    session.invalidField = "";
    deleting = null;
    editing = true;
    await tick();
    document.getElementById(prefix + "-name")?.focus();
  }
  function selectKind(event: Event & {currentTarget: HTMLSelectElement}) {
    kind = event.currentTarget.value as typeof kind;
    parent = "";
    address = "";
    systemType = "";
    details = kind === "building" ? {buildingGroup: 1} : {};
    session.invalidField = "";
  }
  async function submit(event: SubmitEvent) {
    event.preventDefault();
    const result = await session.change({
      action: prefix + (saved ? ".update" : ".create"),
      id: saved?.id,
      expectedRevision: saved?.revision,
      kind,
      name: name.trim(),
      parentId: requiredParent ? parent : "",
      address: kind === "controller" ? address.trim() : "", details, systemTypeId: systemType,
    });
    if (result) {
      editing = false;
      saved = null;
      await goto(structureLink(result.id), {noScroll: true});
    } else if (session.invalidField) {
      await tick();
      document.getElementById("structure-" + session.invalidField)?.focus();
    }
  }
  async function remove() {
    if (!deleting) return;
    // Compared before the reload, which removes the element from the data.
    const wasSelected = deleting.id === selection;
    const result=await session.change({action:prefix+".delete",id:deleting.id,expectedRevision:deleting.revision});
    if (result) {
      if (wasSelected) {
        await goto(deleting.parentId ? structureLink(deleting.parentId) : "/planung?project=" + encodeURIComponent(session.id), {noScroll: true});
      }
      deleting = null;
    }
  }
  async function link(event:SubmitEvent) {
    event.preventDefault();
    const node=session.data.nodes.find((item)=>item.id===linkId);
    if(node && target) await session.change({action:linkAction,id:node.id,targetProjectId:target,expectedRevision:node.revision});
  }
</script>
<section class="structure-layout" aria-labelledby={prefix+"-title"}>
  <div class="structure-pane">
    <div class="structure-toolbar">
      <h2 id={prefix+"-title"}>Gebäude und Anlagen</h2>
      {#if items.length}
        <label class="infra-visually-hidden" for={prefix+"-search"}>Anlagenstruktur durchsuchen</label>
        <div class="infra-search structure-search">
          <Search size={15} aria-hidden="true" />
          <input id={prefix+"-search"} type="search" placeholder="Suchen …" bind:value={search} />
        </div>
        <div class="structure-segmented" role="group" aria-label="Struktur ein- und ausklappen">
          <button class="secondary" type="button" onclick={expandAll}>Alle aufklappen</button>
          <button class="secondary" type="button" onclick={collapseAll}>Zuklappen</button>
        </div>
      {/if}
      {#if writable}
        <button id={prefix+"-add"} class="structure-create" type="button" disabled={session.busy} onclick={()=>edit(null)}>Strukturelement erstellen</button>
      {/if}
    </div>
    <div class="structure-columns" aria-hidden="true"><span>Ordnerstruktur</span>{#if writable}<span>Aktionen</span>{/if}</div>
    {#snippet branches(parentId: string)}
      <ul class="structure-branch">
        {#each (children.get(parentId) ?? []).filter((item) => shown.has(item.id)) as item (item.id)}
          {@const facility = "address" in item ? item : undefined}
          {@const Icon = facility && nodeIcons[facility.kind]}
          {@const childCount = children.get(item.id)?.length ?? 0}
          {@const expanded = open(item.id)}
          <li data-facility-id={facility?.id}>
            <div class="structure-row" class:structure-current={selected?.id === item.id}>
              {#if childCount && !query}
                <button class="structure-toggle" type="button" aria-expanded={expanded} aria-label={(expanded ? "Zuklappen: " : "Aufklappen: ") + item.name}
                  onclick={() => toggle(item.id)}><ChevronRight size={15} aria-hidden="true" /></button>
              {:else}<span class="structure-toggle-space"></span>{/if}
              <div class="structure-label">
                {#if Icon}<Icon size={16} aria-hidden="true" />{/if}
                {#if facility}
                  <a class="structure-node" aria-current={selected?.id === item.id ? "location" : undefined} href={structureLink(item.id)}>{item.name}</a>
                {:else}<strong>{item.name}</strong>{/if}
                <span class="structure-meta">{labels[item.kind]}{item.parentId ? " · " + (parentNames.get(item.parentId) ?? "Übergeordneter Eintrag") : ""}
                  {#if facility?.address} · <span class="technical">{facility.address}</span>{/if}
                  {#if facility?.details?.number} · <span class="technical">{facility.details.number}</span>{/if}
                  {#if facility?.details?.code} · <span class="technical">{facility.details.code}-{facility.details.buildingGroup}</span>{/if}
                  {#if facility?.details?.gaDevice} · <span class="technical">{deviceName(facility)}</span>{/if}
                  {#if facility && childCount} · {childCount === 1 ? "1 Unterelement" : childCount + " Unterelemente"}{/if}
                </span>
              </div>
              {#if facility && devicesBelow(item.id)}
                <span class="structure-count" title="Feldgeräte">{devicesBelow(item.id)}<span class="infra-visually-hidden"> Feldgeräte</span></span>
              {/if}
              {#if writable}
                <div class="structure-actions">
                  {#if facility && facility.kind !== "system"}
                    <button class="secondary" type="button" disabled={session.busy} aria-label={nodeLabels[nextKind[facility.kind]] + " in " + facility.name + " erstellen"} title={nodeLabels[nextKind[facility.kind]] + " erstellen"} onclick={() => edit(null, facility)}><Plus size={14} aria-hidden="true" />{nodeLabels[nextKind[facility.kind]]}</button>
                  {/if}
                  {#if facility?.kind === "cabinet"}
                    <a class="secondary structure-action-link" href={"/auftraege?" + new URLSearchParams({ project: session.id, kopieren: item.id })} aria-label={item.name + " kopieren"} title="Kopieren"><Copy size={14} aria-hidden="true" /></a>
                  {/if}
                  <button class="secondary" type="button" aria-label={item.name+" bearbeiten"} title="Bearbeiten" disabled={session.busy} onclick={()=>edit(item)}><Pencil size={14} aria-hidden="true" /></button>
                  <button class="secondary" type="button" aria-label={item.name+" löschen"} title="Löschen" disabled={session.busy} onclick={()=>{deleting=item;editing=false;}}><Trash2 size={14} aria-hidden="true" /></button>
                </div>
              {/if}
            </div>
            {#if expanded && children.get(item.id)?.some((child) => shown.has(child.id))}{@render branches(item.id)}{/if}
          </li>
        {/each}
      </ul>
    {/snippet}
    <div class="structure-tree">
      {#if shown.size}
        {@render branches("")}
      {:else}<p class="structure-empty">{query ? "Keine passenden Einträge." : "Das Projekt enthält noch keine Gebäude oder Anlagen."}</p>{/if}
    </div>
    <div class="structure-footer">
      <a href={workspaceLink("unassigned")}>Nicht zugeordnete Feldgeräte öffnen</a>
      <span>{Object.entries(kindPlurals).filter(([kind]) => kindCounts[kind]).map(([kind, plural]) => kindCounts[kind] + " " + (kindCounts[kind] === 1 ? nodeLabels[kind as NodeKind] : plural)).join(" · ") || "Keine Elemente"}</span>
    </div>
  </div>
  <aside class="structure-properties" aria-label="Eigenschaften">
    <h3 class="structure-caption">Eigenschaften</h3>
    {#if writable && editing}
      <form method="post" class="planning-form" aria-label="Eintrag bearbeiten" onsubmit={submit}>
        <label for={prefix+"-kind"}>Art</label><select id={prefix+"-kind"} name="kind" value={kind} onchange={selectKind} disabled={saved!==null || session.busy}>
          {#each Object.entries(labels) as [key,title] (key)}<option value={key}>{title}</option>{/each}
        </select>
        <label for={prefix+"-name"}>Name</label><input id={prefix+"-name"} name="name" required maxlength="160" bind:value={name} disabled={session.busy}/>
        {#if requiredParent}
          <label for={prefix+"-parent"}>{labels[requiredParent]}</label>
          <select id={prefix+"-parent"} name="parent" bind:value={parent} required disabled={session.busy}>
            <option value="">Bitte auswählen</option>
            {#each candidates as item (item.id)}<option value={item.id}>{item.name}</option>{/each}
          </select>
        {/if}
        <FacilityFields {kind} bind:details bind:address bind:systemType catalog={session.data.catalog}
          nodes={session.data.nodes} {parent} id={saved?.id} busy={session.busy} invalidField={session.invalidField} invalidReason={session.invalidReason} />
        <div class="planning-actions"><button type="submit" disabled={session.busy}>Speichern</button><button class="secondary" type="button" disabled={session.busy} onclick={()=>editing=false}>Abbrechen</button></div>
      </form>
    {:else if writable && deleting}
      {@const below = children.get(deleting.id)?.length ?? 0}
      {@const devices = devicesBelow(deleting.id)}
      <div class="confirm-delete"><p>«{deleting.name}» endgültig löschen?</p>
        {#if below || devices}
          <p class="structure-hint">Darunter liegen {below === 1 ? "1 Unterelement" : below + " Unterelemente"}{devices ? " und " + (devices === 1 ? "1 Feldgerät" : devices + " Feldgeräte") : ""}. Entfernen oder verschieben Sie sie zuerst, sonst lehnt der Server das Löschen ab.</p>
        {/if}
        <div class="planning-actions">
          <button type="button" disabled={session.busy} onclick={remove}>Endgültig löschen</button>
          <button type="button" class="secondary" onclick={()=>deleting=null}>Abbrechen</button>
        </div>
      </div>
    {:else if selection && selected}
      <div class="structure-detail">
        <nav aria-label="Anlagenpfad">
          <ol class="structure-path">
            {#each path as element (element.id)}
              <li>{#if element.id === selected.id}<span aria-current="location">{element.name}</span>
                {:else}<a href={structureLink(element.id)}>{element.name}</a>{/if}</li>
            {/each}
          </ol>
        </nav>
        <h4>{selected.name}</h4>
        <dl class="structure-facts">
          <div><dt>Art</dt><dd>{nodeLabels[selected.kind]}</dd></div>
          {#if selectedType}<div><dt>Anlagentyp</dt><dd>{selectedType.name}</dd></div>{/if}
          {#if selected.details?.code}<div><dt>IWS-Code</dt><dd class="technical">{selected.details.code}-{selected.details.buildingGroup}</dd></div>{/if}
          {#if selected.details?.number}<div><dt>Nummer</dt><dd class="technical">{selected.details.number}</dd></div>{/if}
          {#if selected.details?.gaDevice}<div><dt>GA-Gerät</dt><dd class="technical">{deviceName(selected)}</dd></div>{/if}
          {#if selected.details?.documentName}<div><dt>Dokument</dt><dd>{selected.details.documentName}</dd></div>{/if}
          {#if selected.details?.description}<div><dt>Beschreibung</dt><dd>{selected.details.description}</dd></div>{/if}
          {#if selected.details?.location}<div><dt>Standort</dt><dd>{selected.details.location}</dd></div>{/if}
        </dl>
        {#if selected.kind === "controller"}
          <section class="network-detail" aria-label="Netzwerkdaten">
            <h4>Netzwerkdaten</h4>
            <dl class="structure-facts">
              <div><dt>IP-Adresse</dt><dd>{selected.address || "Nicht eingetragen"}</dd></div>
              <div><dt>Subnetzmaske</dt><dd>{selected.details?.subnet || "Nicht eingetragen"}</dd></div>
              <div><dt>Gateway</dt><dd>{selected.details?.gateway || "Nicht eingetragen"}</dd></div>
              <div><dt>VLAN</dt><dd>{selected.details?.vlan || "Nicht eingetragen"}</dd></div>
            </dl>
          </section>
        {/if}
        {#if selected.kind === "system"}
          <p class="structure-hint">{devicesBelow(selected.id) === 1 ? "1 Feldgerät" : devicesBelow(selected.id) + " Feldgeräte"} zugeordnet</p>
        {/if}
        {#if selected.kind !== "system"}
          {@const below = children.get(selected.id) ?? []}
          <h5 class="structure-caption">Unterelemente · {below.length}</h5>
          {#if below.length}
            <ul class="structure-children">
              {#each below as child (child.id)}<li><a href={structureLink(child.id)}>{child.name}</a> <span class="structure-meta">{nodeLabels[child.kind]}</span></li>{/each}
            </ul>
          {/if}
          {#if writable}<button class="secondary structure-inline" type="button" disabled={session.busy} onclick={() => edit(null, selected)}><Plus size={14} aria-hidden="true" />{nodeLabels[nextKind[selected.kind]]} hinzufügen</button>{/if}
        {/if}
        <div class="planning-actions">
          {#if selected.kind === "system"}<a class="infra-action secondary" href={workspaceLink(selected.id)}>Feldgeräte und BACnet öffnen</a>{/if}
          {#if writable}
            <button class="secondary" type="button" disabled={session.busy} onclick={() => edit(selected)}>Bearbeiten</button>
            {#if options.length}<button class="secondary" type="button" disabled={session.busy} onclick={() => linkSelected(selected.id)}>Projektverknüpfung</button>{/if}
            <button class="secondary" type="button" disabled={session.busy} onclick={() => { deleting = selected; editing = false; }}>Löschen</button>
          {/if}
        </div>
      </div>
    {:else if selection}
      <p role="status">Das verlinkte Strukturelement ist in diesem Projekt nicht sichtbar.</p>
    {:else}
      <p class="structure-hint">Wählen Sie ein Element in der Struktur, um seine Eigenschaften zu sehen.</p>
    {/if}
    {#if !writable}<p class="structure-hint">Die Projektstruktur ist schreibgeschützt.</p>{/if}
  </aside>
</section>
{#if session.canWrite}
  {#if options.length && session.data.nodes.length}
    <details class="planning-panel" bind:open={linkOpen}><summary>Projektverknüpfung verwalten</summary>
      <form method="post" class="planning-form" aria-label="Projektverknüpfung" onsubmit={link}>
        <label for="link-node">Strukturelement</label><select id="link-node" name="node" required bind:value={linkId}><option value="">Bitte auswählen</option>
          {#each session.data.nodes as item (item.id)}<option value={item.id}>{item.name}</option>{/each}</select>
        <label for="link-project">Zielprojekt</label><select id="link-project" name="project" required bind:value={target}><option value="">Bitte auswählen</option>
          {#each options as item (item.id)}<option value={item.id}>{item.name}</option>{/each}</select>
        <label for="link-action">Aktion</label><select id="link-action" name="action" bind:value={linkAction}><option value="node.link">Verknüpfen</option><option value="node.unlink">Verknüpfung lösen</option></select>
        <button type="submit" disabled={session.busy}>{linkAction==="node.link"?"Mit Projekt verknüpfen":"Verknüpfung lösen"}</button>
      </form></details>
  {/if}
{/if}

<style>
  .structure-layout {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    border: 1px solid var(--border);
    border-radius: 0.5rem;
    background: var(--surface);
    overflow: hidden;
    margin-block-end: 1rem;
  }
  @media (min-width: 72rem) {
    .structure-layout { grid-template-columns: minmax(0, 1fr) 22rem; min-height: 32rem; }
    .structure-properties { border-inline-start: 1px solid var(--border); border-block-start: 0; }
  }
  .structure-pane { display: flex; flex-direction: column; min-width: 0; }
  .structure-toolbar {
    display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem 0.75rem;
    padding: 0.625rem 1rem; border-block-end: 1px solid var(--border);
  }
  .structure-toolbar h2 { margin: 0; padding-inline-end: 0.75rem; border-inline-end: 1px solid var(--border); font-size: 0.875rem; }
  .structure-toolbar :global(.structure-search) { flex: 0 1 15rem; }
  .structure-toolbar button { margin: 0; min-height: 2rem; font-size: 0.8125rem; }
  .structure-create { margin-inline-start: auto !important; }
  .structure-segmented { display: inline-flex; }
  .structure-segmented button { border-radius: 0; }
  .structure-segmented button:first-child { border-start-start-radius: 0.375rem; border-end-start-radius: 0.375rem; }
  .structure-segmented button:last-child { border-start-end-radius: 0.375rem; border-end-end-radius: 0.375rem; margin-inline-start: -1px; }
  .structure-columns {
    display: flex; justify-content: space-between; gap: 1rem; padding: 0.375rem 1rem;
    border-block-end: 1px solid var(--border); background: var(--sidebar);
    color: var(--muted); font-size: 0.6875rem; font-weight: 500;
  }
  .structure-tree { flex: 1; padding: 0.25rem 0.5rem; overflow: auto; }
  .structure-empty { padding: 1rem 0.5rem; }
  .structure-branch { list-style: none; margin: 0; padding: 0; }
  .structure-branch .structure-branch { margin-inline-start: 1.125rem; padding-inline-start: 0.375rem; border-inline-start: 1px solid var(--border); }
  .structure-row {
    display: flex; align-items: center; gap: 0.25rem; min-height: 2.25rem;
    padding: 0.125rem 0.375rem; border-radius: 0.375rem;
  }
  .structure-row:hover { background: var(--sidebar); }
  .structure-current { background: var(--recessed) !important; box-shadow: inset 2px 0 0 var(--primary-text); }
  .structure-toggle {
    display: inline-grid; place-items: center; flex: none; width: 1.5rem; height: 1.5rem; min-height: 0;
    margin: 0; padding: 0; border: 0; border-radius: 0.25rem; background: transparent; color: var(--muted);
  }
  .structure-toggle:hover { background: var(--recessed); }
  .structure-toggle :global(svg) { transition: rotate 0.15s; }
  .structure-toggle[aria-expanded="true"] :global(svg) { rotate: 90deg; }
  .structure-toggle-space { flex: none; width: 1.5rem; }
  .structure-label { display: flex; align-items: baseline; flex-wrap: wrap; gap: 0.125rem 0.5rem; flex: 1; min-width: 0; font-size: 0.875rem; overflow-wrap: anywhere; }
  .structure-label :global(svg) { flex: none; align-self: center; color: var(--muted); }
  .structure-node { font-weight: 600; color: var(--foreground); text-decoration: none; }
  .structure-node:hover { text-decoration: underline; text-underline-offset: 0.19em; }
  .structure-meta { color: var(--muted); font-size: 0.75rem; }
  /* Row actions appear on hover, keyboard focus or selection; touch screens always show them. */
  .structure-actions { display: flex; gap: 0.25rem; flex: none; opacity: 0; transition: opacity 0.12s; }
  .structure-row:is(:hover, :focus-within, .structure-current) .structure-actions { opacity: 1; }
  @media (hover: none) { .structure-actions { opacity: 1; } }
  .structure-actions button { display: inline-flex; align-items: center; gap: 0.25rem; min-height: 1.75rem; margin: 0; padding-inline: 0.5rem; font-size: 0.75rem; }
  .structure-count {
    flex: none; min-width: 1.5rem; padding: 0 0.375rem; border: 1px solid var(--border); border-radius: 999px;
    color: var(--muted); font-size: 0.6875rem; line-height: 1.25rem; text-align: center; font-variant-numeric: tabular-nums;
  }
  .structure-action-link { display: inline-flex; align-items: center; min-height: 1.75rem; padding-inline: 0.5rem; border: 1px solid var(--border); border-radius: 0.375rem; color: inherit; }
  .structure-children { display: grid; gap: 0.25rem; margin: 0 0 0.5rem; padding: 0; list-style: none; font-size: 0.8125rem; }
  .structure-inline { display: inline-flex; align-items: center; gap: 0.25rem; margin: 0 0 0.75rem; min-height: 2rem; font-size: 0.8125rem; }
  .structure-detail h5.structure-caption { margin-block: 0.75rem 0.375rem; }
  .structure-footer {
    display: flex; justify-content: space-between; flex-wrap: wrap; gap: 0.5rem 1rem;
    padding: 0.625rem 1rem; border-block-start: 1px solid var(--border); background: var(--sidebar); font-size: 0.8125rem;
  }
  .structure-footer span { color: var(--muted); font-size: 0.75rem; }
  .structure-properties { padding: 0.875rem 1rem 1rem; border-block-start: 1px solid var(--border); background: var(--surface); min-width: 0; }
  .structure-caption { margin: 0 0 0.75rem; color: var(--muted); font-size: 0.6875rem; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; }
  .structure-hint { font-size: 0.8125rem; }
  .structure-detail h4 { margin: 0.5rem 0; font-size: 1rem; overflow-wrap: anywhere; }
  .structure-facts { display: grid; gap: 0.5rem; margin: 0 0 0.75rem; padding: 0; border: 0; }
  .structure-facts div { display: grid; grid-template-columns: 7.5rem minmax(0, 1fr); gap: 0.5rem; }
  .structure-facts dt { font-size: 0.75rem; }
  .structure-facts dd { margin: 0; font-family: inherit; font-size: 0.8125rem; overflow-wrap: anywhere; }
  .network-detail h4 { font-size: 0.8125rem; margin: 0.75rem 0 0.5rem; }
  .structure-path { display: flex; flex-wrap: wrap; padding: 0; gap: 0.375rem; list-style: none; margin: 0; font-size: 0.75rem; color: var(--muted); }
  .structure-path li + li::before { content: "/"; margin-inline-end: 0.375rem; }
  .structure-path li { overflow-wrap: anywhere; }
  .structure-properties :global(.planning-form) { margin: 0; }
  @media (pointer: coarse) {
    .structure-toggle, .structure-toggle-space { width: 2.5rem; height: 2.5rem; }
    .structure-actions button, .structure-action-link, .structure-toolbar button { min-height: 2.5rem; min-width: 2.5rem; justify-content: center; }
  }
  @media (max-width: 600px) {
    .structure-row { flex-wrap: wrap; }
    .structure-actions { width: 100%; padding-inline-start: 1.75rem; }
    .structure-create { margin-inline-start: 0 !important; }
  }
</style>
