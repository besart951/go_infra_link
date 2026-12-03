<script lang="ts">
  import type {PlanningSession,Template} from "./session.svelte";
  let {session}:{session:PlanningSession}=$props();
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
      <li><div><strong>{item.name}</strong><p>Version {item.version}</p></div>
        {#if session.canWrite}<div class="planning-actions"><button class="secondary" type="button" onclick={()=>prepare("apply",item)}>Anwenden</button>
          <button type="button" class="secondary" onclick={()=>prepare("capture",item)}>Neue Version</button></div>{/if}</li>
    {/each}</ul>
  {:else}<p>Dieses Projekt enthält noch keine Objektvorlagen.</p>{/if}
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
