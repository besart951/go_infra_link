<script lang="ts">
  import {entryLabels,nodeLabels,type History,type PlanningSession} from "./session.svelte";
  let {session}:{session:PlanningSession}=$props();
  let confirmation=$state<{id:string;revision:number;operation:string}|null>(null);
  const terms:Record<string,string>={...nodeLabels,...entryLabels,facility:"Strukturelement",catalog:"Katalogeintrag",assignment:"Gerätezuordnung",device:"Feldgerät",bacnet:"BACnet-Objekt",
    "node.create":"Erstellt","node.update":"Geändert","node.restore":"Wiederhergestellt","node.delete":"Gelöscht","node.link":"Verknüpft","node.unlink":"Verknüpfung gelöst",
    "catalog.create":"Erstellt","catalog.update":"Geändert","catalog.delete":"Gelöscht","device.assign":"Zugeordnet","@create":"Erstellt","@restore":"Wiederhergestellt",
    designation:"Kennzeichen",fixedText:"Fixtext",softwareType:"Objekttyp",softwareNumber:"Objektnummer",name:"Name",kind:"Art",address:"IP-Adresse",
    parentId:"Übergeordneter Eintrag",notificationId:"Meldeklasse",typeId:"Feldgerätetyp",systemId:"Anlage",alarmId:"Alarmdefinition",deviceId:"Feldgerät"};
  let references=$derived(new Map([...session.data.nodes,...session.data.catalog].map((item)=>[item.id,item.name])));
  function entries(value:unknown):[string,string][] {
    if (value===null||value===undefined) return [];
    if (typeof value!=="object") return [["Wert",String(value)]];
    return Object.entries(value).flatMap(([key,item]):[string,string][]=>{
      if (key==="values" && typeof item==="object") return entries(item);
      if (!(key in terms)||!item) return [];
      return [[terms[key],references.get(String(item))??terms[String(item)]??String(item)]];
    });
  }
  function title(h:History){
    const state=h.after??h.before;
    if(state && typeof state==="object" && "name" in state) return String(state.name);
    return session.rows.find((row)=>row.id===h.entityId)?.values.name ?? terms[h.kind] ?? "Eintrag";
  }
  function current(h:History){
    if(!h.after)return undefined;
    if(h.kind==="facility" && ["node.create","node.update","node.restore"].includes(h.action))return session.data.nodes.find((item)=>item.id===h.entityId)?.revision;
    if(h.id.startsWith("e/"))return session.rows.find((row)=>row.id===h.entityId)?.revision;
    return undefined;
  }
  async function restore(){
    if(!confirmation)return;
    const result=await session.change({entryId:confirmation.id,expectedRevision:confirmation.revision,operationId:confirmation.operation},"restore");
    if(result)confirmation=null;
  }
</script>
<section class="planning-panel" aria-labelledby="history-title">
  <h2 id="history-title">Änderungsverlauf</h2>
  {#if session.history.length}
    {#each session.history as item (item.id)}
      {@const revision=current(item)}
      <details class="history-entry">
        <summary>{title(item)} · {terms[item.action]??"Änderung"} · Revision {item.revision}</summary>
        <p>{item.actor} · <time datetime={item.at}>{new Intl.DateTimeFormat("de-CH",{dateStyle:"short",timeStyle:"short"}).format(new Date(item.at))}</time></p>
        <div class="history-comparison">
          {#each [{label:"Vorher",value:item.before},{label:"Nachher",value:item.after}] as side (side.label)}
            <section><h3>{side.label}</h3>
              {#if entries(side.value).length}<dl>{#each entries(side.value) as [label,value] (label)}<div><dt>{label}</dt><dd>{value}</dd></div>{/each}</dl>
              {:else}<p>Kein Stand vorhanden</p>{/if}
            </section>
          {/each}
        </div>
        {#if session.canWrite && revision!==undefined && revision>item.revision}
          {#if confirmation?.id===item.id}
            <p>Den angezeigten Stand als neue Revision speichern?</p>
            <button type="button" disabled={session.busy} onclick={restore}>Wiederherstellung bestätigen</button>
            <button type="button" class="secondary" onclick={()=>confirmation=null}>Abbrechen</button>
          {:else}
            <button type="button" class="secondary" onclick={()=>confirmation={id:item.id,revision,operation:crypto.randomUUID()}}>Diesen Stand wiederherstellen</button>
          {/if}
        {/if}
      </details>
    {/each}
  {:else}<p>Für dieses Projekt sind noch keine Änderungen erfasst.</p>{/if}
</section>
