<script lang="ts">
  import {onMount} from "svelte";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";import "$lib/workspace/workspace.css";import "$lib/planning/planning.css";
  import {readWorkspace, WorkspaceError, type Workspace} from "$lib/workspace/api";
  import type {Facility} from "$lib/planning/session.svelte";
  import {jobs, structure, createJob, readWorkbook, downloadUrl, JobError, kindNames, type JobKind, type JobState, type JobInput} from "$lib/jobs/api";

  let projectId=$state("");
  let workspace=$state.raw<Workspace|null>(null);
  let project=$derived(workspace?.projects.find((entry)=>entry.id===projectId));
  let jobState=$state.raw<JobState>({jobs:[],notifications:[]});
  let phase=$state<"loading"|"ready"|"denied"|"error"|"missing">("loading");
  let kind=$state<JobKind>("export");
  let file=$state<File|null>(null);
  let source=$state("");let target=$state("");let parent=$state("");
  let cabinets=$state.raw<Facility[]>([]);let buildings=$state.raw<Facility[]>([]);
  let fileInvalid=$state(false);
  let busy=$state(false);let syncing=$state(false);let notice=$state("");let issue=$state("");
  let targets=$derived(workspace?.projects.filter((entry)=>entry.canWrite&&entry.id!==projectId)??[]);
  let structureError=$state("");
  let targetBusy=$state(false);
  let operation:string|undefined;
  let timer:ReturnType<typeof setTimeout>|undefined;
  let life:AbortController;
  let started=false;
  let sourceLoaded=$state(false);
  const labels:Record<string,string>={queued:"In Warteschlange",running:"In Bearbeitung",completed:"Abgeschlossen",failed:"Fehlgeschlagen",revoked:"Zugriff entzogen"};
  const errors:Record<string,string>={invalid_workbook:"Die Datei ist keine gültige InfraLink-Arbeitsmappe.",invalid_cell:"Der Zellwert ist ungültig.",stale_revision:"Der Projektstand hat sich seit dem Export geändert.",invalid_target:"Prüfen Sie das Zielprojekt und die übergeordnete Zuordnung.",job_failed:"Der Auftrag konnte nicht abgeschlossen werden.",access_denied:"Der Zugriff wurde entzogen."};
  const fields:Record<string,string>={designation:"Kennzeichen",name:"Name",fixedText:"Fixtext",softwareType:"Objekttyp",softwareNumber:"Objektnummer",revision:"Revision",parentId:"Übergeordneter Eintrag",rowId:"Zeilen-ID",kind:"Art",address:"Adresse"};
  const formatDate=(text:string)=>new Intl.DateTimeFormat("de-CH",{dateStyle:"short",timeStyle:"short"}).format(new Date(text));
  function mayWrite(type:JobKind){return type==="copy"||type==="import";}
  function resetDraft(){operation=undefined;issue="";notice="";fileInvalid=false;}
  async function readSource(){
    try{
      cabinets=(await structure(projectId,life.signal)).nodes.filter((node)=>node.kind==="cabinet");
      sourceLoaded=true;structureError="";
    } catch {structureError="Die Schaltschränke konnten nicht geladen werden.";}
  }
  async function loadTarget(id:string) {
    target=id;parent="";buildings=[];resetDraft();
    if(!id)return;
    targetBusy=true;structureError="";
    try{
      const data=await structure(id,life.signal);
      if(target===id)buildings=data.nodes.filter((node)=>node.kind==="building");
    }catch{if(target===id)structureError="Die Gebäude des Zielprojekts konnten nicht geladen werden.";}
    finally{if(target===id)targetBusy=false;}
  }
  function schedule(){
    clearTimeout(timer);
    if(life.signal.aborted||phase==="denied"||document.hidden)return;
    timer=setTimeout(()=>void refresh(), jobState.jobs.some((job)=>job.status==="queued"||job.status==="running")?1000:5000);
  }
  async function refresh(){
    if(syncing||!projectId||life.signal.aborted)return;
    syncing=true;
    try{
      const [data,access]=await Promise.all([jobs(projectId,life.signal),readWorkspace()]);
      if(life.signal.aborted)return;
      if(!access.projects.some((entry)=>entry.id===projectId))throw new JobError(403,"access_denied");
      const changed=data.jobs.filter(job=> {
        const previous=jobState.jobs.find(item=>item.id===job.id);
        return previous && previous.status!==job.status;
      });
      if(changed.length) notice=changed.map(job=>kindNames[job.kind]+" · "+(labels[job.status]??"Aktualisiert")).join(". ");
      workspace=access;jobState=data;phase="ready";
      if(!project?.canWrite&&mayWrite(kind)){kind="export";file=null;source="";target="";parent="";resetDraft();}
    }catch(error){
      if(life.signal.aborted)return;
      if((error instanceof JobError || error instanceof WorkspaceError)&&[401,403,404].includes(error.status)){
        phase="denied";workspace=null;jobState={jobs:[],notifications:[]};file=null;cabinets=[];buildings=[];
      }else phase="error";
    }finally{syncing=false;schedule();}
  }
  function visibility(){
    if(!started)return;
    clearTimeout(timer);
    if(!document.hidden)void refresh();
  }
  function pickKind(type:JobKind){
    kind=type;resetDraft();
    if(type==="copy"&&!sourceLoaded)void readSource();
  }
  async function enqueue(event:SubmitEvent){
    event.preventDefault();
    if(busy||!project||mayWrite(kind)&&!project.canWrite)return;
    issue="";notice="";
    if(kind==="import"&&(!file||!file.size||file.size>2*1024*1024||!file.name.toLowerCase().endsWith(".xlsx"))){
      fileInvalid=true;issue="Wählen Sie eine .xlsx-Datei mit höchstens 2 MiB.";document.getElementById("job-file")?.focus();return;
    }
    if(kind==="copy"&&(!source||!target||!parent)){issue="Wählen Sie Schaltschrank, Zielprojekt und Gebäude.";return;}
    busy=true;operation??=crypto.randomUUID();
    try{
      const input:JobInput={kind,operationId:operation};
      if(kind==="import"&&file)input.workbook=await readWorkbook(file);
      if(kind==="copy")Object.assign(input,{nodeId:source,targetProjectId:target,parentId:parent});
      await createJob(projectId,input,life.signal);operation=undefined;
      notice="Auftrag eingereiht.";await refresh();
    }catch(error){
      if(error instanceof JobError && error.status<500)operation=undefined;
      issue=error instanceof JobError && error.code in errors?errors[error.code]:"Der Auftrag wurde nicht bestätigt. Sie können es erneut versuchen.";
      if(error instanceof JobError && [401,403].includes(error.status))void refresh();
    }finally{busy=false;}
  }
  onMount(()=>{
    life=new AbortController();started=true;projectId=new URLSearchParams(location.search).get("project")??"";
    if(projectId)void refresh();else phase="missing";
    return ()=>{started=false;life.abort();clearTimeout(timer);};
  });
