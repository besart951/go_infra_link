<script lang="ts">
  import {onMount} from "svelte";
  import type {PlanningSession,Template} from "./session.svelte";
  import type {CompanyTemplate} from "$lib/templates/session.svelte";
  let {session}:{session:PlanningSession}=$props();
  let library=$state.raw<CompanyTemplate[]>([]);
  let chosen=$state("");
  let available=$derived(library.filter((item)=>!session.data.templates.some((own)=>own.sourceId===item.id)));
  async function loadLibrary(){
    const tenant=session.workspace?.tenantId;
    if(!tenant)return;
    const response=await fetch("/api/templates?tenant="+encodeURIComponent(tenant),{cache:"no-store"});
    if(response.ok)library=(await response.json()).templates;
  }
  onMount(()=>{void loadLibrary();});
  async function importTemplate(item:CompanyTemplate|undefined){
    if(!item)return;
    if(await session.change({action:"import",templateId:item.id,version:item.activeVersion},"templates")){chosen="";await loadLibrary();}
  }
  let devices=$derived(session.rows.filter((row)=>row.kind==="device"));
  let action=$state<"capture"|"apply">("capture");
  let opened=$state(false);
  let template=$state<Template|null>(null);
  let name=$state("");
  let device=$state("");
  let version=$state(1);
  let operation:string|undefined;
  function prepare(mode:"capture"|"apply",item:Template|null) {
    action=mode;template=item;name=mode==="apply"?"":item?.name??"";
    device=devices[0]?.id??"";version=item?.version??1;operation=undefined;opened=true;
  }
  async function submit(event:SubmitEvent) {
    event.preventDefault();
    operation??=crypto.randomUUID();
    const result=await session.change({action,templateId:template?.id,deviceId:action==="capture"?device:undefined,
      name:name.trim(),version:action==="capture"?(template?.version??0):version,operationId:operation},"templates");
    if(result){opened=false;operation=undefined;}
  }
</script>
<section class="planning-panel" aria-labelledby="templates-title">
  <h2 id="templates-title">Objektvorlagen</h2>
  {#if session.data.templates.length}
    <ul class="planning-list">{#each session.data.templates as item (item.id)}
      {@const source=library.find((entry)=>entry.id===item.sourceId)}
      <li><div><strong>{item.name}</strong><p>Version {item.version}{source?` · aus Objektdaten Version ${item.sourceVersion}`:""}</p></div>
        {#if session.canWrite}<div class="planning-actions"><button class="secondary" type="button" onclick={()=>prepare("apply",item)}>Anwenden</button>
          {#if source && source.activeVersion!==item.sourceVersion}<button class="secondary" type="button" disabled={session.busy} onclick={()=>importTemplate(source)}>Auf Version {source.activeVersion} aktualisieren</button>{/if}
          <button type="button" class="secondary" onclick={()=>prepare("capture",item)}>Neue Version</button></div>{/if}</li>
    {/each}</ul>
  {:else}<p>Dieses Projekt enthält noch keine Objektvorlagen.</p>{/if}
  {#if session.canWrite && available.length}
    <form class="planning-form" method="post" aria-label="Aus Objektdaten übernehmen" onsubmit={(event)=>{event.preventDefault();void importTemplate(available.find((item)=>item.id===chosen));}}>
      <label for="library-template">Aus Objektdaten übernehmen</label>
      <select id="library-template" bind:value={chosen} required><option value="">Bitte auswählen</option>
        {#each available as item (item.id)}<option value={item.id}>{item.name} · Version {item.activeVersion}</option>{/each}</select>
      <button type="submit" disabled={session.busy||!chosen}>Übernehmen</button>
    </form>
  {/if}
  {#if session.canWrite && devices.length}<button type="button" onclick={()=>prepare("capture",null)}>Vorlage erfassen</button>{/if}
  {#if session.canWrite && !devices.length}<p>Eine Vorlage benötigt ein Feldgerät als Quelle.</p>{/if}
  {#if session.canWrite && opened}
    <form class="planning-form" method="post" aria-label="Objektvorlage bearbeiten" onsubmit={submit} oninput={()=>operation=undefined}>
      {#if action==="capture"}<label for="source-device">Quellgerät</label><select id="source-device" name="device" required bind:value={device}>
        {#each devices as row (row.id)}<option value={row.id}>{row.values.designation} · {row.values.name}</option>{/each}</select>
      {:else if template}
        <label for="template-version">Vorlagenversion</label><input id="template-version" name="version" type="number" min="1" max={template.version} required bind:value={version}/>
      {/if}
      <label for="template-name">{action==="capture"?"Vorlagenname":"Kennzeichen des neuen Feldgeräts"}</label>
      <input id="template-name" name="name" required maxlength="160" bind:value={name}/>
      <button type="submit" disabled={session.busy}>{action==="capture"?"Vorlage speichern":"Gerät aus Vorlage erstellen"}</button>
    </form>
  {/if}
</section>
