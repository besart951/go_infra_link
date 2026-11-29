<script lang="ts">
  import { tick } from "svelte";
  import { nodeLabels, entryLabels, type PlanningSession, type Facility, type Entry, type EntryKind, type NodeKind } from "./session.svelte";
  let {session, catalog = false}: {session:PlanningSession;catalog?:boolean}=$props();
  type Item = Facility | Entry;
  const parents:Partial<Record<NodeKind|EntryKind,NodeKind|EntryKind>>={cabinet:"building",controller:"cabinet",system:"controller",device_type:"system_part",alarm_definition:"alarm_field"};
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
  let requiredParent=$derived(parents[kind]);
  let candidates=$derived(items.filter((entry)=>entry.kind===requiredParent));
  let parentNames=$derived(new Map(items.map((item)=>[item.id,item.name])));
  let newProject=$state("");
  let linkId=$state("");
  let target=$state("");
  let linkAction=$state("node.link");
  let options=$derived(session.workspace?.projects.filter((item)=>item.canWrite && item.id!==session.id)??[]);

  async function edit(item:Item|null) {
    saved=item;kind=item?.kind??(catalog?"system_part":"building");name=item?.name??"";
    parent=item?.parentId??"";address=item&&"address" in item?item.address:"";
    notification=item&&"notificationId" in item?item.notificationId:"";deleting=null;editing=true;
    await tick();document.getElementById(prefix+"-name")?.focus();
  }
  function selectKind(event:Event&{currentTarget:HTMLSelectElement}) {
    kind=event.currentTarget.value as typeof kind;parent="";notification="";address="";
  }
  async function submit(event:SubmitEvent) {
    event.preventDefault();
    const result=await session.change({action:prefix+(saved?".update":".create"),id:saved?.id,expectedRevision:saved?.revision,
      kind,name:name.trim(),parentId:requiredParent?parent:"",...(catalog?{notificationId:kind==="alarm_definition"?notification:""}:{address:kind==="controller"?address.trim():""})});
    if(result){editing=false;saved=null;await tick();document.getElementById(prefix+"-add")?.focus();}
  }
  async function remove() {
    if (!deleting) return;
    const result=await session.change({action:prefix+".delete",id:deleting.id,expectedRevision:deleting.revision});
    if(result) deleting=null;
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
  <h2 id={prefix+"-title"}>{catalog?"Katalog und Alarme":"Gebäude und Anlagen"}</h2>
  {#if items.length}
    <ul class="planning-list">
      {#each items as item (item.id)}
        <li>
          <div><strong>{item.name}</strong><p>{labels[item.kind]}{item.parentId?" · "+(parentNames.get(item.parentId)??"Übergeordneter Eintrag"):""}
            {#if "address" in item && item.address} · <span class="technical">{item.address}</span>{/if}
            {#if "notificationId" in item && item.notificationId} · {parentNames.get(item.notificationId)??"Meldeklasse"}{/if}</p></div>
          {#if writable}
            <div class="planning-actions">
              <button class="secondary" type="button" aria-label={item.name+" bearbeiten"} disabled={session.busy} onclick={()=>edit(item)}>Bearbeiten</button>
              <button class="secondary" type="button" aria-label={item.name+" löschen"} disabled={session.busy} onclick={()=>{deleting=item;editing=false;}}>Löschen</button>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {:else}<p>{catalog?"Der Katalog enthält noch keine Einträge.":"Das Projekt enthält noch keine Gebäude oder Anlagen."}</p>{/if}
  {#if writable}
    {#if deleting}
      <div class="confirm-delete"><p>«{deleting.name}» endgültig löschen?</p>
        <button type="button" disabled={session.busy} onclick={remove}>Endgültig löschen</button>
        <button type="button" class="secondary" onclick={()=>deleting=null}>Abbrechen</button>
      </div>
    {/if}
    <button id={prefix+"-add"} type="button" disabled={session.busy} onclick={()=>edit(null)}>{catalog?"Katalogeintrag erstellen":"Strukturelement erstellen"}</button>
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
        {#if kind==="controller"}<label for="controller-address">IP-Adresse (optional)</label><input id="controller-address" name="address" bind:value={address} disabled={session.busy}/>{/if}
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