</script>
<svelte:document onvisibilitychange={visibility}/>
<svelte:head><title>Aufträge · InfraLink</title></svelte:head>
<div class="workspace planning"><header><div class="topbar"><span class="wordmark">InfraLink</span>
  <a href={projectId?"/planung?project="+encodeURIComponent(projectId):"/workspace"}>Zur Projektplanung</a></div></header>
  <main><h1>Aufträge</h1>
    {#if phase==="loading"}<p role="status">Aufträge werden geladen …</p>
    {:else if phase==="missing"}<p>Wählen Sie ein Projekt im Arbeitsbereich aus.</p><a href="/workspace">Zum Arbeitsbereich</a>
    {:else if phase==="denied"}<p role="alert">Sie haben keinen Zugriff auf die Aufträge dieses Projekts.</p>
    {:else if phase==="error"}<p role="alert">Die Aufträge konnten nicht geladen werden.</p><button onclick={refresh} type="button">Erneut laden</button>
    {:else if project}
      <p>{project.name}{project.canWrite?"":" · Schreibgeschützt"}</p>
      <section class="planning-panel"><h2>Auftrag erstellen</h2>
        <form method="post" class="planning-form" aria-label="Auftrag erstellen" onsubmit={enqueue}>
          <label for="job-kind">Auftragsart</label><select id="job-kind" name="kind" value={kind} disabled={busy} onchange={(event)=>pickKind(event.currentTarget.value as JobKind)}>
            {#each Object.entries(kindNames) as [id,label] (id)}{#if project.canWrite||!mayWrite(id as JobKind)}<option value={id}>{label}</option>{/if}{/each}
          </select>
          {#if kind==="import"}
            <label for="job-file">Arbeitsmappe (.xlsx)</label><p id="job-limit">Höchstens 2 MiB und 5000 Zeilen.</p>
            <input id="job-file" type="file" name="workbook" accept=".xlsx" aria-invalid={fileInvalid} aria-describedby={fileInvalid?"job-limit job-error":"job-limit"} required disabled={busy}
              onchange={(event)=>{file=event.currentTarget.files?.[0]??null;resetDraft();}}/>
          {:else if kind==="copy"}
            {#if structureError}<p role="alert">{structureError}</p><button type="button" class="secondary" onclick={()=>target?loadTarget(target):readSource()}>Auswahl neu laden</button>{/if}
            <label for="job-node">Schaltschrank</label><select id="job-node" name="cabinet" required bind:value={source} onchange={resetDraft} disabled={busy}><option value="">Bitte auswählen</option>
              {#each cabinets as node(node.id)}<option value={node.id}>{node.name}</option>{/each}</select>
            {#if sourceLoaded&&!cabinets.length}<p>Das Projekt enthält keine Schaltschränke.</p>{/if}
            <label for="job-target">Zielprojekt</label><select id="job-target" name="target" required value={target} onchange={(event)=>loadTarget(event.currentTarget.value)} disabled={busy}><option value="">Bitte auswählen</option>
              {#each targets as item(item.id)}<option value={item.id}>{item.name}</option>{/each}</select>
            {#if !targets.length}<p>Zum Kopieren benötigen Sie ein weiteres Projekt mit Schreibzugriff.</p>{/if}
            <label for="job-parent">Gebäude im Zielprojekt</label><select id="job-parent" name="parent" required bind:value={parent} onchange={resetDraft} disabled={!target||targetBusy||busy}><option value="">Bitte auswählen</option>
              {#each buildings as item(item.id)}<option value={item.id}>{item.name}</option>{/each}</select>
            {#if target&&!targetBusy&&!buildings.length}<p>Im Zielprojekt fehlt ein verfügbares Gebäude.</p>{/if}
          {/if}
          <button type="submit" disabled={busy||kind==="copy"&&(!source||!parent)}>Auftrag starten</button>
          {#if issue}<p id="job-error" role="alert">{issue}</p>{/if}<p role="status">{notice}</p>
        </form>
      </section>
      <section class="planning-panel"><h2>Auftragsverlauf</h2>
        {#if jobState.jobs.length}<ul class="planning-list">{#each jobState.jobs as job (job.id)}
          <li data-job-id={job.id}><div><strong>{kindNames[job.kind]}</strong><p>{labels[job.status]??"Unbekannter Stand"} · <time datetime={job.createdAt}>{formatDate(job.createdAt)}</time></p>
            {#if job.detail?.code}<p>{errors[job.detail.code]??"Auftrag fehlgeschlagen."}
              {job.detail.row ? " Zeile " + job.detail.row + "." : ""}{job.detail.field ? " Feld " + (fields[job.detail.field] ?? job.detail.field) + "." : ""}</p>{/if}</div>
            {#if job.status==="completed"&&(job.kind==="export"||job.kind==="handoff")}
              <a download href={downloadUrl(projectId,job.id)}>{job.kind==="export"?"Excel herunterladen":"Übergabebericht herunterladen"}</a>{/if}
          </li>{/each}</ul>{:else}<p>Es sind noch keine Aufträge vorhanden.</p>{/if}
      </section>
      <section class="planning-panel"><h2>Mitteilungen</h2>
        {#if jobState.notifications.length}<ul class="planning-list">{#each jobState.notifications as note(note.jobId)}
          {@const job=jobState.jobs.find((item)=>item.id===note.jobId)}
          <li><div><strong>{job?kindNames[job.kind]:"Projektauftrag"}</strong><p>{job?labels[job.status]:"Neue Mitteilung"} · <time datetime={note.at}>{formatDate(note.at)}</time></p></div></li>
        {/each}</ul>{:else}<p>Keine neuen Mitteilungen.</p>{/if}
      </section>
    {/if}
  </main>
</div>
