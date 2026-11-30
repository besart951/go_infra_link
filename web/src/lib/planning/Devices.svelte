<script lang="ts">
  import DeviceProjects from "./DeviceProjects.svelte";
  import type {PlanningSession} from "./session.svelte";
  let {session}:{session:PlanningSession}=$props();
  let devices=$derived(session.rows.filter((row)=>row.kind==="device"));
  let selected=$state("");
  let systemId=$state("");
  let typeId=$state("");
  let alarmId=$state("");
  let revision=$state(0);
  let names=$derived(new Map([...session.data.nodes,...session.data.catalog].map((entry)=>[entry.id,entry.name])));
  function select(id:string){
    selected=id;
    const assignment=session.data.assignments.find((item)=>item.deviceId===id);
    systemId=assignment?.systemId??"";typeId=assignment?.typeId??"";alarmId=assignment?.alarmId??"";revision=assignment?.revision??0;
  }
  async function submit(event:SubmitEvent){
    event.preventDefault();
    if(await session.change({action:"device.assign",id:selected,parentId:systemId,typeId,alarmId,expectedRevision:revision})) select("");
  }
</script>
<section class="planning-panel" aria-labelledby="devices-title">
  <h2 id="devices-title" tabindex="-1">Gerätezuordnungen</h2>
  {#if devices.length}
    <ul class="planning-list">
      {#each devices as row (row.id)}
        {@const assignment=session.data.assignments.find((item)=>item.deviceId===row.id)}
        <li><div><strong>{row.values.designation} · {row.values.name}</strong>
          {#if assignment}
            <dl class="compact-dl"><div><dt>Anlage</dt><dd>{names.get(assignment.systemId)??"Keine"}</dd></div>
              <div><dt>Feldgerätetyp</dt><dd>{names.get(assignment.typeId)??"Keiner"}</dd></div>
              <div><dt>Alarmdefinition</dt><dd>{names.get(assignment.alarmId)??"Keine"}</dd></div></dl>
          {:else}<p>Keine Zuordnungen</p>{/if}
          <DeviceProjects {session} {row} />
        </div>
          {#if session.canWrite}<button type="button" class="secondary" aria-label={"Zuordnungen für "+row.values.designation+" bearbeiten"} onclick={()=>select(row.id)}>Zuordnen</button>{/if}
        </li>
      {/each}
    </ul>
    {#if selected && session.canWrite}
      <form class="planning-form" method="post" aria-label="Gerät zuordnen" onsubmit={submit}>
        <label for="device-system">Anlage</label><select id="device-system" name="system" bind:value={systemId}><option value="">Keine</option>
          {#each session.data.nodes.filter((item)=>item.kind==="system") as item (item.id)}<option value={item.id}>{item.name}</option>{/each}</select>
        <label for="device-type">Feldgerätetyp</label><select id="device-type" name="type" bind:value={typeId}><option value="">Keiner</option>
          {#each session.data.catalog.filter((item)=>item.kind==="device_type") as item (item.id)}<option value={item.id}>{item.name}</option>{/each}</select>
        <label for="device-alarm">Alarmdefinition</label><select id="device-alarm" name="alarm" bind:value={alarmId}><option value="">Keine</option>
          {#each session.data.catalog.filter((item)=>item.kind==="alarm_definition") as item (item.id)}<option value={item.id}>{item.name}</option>{/each}</select>
        <button type="submit" disabled={session.busy}>Zuordnungen speichern</button>
      </form>
    {/if}
  {:else}<p>Erstellen Sie zuerst ein Feldgerät im Projekteditor.</p>{/if}
</section>
