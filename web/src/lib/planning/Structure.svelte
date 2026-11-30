<script lang="ts">
  import { tick } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import CatalogFields from "./CatalogFields.svelte";
  import {draftMetadata,catalogSummary,type CatalogMetadata} from "./catalog";
  import FacilityFields from "./FacilityFields.svelte";
  import Building2 from "@lucide/svelte/icons/building-2";
  import Network from "@lucide/svelte/icons/network";
  import PanelsTopLeft from "@lucide/svelte/icons/panels-top-left";
  import Search from "@lucide/svelte/icons/search";
  import Server from "@lucide/svelte/icons/server";
  import { nodeLabels, entryLabels, type PlanningSession, type Facility, type Entry, type EntryKind, type NodeKind, type StructureDetails } from "./session.svelte";
  let {session, catalog = false}: {session:PlanningSession;catalog?:boolean}=$props();
  type Item = Facility | Entry;
  const parents:Partial<Record<NodeKind|EntryKind,NodeKind|EntryKind>>={cabinet:"building",controller:"cabinet",system:"controller",device_type:"system_part"};
  let items=$derived<Item[]>(catalog?session.data.catalog:session.data.nodes);
  let labels=$derived<Record<string,string>>(catalog?entryLabels:nodeLabels);
  let writable=$derived(session.canWrite && (!catalog || session.data.canManageCatalog));
  let prefix=$derived(catalog?"catalog":"node");
  let editing=$state(false);
  let deleting=$state<Item|null>(null);
  let saved=$state<Item|null>(null);
  let kind=$state<NodeKind|EntryKind>("building");
  let parent=$state("");
  let name=$state("");
  let address=$state("");
  let notification=$state("");
  let metadata=$state<CatalogMetadata>({});
  let details = $state<StructureDetails>({});
  let systemType = $state("");
  let code = $state("");
  let numberMin = $state<number>();
  let numberMax = $state<number>();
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
        item.details?.documentName, catalogById.get(item.systemTypeId)?.name].join(" ") : item.code]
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
  let newProject=$state("");
  let linkId=$state("");
  let target=$state("");
  let linkAction=$state("node.link");
  let options=$derived(session.workspace?.projects.filter((item)=>item.canWrite && item.id!==session.id)??[]);

  async function edit(item: Item | null, context?: Facility) {
    const child = context && context.kind !== "system" ? nextKind[context.kind] : undefined;
    saved = item;
    kind = item?.kind ?? child ?? (catalog ? "system_part" : "building");
    name = item?.name ?? "";
    parent = item?.parentId ?? context?.id ?? "";
    address = item && "address" in item ? item.address : "";
    details = item && "address" in item ? { ...item.details } : {};
    if (kind === "building" && !details.buildingGroup) details.buildingGroup = 1;
    systemType = item && "address" in item ? item.systemTypeId : "";
    metadata = catalog ? draftMetadata(kind as EntryKind, item && "notificationId" in item ? item : undefined) : {};
    notification = item && "notificationId" in item ? item.notificationId : "";
    code = item && "notificationId" in item ? item.code : "";
    numberMin = item && "notificationId" in item ? item.numberMin || undefined : undefined;
    numberMax = item && "notificationId" in item ? item.numberMax || undefined : undefined;
    session.invalidField = "";
    deleting = null;
    editing = true;
    await tick();
    document.getElementById(prefix + "-name")?.focus();
  }
  function selectKind(event: Event & {currentTarget: HTMLSelectElement}) {
    kind = event.currentTarget.value as typeof kind;
    metadata = catalog ? draftMetadata(kind as EntryKind) : {};
    parent = "";
    notification = "";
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
      ...(catalog ? {
        metadata,
        notificationId: kind === "alarm_definition" ? notification : "",
        ...(kind === "system_type" ? {code, numberMin, numberMax} : {}),
      } : {address: kind === "controller" ? address.trim() : "", details, systemTypeId: systemType}),
    });
    if (result) {
      editing = false;
      saved = null;
      if (!catalog) await goto(structureLink(result.id), {noScroll: true});
      else { await tick(); document.getElementById(prefix + "-add")?.focus(); }
    } else if (session.invalidField) {
      await tick();
      document.getElementById((catalog ? "catalog-" : "structure-") + session.invalidField)?.focus();
    }
  }
  async function remove() {
    if (!deleting) return;
    const result=await session.change({action:prefix+".delete",id:deleting.id,expectedRevision:deleting.revision});
    if (result) {
      if (!catalog && deleting.id === selected?.id) {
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
  async function createProject(event:SubmitEvent){
    event.preventDefault();
    if(await session.change({action:"project.create",name:newProject.trim()}))newProject="";
  }
</script>
<section class="planning-panel" aria-labelledby={prefix+"-title"}>
  <div class="structure-heading">
    <h2 id={prefix+"-title"}>{catalog?"Katalog und Alarme":"Gebäude und Anlagen"}</h2>
    {#if writable}
      <button id={prefix+"-add"} type="button" disabled={session.busy} onclick={()=>edit(null)}>{catalog?"Katalogeintrag erstellen":"Strukturelement erstellen"}</button>
    {/if}
  </div>
  {#if items.length}
    <label class="infra-visually-hidden" for={prefix+"-search"}>{catalog ? "Katalog durchsuchen" : "Anlagenstruktur durchsuchen"}</label>
    <div class="infra-search structure-search">
      <Search size={16} aria-hidden="true" />
      <input id={prefix+"-search"} type="search" placeholder="Suchen …" bind:value={search} />
    </div>
  {/if}
  {#snippet branches(parentId: string)}
    <ul class="planning-list structure-branch">
      {#each (children.get(parentId) ?? []).filter((item) => shown.has(item.id)) as item (item.id)}
        {@const facility = "address" in item ? item : undefined}
        {@const Icon = facility && nodeIcons[facility.kind]}
        {@const childCount = children.get(item.id)?.length ?? 0}
        <li data-facility-id={facility?.id}>
          <div class="structure-row">
            <div class="structure-label">
              {#if Icon}<Icon size={17} aria-hidden="true" />{/if}
              <div>
                {#if facility}
                  <a class="structure-node" class:structure-selected={selected?.id === item.id} aria-current={selected?.id === item.id ? "location" : undefined} href={structureLink(item.id)}>{item.name}</a>
                {:else}<strong>{item.name}</strong>{/if}
                <p>{labels[item.kind]}{item.parentId ? " · " + (parentNames.get(item.parentId) ?? "Übergeordneter Eintrag") : ""}
                  {#if facility?.address} · <span class="technical">{facility.address}</span>{/if}
                  {#if facility?.details?.number} · <span class="technical">{facility.details.number}</span>{/if}
                  {#if facility?.details?.code} · <span class="technical">{facility.details.code}-{facility.details.buildingGroup}</span>{/if}
                  {#if facility?.details?.gaDevice} · <span class="technical">{deviceName(facility)}</span>{/if}
                  {#if facility && childCount} · {childCount === 1 ? "1 Unterelement" : childCount + " Unterelemente"}{/if}
                  {#if "notificationId" in item && catalogSummary(item,session.data.catalog)} · {catalogSummary(item,session.data.catalog)}{/if}
                  {#if "notificationId" in item && item.notificationId} · {parentNames.get(item.notificationId) ?? "Meldeklasse"}{/if}
                  {#if "numberMin" in item && item.kind === "system_type"} · {item.code} · {item.numberMin}–{item.numberMax}{/if}
                </p>
              </div>
            </div>
            {#if writable}
              <div class="planning-actions">
                {#if facility && facility.kind !== "system"}
                  <button class="secondary" type="button" disabled={session.busy} aria-label={nodeLabels[nextKind[facility.kind]] + " in " + facility.name + " erstellen"} onclick={() => edit(null, facility)}>{nodeLabels[nextKind[facility.kind]]} erstellen</button>
                {/if}
                <button class="secondary" type="button" aria-label={item.name+" bearbeiten"} disabled={session.busy} onclick={()=>edit(item)}>Bearbeiten</button>
                <button class="secondary" type="button" aria-label={item.name+" löschen"} disabled={session.busy} onclick={()=>{deleting=item;editing=false;}}>Löschen</button>
              </div>
            {/if}
          </div>
          {#if children.get(item.id)?.some((child) => shown.has(child.id))}{@render branches(item.id)}{/if}
        </li>
      {/each}
    </ul>
  {/snippet}
  {#if !catalog && selection}
    {#if selected}
      <div class="structure-detail">
        <nav aria-label="Anlagenpfad">
          <ol class="structure-path">
            {#each path as element (element.id)}
              <li>{#if element.id === selected.id}<span aria-current="location">{element.name}</span>
                {:else}<a href={structureLink(element.id)}>{element.name}</a>{/if}</li>
            {/each}
          </ol>
        </nav>
        <h3>{selected.name}</h3>
        <p>{nodeLabels[selected.kind]}{selectedType ? " · " + selectedType.name : ""}
          {#if selected.details?.documentName} · {selected.details.documentName}{/if}
          {#if selected.details?.description} · {selected.details.description}{/if}
          {#if selected.details?.location} · {selected.details.location}{/if}
        </p>
        {#if selected.kind === "controller"}
          <section class="network-detail" aria-label="Netzwerkdaten">
            <h4>Netzwerkdaten</h4>
            <dl>
              <div><dt>IP-Adresse</dt><dd>{selected.address || "Nicht eingetragen"}</dd></div>
              <div><dt>Subnetzmaske</dt><dd>{selected.details?.subnet || "Nicht eingetragen"}</dd></div>
              <div><dt>Gateway</dt><dd>{selected.details?.gateway || "Nicht eingetragen"}</dd></div>
              <div><dt>VLAN</dt><dd>{selected.details?.vlan || "Nicht eingetragen"}</dd></div>
            </dl>
          </section>
        {/if}
        {#if selected.kind === "system"}
          <a class="infra-action secondary" href={workspaceLink(selected.id)}>Feldgeräte und BACnet öffnen</a>
        {/if}
      </div>
    {:else}
      <p role="status">Das verlinkte Strukturelement ist in diesem Projekt nicht sichtbar.</p>
    {/if}
  {/if}
  {#if shown.size}
    {@render branches("")}
  {:else}<p>{query ? "Keine passenden Einträge." : catalog ? "Der Katalog enthält noch keine Einträge." : "Das Projekt enthält noch keine Gebäude oder Anlagen."}</p>{/if}
  {#if !catalog}<p><a href={workspaceLink("unassigned")}>Nicht zugeordnete Feldgeräte öffnen</a></p>{/if}
  {#if writable}
    {#if deleting}
      <div class="confirm-delete"><p>«{deleting.name}» endgültig löschen?</p>
        <button type="button" disabled={session.busy} onclick={remove}>Endgültig löschen</button>
        <button type="button" class="secondary" onclick={()=>deleting=null}>Abbrechen</button>
      </div>
    {/if}
    {#if editing}
      <form method="post" class="planning-form" aria-label="Eintrag bearbeiten" onsubmit={submit}>
        <label for={prefix+"-kind"}>Art</label><select id={prefix+"-kind"} name="kind" value={kind} onchange={selectKind} disabled={saved!==null || session.busy}>
          {#each Object.entries(labels) as [key,title] (key)}<option value={key}>{title}</option>{/each}
        </select>
        <label for={prefix+"-name"}>Name</label><input id={prefix+"-name"} name="name" required maxlength="160" bind:value={name} disabled={session.busy}/>
        {#if requiredParent}
          <label for={prefix+"-parent"}>{labels[requiredParent]}</label>
          <select id={prefix+"-parent"} name="parent" bind:value={parent} required={!catalog} disabled={session.busy}>
            <option value="">{catalog?"Ohne Zuordnung":"Bitte auswählen"}</option>
            {#each candidates as item (item.id)}<option value={item.id}>{item.name}</option>{/each}
          </select>
        {/if}
        {#if !catalog}
          <FacilityFields kind={kind as NodeKind} bind:details bind:address bind:systemType catalog={session.data.catalog}
            nodes={session.data.nodes} {parent} id={saved?.id} busy={session.busy} invalidField={session.invalidField} />
        {:else if kind === "system_type"}
          <label for="catalog-code">Typcode</label><input id="catalog-code" name="code" bind:value={code} required maxlength="24" pattern={"[A-Za-z0-9_\\-]{1,24}"} disabled={session.busy} aria-invalid={session.invalidField === "code" || undefined} />
          <label for="catalog-numberMin">Erste Nummer</label><input id="catalog-numberMin" name="numberMin" type="number" min="1" max="2147483647" bind:value={numberMin} required disabled={session.busy} aria-invalid={session.invalidField === "numberMin" || undefined} />
          <label for="catalog-numberMax">Letzte Nummer</label><input id="catalog-numberMax" name="numberMax" type="number" min={numberMin ?? 1} max="2147483647" bind:value={numberMax} required disabled={session.busy} aria-invalid={session.invalidField === "numberMax" || undefined} />
          {#if session.invalidField === "numberMax"}<p>Der Bereich muss alle bereits verwendeten Nummern enthalten.</p>{/if}
          {#if session.invalidField === "code"}<p>Verwenden Sie einen freien Typcode.</p>{/if}
        {/if}
        {#if catalog}
          <fieldset class="catalog-details" disabled={session.busy}><CatalogFields kind={kind as EntryKind} bind:metadata entries={session.data.catalog} invalidField={session.invalidField} /></fieldset>
        {/if}
        {#if kind==="alarm_definition"}
          <label for="entry-notification">Meldeklasse</label>
          <select id="entry-notification" name="notification" bind:value={notification} disabled={session.busy}>
            <option value="">Ohne Zuordnung</option>
            {#each session.data.catalog.filter((entry)=>entry.kind==="notification_class") as item (item.id)}<option value={item.id}>{item.name}</option>{/each}
          </select>
        {/if}
        <div class="planning-actions"><button type="submit" disabled={session.busy}>Speichern</button><button class="secondary" type="button" disabled={session.busy} onclick={()=>editing=false}>Abbrechen</button></div>
      </form>
    {/if}
  {:else}<p>{catalog?"Sie können diesen Katalog lesen.":"Die Projektstruktur ist schreibgeschützt."}</p>{/if}
</section>
{#if !catalog && session.canWrite}
  {#if options.length && session.data.nodes.length}
    <details class="planning-panel"><summary>Projektverknüpfung verwalten</summary>
      <form method="post" class="planning-form" aria-label="Projektverknüpfung" onsubmit={link}>
        <label for="link-node">Strukturelement</label><select id="link-node" name="node" required bind:value={linkId}><option value="">Bitte auswählen</option>
          {#each session.data.nodes as item (item.id)}<option value={item.id}>{item.name}</option>{/each}</select>
        <label for="link-project">Zielprojekt</label><select id="link-project" name="project" required bind:value={target}><option value="">Bitte auswählen</option>
          {#each options as item (item.id)}<option value={item.id}>{item.name}</option>{/each}</select>
        <label for="link-action">Aktion</label><select id="link-action" name="action" bind:value={linkAction}><option value="node.link">Verknüpfen</option><option value="node.unlink">Verknüpfung lösen</option></select>
        <button type="submit" disabled={session.busy}>{linkAction==="node.link"?"Mit Projekt verknüpfen":"Verknüpfung lösen"}</button>
      </form></details>
  {/if}
  {#if session.project?.role==="owner"}
    <details class="planning-panel"><summary>Weiteres Projekt erstellen</summary>
      <form method="post" class="planning-form" aria-label="Projekt erstellen" onsubmit={createProject}>
        <label for="new-project">Projektname</label><input id="new-project" name="projectName" required maxlength="160" bind:value={newProject}/>
        <button type="submit" disabled={session.busy}>Projekt erstellen</button>
      </form></details>
  {/if}
{/if}

<style>
  .network-detail { margin-block: .8rem; }
  .network-detail h4 { margin: 0 0 .35rem; font-size: .875rem; }
  .network-detail dl { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(100%,10rem),1fr)); gap: .5rem 1rem; margin: 0; padding: .5rem 0; }
  .network-detail dd { margin: .15rem 0 0; font-variant-numeric: tabular-nums; }
  .catalog-details {display:grid;gap:.35rem;border:0;margin:0;padding:0;min-width:0}
  .catalog-details:empty {display:none}
  .structure-heading, .structure-label {
    display: flex;
    align-items: center;
    gap: 0.625rem;
  }
  .structure-heading {
    justify-content: space-between;
    flex-wrap: wrap;
    margin-bottom: 1rem;
  }
  .structure-heading :is(h2, button) { margin: 0; }
  .structure-search { margin-bottom: 0.75rem; }
  .structure-label {
    align-items: flex-start;

    font-size: 0.875rem;
  }
  .structure-label :global(svg) {
    flex: none;
    color: var(--muted);
  }
  .structure-label p { font-size: 0.8125rem; }
  .planning-form { margin-block-start: 1rem; }
  .structure-branch li { display: block; padding: 0; border-block-end: 0; }
  .structure-branch .structure-branch { margin-inline-start: 1rem; padding-inline-start: 0.75rem; border-inline-start: 1px solid var(--border); }
  .structure-row { display: flex; justify-content: space-between; align-items: center; gap: 0.625rem; padding: 0.5rem 0; }
  .structure-label, .structure-label > div { min-width: 0; overflow-wrap: anywhere; }
  .structure-node { font-weight: 650; text-underline-offset: 0.19em; }
  .structure-selected { outline: 2px solid currentColor; outline-offset: 3px; border-radius: 2px; }
  .structure-detail { padding: 0.875rem; border: 1px solid var(--border); border-radius: 0.5rem; margin-block-end: 0.875rem; }
  .structure-detail h3, .structure-detail p { margin: 0.375rem 0; overflow-wrap: anywhere; }
  .structure-path { display: flex; flex-wrap: wrap; padding: 0; gap: 0.375rem; list-style: none; margin: 0; font-size: 0.875rem; }
  .structure-path li + li::before { content: "/"; color: var(--muted); margin-inline-end: 0.375rem; }
  .structure-path li { overflow-wrap: anywhere; }
  @media (max-width: 600px) {
    .structure-branch .structure-branch { margin-inline-start: 0.25rem; padding-inline-start: 0.4375rem; }
    .structure-row { align-items: flex-start; flex-direction: column; }
  }
</style>
