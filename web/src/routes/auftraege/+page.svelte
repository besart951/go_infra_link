<script lang="ts">
  import {onMount, tick} from "svelte";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";import "$lib/workspace/workspace.css";import "$lib/planning/planning.css";
  import ClipboardList from "@lucide/svelte/icons/clipboard-list";
  import WorkspaceShell from "$lib/workspace/WorkspaceShell.svelte";
  import ProjectHeader from "$lib/workspace/ProjectHeader.svelte";
  import {roleNames} from "$lib/workspace/api";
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
    if(projectId) {
      const section = window.location.hash === "#mitteilungen";
      void refresh().then(async () => {
        if (!section) return;
        await tick();
        document.getElementById("mitteilungen")?.scrollIntoView();
      });
    } else phase="missing";
    return ()=>{started=false;life.abort();clearTimeout(timer);};
  });
</script>
<svelte:document onvisibilitychange={visibility}/>
<svelte:head><title>Excel · InfraLink</title></svelte:head>
<div class="workspace planning">
  <WorkspaceShell area="jobs" title="Excel" {workspace} projectId={project?.id} projectName={project?.name}>
    {#if project}
      <ProjectHeader projectId={project.id} name={project.name} detail={roleNames[project.role]} readOnly={!project.canWrite} active="excel" />
    {:else}
      <div class="infra-page-heading">
        <h1><ClipboardList size={22} aria-hidden="true" />Excel &amp; Aufträge</h1>
      </div>
    {/if}
    {#if phase==="loading"}<p role="status">Aufträge werden geladen …</p>
    {:else if phase==="missing"}<p>Wählen Sie ein Projekt im Arbeitsbereich aus.</p><a href="/workspace">Zum Arbeitsbereich</a>
    {:else if phase==="denied"}<p role="alert">Sie haben keinen Zugriff auf die Aufträge dieses Projekts.</p>
    {:else if phase==="error"}<p role="alert">Die Aufträge konnten nicht geladen werden.</p><button onclick={refresh} type="button">Erneut laden</button>
    {:else if project}
      <div class="transfers">
        <section class="transfer-panel" aria-labelledby="new-job-heading">
          <div class="panel-heading">
            <h2 id="new-job-heading">Auftrag erstellen</h2>
            <p class="scope">{project.name}{#if !project.canWrite}<span> · Schreibgeschützt</span>{/if}</p>
          </div>
          <form method="post" class="transfer-form" aria-label="Auftrag erstellen" onsubmit={enqueue}>
            <div class="form-row">
              <div class="field">
                <label for="job-kind">Auftragsart</label>
                <select id="job-kind" name="kind" value={kind} disabled={busy} onchange={(event)=>pickKind(event.currentTarget.value as JobKind)}>
                  {#each Object.entries(kindNames) as [id,label] (id)}
                    {#if project.canWrite||!mayWrite(id as JobKind)}<option value={id}>{label}</option>{/if}
                  {/each}
                </select>
              </div>
              {#if kind==="import"}
                <div class="field">
                  <label for="job-file">Arbeitsmappe (.xlsx)</label>
                  <input id="job-file" type="file" name="workbook" accept=".xlsx" aria-invalid={fileInvalid} aria-describedby={fileInvalid?"job-limit job-error":"job-limit"} required disabled={busy}
                    onchange={(event)=>{file=event.currentTarget.files?.[0]??null;resetDraft();}}/>
                  <p class="hint" id="job-limit">Höchstens 2 MiB und 5000 Zeilen.</p>
                </div>
              {:else if kind==="copy"}
                <div class="field">
                  <label for="job-node">Schaltschrank</label>
                  <select id="job-node" name="cabinet" required bind:value={source} onchange={resetDraft} disabled={busy} aria-describedby={sourceLoaded&&!cabinets.length?"job-source-hint":undefined}>
                    <option value="">Bitte auswählen</option>
                    {#each cabinets as node(node.id)}<option value={node.id}>{node.name}</option>{/each}
                  </select>
                  {#if sourceLoaded&&!cabinets.length}<p class="hint" id="job-source-hint">Das Projekt enthält keine Schaltschränke.</p>{/if}
                </div>
                <div class="field">
                  <label for="job-target">Zielprojekt</label>
                  <select id="job-target" name="target" required value={target} onchange={(event)=>loadTarget(event.currentTarget.value)} disabled={busy} aria-describedby={!targets.length?"job-target-hint":undefined}>
                    <option value="">Bitte auswählen</option>
                    {#each targets as item(item.id)}<option value={item.id}>{item.name}</option>{/each}
                  </select>
                  {#if !targets.length}<p class="hint" id="job-target-hint">Zum Kopieren benötigen Sie ein weiteres Projekt mit Schreibzugriff.</p>{/if}
                </div>
                <div class="field">
                  <label for="job-parent">Gebäude im Zielprojekt</label>
                  <select id="job-parent" name="parent" required bind:value={parent} onchange={resetDraft} disabled={!target||targetBusy||busy} aria-describedby={target&&!targetBusy&&!buildings.length?"job-parent-hint":undefined}>
                    <option value="">Bitte auswählen</option>
                    {#each buildings as item(item.id)}<option value={item.id}>{item.name}</option>{/each}
                  </select>
                  {#if target&&!targetBusy&&!buildings.length}<p class="hint" id="job-parent-hint">Im Zielprojekt fehlt ein verfügbares Gebäude.</p>{/if}
                </div>
              {/if}
            </div>
            {#if kind==="copy"&&structureError}
              <p role="alert" class="feedback">{structureError}</p>
              <button type="button" class="retry" onclick={()=>target?loadTarget(target):readSource()}>Auswahl neu laden</button>
            {/if}
            <div class="form-actions">
              <button type="submit" class="start-job" disabled={busy||kind==="copy"&&(!source||!parent)}>Auftrag starten</button>
              <p class="live-notice" role="status">{notice}</p>
            </div>
            {#if issue}<p id="job-error" class="feedback" role="alert">{issue}</p>{/if}
          </form>
        </section>
        <div class="job-columns">
          <section class="transfer-panel" aria-labelledby="job-history-heading">
            <div class="panel-heading"><h2 id="job-history-heading">Auftragsverlauf</h2></div>
            {#if jobState.jobs.length}
              <ul class="activity-list">
                {#each jobState.jobs as job (job.id)}
                  <li data-job-id={job.id} id={"auftrag-"+job.id} tabindex="-1">
                    <div class="entry-summary">
                      <strong>{kindNames[job.kind]}</strong>
                      <time datetime={job.createdAt}>{formatDate(job.createdAt)}</time>
                    </div>
                    <span class="job-status" data-status={job.status}>{labels[job.status]??"Unbekannter Stand"}</span>
                    {#if job.detail?.code}<p class="job-detail">{errors[job.detail.code]??"Auftrag fehlgeschlagen."}
                      {job.detail.row ? " Zeile " + job.detail.row + "." : ""}{job.detail.field ? " Feld " + (fields[job.detail.field] ?? job.detail.field) + "." : ""}</p>{/if}
                    {#if job.status==="completed"&&(job.kind==="export"||job.kind==="handoff")}
                      <a class="download" download href={downloadUrl(projectId,job.id)}>{job.kind==="export"?"Excel herunterladen":"Übergabebericht herunterladen"}</a>
                    {/if}
                  </li>
                {/each}
              </ul>
            {:else}<p class="empty">Es sind noch keine Aufträge vorhanden.</p>{/if}
          </section>
          <section class="transfer-panel" id="mitteilungen" aria-labelledby="job-notes-heading">
            <div class="panel-heading"><h2 id="job-notes-heading">Mitteilungen</h2></div>
            {#if jobState.notifications.length}
              <ul class="activity-list inbox">
                {#each jobState.notifications as note(note.jobId)}
                  {@const job=jobState.jobs.find((item)=>item.id===note.jobId)}
                  <li>
                    <div class="entry-summary">
                      {#if job}<a class="job-reference" href={"#auftrag-"+job.id}>{kindNames[job.kind]}</a>{:else}<strong>Projektauftrag</strong>{/if}
                      <time datetime={note.at}>{formatDate(note.at)}</time>
                    </div>
                    <p class="note-state">{job?labels[job.status]??"Aktualisiert":"Neue Mitteilung"}</p>
                  </li>
                {/each}
              </ul>
            {:else}<p class="empty">Keine neuen Mitteilungen.</p>{/if}
          </section>
        </div>
      </div>
    {/if}
  </WorkspaceShell>
</div>

<style>
  .transfers {
    display: grid;
    gap: 16px;
    container-type: inline-size;
    color: var(--foreground);
  }
  .transfer-panel {
    min-width: 0;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 10px;
    scroll-margin-block-start: 5rem;
  }
  .panel-heading {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 4px 16px;
    padding: 12px 16px;
    border-bottom: 1px solid var(--border);
  }
  .panel-heading h2 {
    margin: 0;
    font-size: 0.9375rem;
    font-weight: 600;
    line-height: 1.45;
    letter-spacing: -0.015em;
  }
  .scope, .hint, .note-state, .entry-summary time, .transfer-form .live-notice {
    margin: 0;
    color: var(--muted);
    font-size: 0.8125rem;
    line-height: 1.45;
  }
  .scope {
    overflow-wrap: anywhere;
  }
  .transfer-form {
    display: grid;
    gap: 12px;
    padding: 16px;
  }
  .form-row {
    display: grid;
    grid-template-columns: repeat(auto-fit,minmax(min(100%,13rem),1fr));
    gap: 12px;
    align-items: start;
  }
  .field {
    min-width: 0;
    max-width: 30rem;
    display: grid;
    gap: 5px;
  }
  .field label {
    display: block;
    margin: 0;
    color: var(--foreground);
    font-size: .8125rem;
    font-weight: 500;
  }
  .field :is(select,input) {
    min-width: 0;
    width: 100%;
    min-height: 36px;
    padding: 5px 10px;
    border: 1px solid var(--muted);
    border-radius: 6px;
    color: var(--foreground);
    background: var(--background);
    font: inherit;
    font-size: .875rem;
  }
  .field input::file-selector-button {
    margin-inline-end: 8px;
    padding: 3px 8px;
    border: 1px solid var(--border);
    border-radius: 4px;
    background: var(--recessed,var(--surface));
    color: var(--foreground);
    font: inherit;
    cursor: pointer;
  }
  .field [aria-invalid="true"] { outline: 1px solid var(--primary-text,var(--foreground)); }
  .form-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
  .start-job, .retry, .download {
    width: fit-content;
    min-height: 36px;
    margin: 0;
    padding: 6px 12px;
    border: 1px solid var(--border);
    border-radius: 6px;
    font-size: .8125rem;
    font-weight: 500;
  }
  .start-job {
    border-color: transparent;
    color: var(--background);
    background: var(--primary,var(--foreground));
  }
  .retry, .download {
    background: var(--background);
    color: var(--foreground);
  }
  .transfer-panel a:hover { text-decoration: underline; }
  .job-columns { display: grid; align-items: start; gap: 16px; }
  .activity-list { padding: 0; margin: 0; list-style: none; }
  .activity-list li {
    display: grid;
    grid-template-columns: minmax(0,1fr) auto;
    align-items: center;
    gap: 6px 12px;
    padding: 12px 16px;
    scroll-margin-block-start: 5rem;
  }
  .activity-list li + li { border-top: 1px solid var(--border); }
  .entry-summary { display: grid; gap: 2px; min-width: 0; }
  .entry-summary strong, .job-reference { color: var(--foreground); font-size: .875rem; font-weight: 500; overflow-wrap: anywhere; }
  .job-reference { width: fit-content; text-underline-offset: 3px; }
  .entry-summary time { font-variant-numeric: tabular-nums; }
  .job-status {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 2px 7px;
    border: 1px solid var(--border);
    border-radius: 5px;
    background: var(--recessed,var(--surface));
    color: var(--muted);
    font-size: .75rem;
    line-height: 1.5;
  }
  .job-status[data-status="failed"], .job-status[data-status="revoked"] {
    color: var(--primary-text,var(--foreground));
    border-color: currentColor;
  }
  .job-status[data-status="running"]::before, .job-status[data-status="queued"]::before {
    content: "";
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: currentColor;
  }
  .job-detail, .feedback {
    grid-column: 1 / -1;
    color: var(--primary-text,var(--foreground));
    font-size: .8125rem;
    line-height: 1.5;
    overflow-wrap: anywhere;
  }
  .download { display: inline-flex; align-items: center; grid-column: 1 / -1; text-decoration: none; }
  .empty { padding: 16px; color: var(--muted); font-size: .875rem; }
  .inbox li { display: block; }
  .inbox .note-state { margin-top: 4px; }
  .transfers :is(select,input,button,a,li):focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  @container (min-width: 52rem) { .job-columns { grid-template-columns: minmax(0,1.75fr) minmax(16rem,1fr); } }
  @media (pointer: coarse), (max-width: 760px) {
    .field :is(select,input) { min-height: 44px; font-size: 1rem; }
    .start-job, .retry, .download { min-height: 44px; }
    .job-reference { display: inline-flex; align-items: center; min-height: 40px; }
  }
</style>
