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
  import {jobs, structure, createJob, previewImport, readWorkbook, downloadUrl, JobError, kindNames, type JobKind, type JobState, type JobInput, type ImportPreview} from "$lib/jobs/api";

  type Form="export"|"import"|"handoff"|"copy";
  let projectId=$state("");
  let workspace=$state.raw<Workspace|null>(null);
  let project=$derived(workspace?.projects.find((entry)=>entry.id===projectId));
  let jobState=$state.raw<JobState>({jobs:[],notifications:[]});
  let phase=$state<"loading"|"ready"|"denied"|"error"|"missing">("loading");
  let scope=$state<"project"|"selection">("project");
  let selected=$state<string[]>([]);
  let nodes=$state.raw<Facility[]>([]);
  let nodesLoaded=$state(false);
  let file=$state<File|null>(null);
  let workbook="";
  let preview=$state.raw<ImportPreview|null>(null);
  let source=$state("");let target=$state("");let parent=$state("");
  let buildings=$state.raw<Facility[]>([]);
  let fileInvalid=$state(false);
  let busy=$state<Form|"preview"|"">("");
  let syncing=$state(false);let notice=$state("");
  let issues=$state<Partial<Record<Form,string>>>({});
  let targets=$derived(workspace?.projects.filter((entry)=>entry.canWrite&&entry.id!==projectId)??[]);
  let cabinets=$derived(nodes.filter((node)=>node.kind==="cabinet"));
  // Buildings followed by their cabinets, so the export choice reads like the structure.
  let areas=$derived.by(()=>{
    const list:{node:Facility;nested:boolean}[]=[];
    const byName=(a:Facility,b:Facility)=>a.name.localeCompare(b.name,"de");
    for(const building of nodes.filter((node)=>node.kind==="building").sort(byName)){
      list.push({node:building,nested:false});
      for(const cabinet of cabinets.filter((node)=>node.parentId===building.id).toSorted(byName))list.push({node:cabinet,nested:true});
    }
    return list;
  });
  let structureError=$state("");
  let targetBusy=$state(false);
  const operations:Partial<Record<Form,string>>={};
  let timer:ReturnType<typeof setTimeout>|undefined;
  let life:AbortController;
  let started=false;
  const labels:Record<string,string>={queued:"In Warteschlange",running:"In Bearbeitung",completed:"Abgeschlossen",failed:"Fehlgeschlagen",revoked:"Zugriff entzogen"};
  const errors:Record<string,string>={invalid_workbook:"Die Datei ist keine gültige InfraLink-Arbeitsmappe dieses Projekts.",invalid_cell:"Der Zellwert ist ungültig.",stale_revision:"Der Projektstand hat sich seit dem Export geändert.",invalid_target:"Prüfen Sie die Auswahl.",invalid_input:"Prüfen Sie die Auswahl.",job_failed:"Der Auftrag konnte nicht abgeschlossen werden.",access_denied:"Der Zugriff wurde entzogen."};
  const fields:Record<string,string>={designation:"Kennzeichen",name:"Name",fixedText:"Fixtext",softwareType:"Objekttyp",softwareNumber:"Objektnummer",revision:"Revision",parentId:"Übergeordneter Eintrag",rowId:"Zeilen-ID",kind:"Art",address:"Adresse"};
  const formatDate=(text:string)=>new Intl.DateTimeFormat("de-CH",{dateStyle:"short",timeStyle:"short"}).format(new Date(text));
  const located=(detail:{row?:number;field?:string})=>(detail.row?" Zeile "+detail.row+".":"")+(detail.field?" Feld "+(fields[detail.field]??detail.field)+".":"");
  function reset(form:Form){operations[form]=undefined;issues={...issues,[form]:""};}
  async function readNodes(){
    try{
      nodes=(await structure(projectId,life.signal)).nodes.filter((node)=>node.kind==="building"||node.kind==="cabinet");
      nodesLoaded=true;structureError="";
    } catch {if(!life.signal.aborted)structureError="Gebäude und Schaltschränke konnten nicht geladen werden.";}
  }
  async function loadTarget(id:string) {
    target=id;parent="";buildings=[];reset("copy");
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
      if(!project?.canWrite){file=null;preview=null;source="";target="";parent="";}
      if(!nodesLoaded&&!structureError)void readNodes();
    }catch(error){
      if(life.signal.aborted)return;
      if((error instanceof JobError || error instanceof WorkspaceError)&&[401,403,404].includes(error.status)){
        phase="denied";workspace=null;jobState={jobs:[],notifications:[]};file=null;preview=null;nodes=[];buildings=[];
      }else phase="error";
    }finally{syncing=false;schedule();}
  }
  function visibility(){
    if(!started)return;
    clearTimeout(timer);
    if(!document.hidden)void refresh();
  }
  function failure(error:unknown){
    if(error instanceof JobError && [401,403].includes(error.status))void refresh();
    return error instanceof JobError && error.code in errors?errors[error.code]:"Die Anfrage wurde nicht bestätigt. Sie können es erneut versuchen.";
  }
  // start retries with the same operation id until the server answers, so a lost reply never runs a job twice.
  async function start(form:Form,input:Omit<JobInput,"operationId">){
    if(busy||!project)return false;
    busy=form;notice="";issues={...issues,[form]:""};
    operations[form]??=crypto.randomUUID();
    try{
      await createJob(projectId,{...input,operationId:operations[form]},life.signal);operations[form]=undefined;
      notice=kindNames[input.kind]+" eingereiht.";await refresh();
      return true;
    }catch(error){
      if(error instanceof JobError && error.status<500)operations[form]=undefined;
      issues={...issues,[form]:failure(error)};
      return false;
    }finally{busy="";}
  }
  function exportBook(event:SubmitEvent){
    event.preventDefault();
    if(scope==="selection"&&!selected.length){issues={...issues,export:"Wählen Sie mindestens ein Gebäude oder einen Schaltschrank."};return;}
    void start("export",{kind:"export",nodeIds:scope==="selection"?selected:undefined});
  }
  async function check(event:SubmitEvent){
    event.preventDefault();
    if(busy||!project?.canWrite)return;
    preview=null;reset("import");
    if(!file||!file.size||file.size>2*1024*1024||!file.name.toLowerCase().endsWith(".xlsx")){
      fileInvalid=true;issues={...issues,import:"Wählen Sie eine .xlsx-Datei mit höchstens 2 MiB."};document.getElementById("import-file")?.focus();return;
    }
    busy="preview";
    try{
      workbook=await readWorkbook(file);
      preview=await previewImport(projectId,workbook,life.signal);
      await tick();
      document.getElementById("import-preview-heading")?.focus();
    }catch(error){issues={...issues,import:failure(error)};}
    finally{busy="";}
  }
  async function apply(){
    if(!preview||preview.error||!preview.total)return;
    if(await start("import",{kind:"import",workbook})){preview=null;}
  }
  function discard(){preview=null;reset("import");document.getElementById("import-file")?.focus();}
  function copy(event:SubmitEvent){
    event.preventDefault();
    if(!source||!target||!parent){issues={...issues,copy:"Wählen Sie Schaltschrank, Zielprojekt und Gebäude."};return;}
    void start("copy",{kind:"copy",nodeId:source,targetProjectId:target,parentId:parent});
  }
  onMount(()=>{
    life=new AbortController();started=true;projectId=new URLSearchParams(location.search).get("project")??"";
    // "Kopieren" in the structure opens this page with the cabinet already chosen.
    source=new URLSearchParams(location.search).get("kopieren")??"";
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
        <p class="live-notice" role="status">{notice}</p>
        <div class="transfer-grid">
          <section class="transfer-panel" aria-labelledby="export-heading">
            <div class="panel-heading"><h2 id="export-heading">Excel exportieren</h2></div>
            <form class="transfer-form" aria-labelledby="export-heading" onsubmit={exportBook}>
              <fieldset class="choice">
                <legend>Umfang</legend>
                <label><input type="radio" name="scope" value="project" bind:group={scope} onchange={()=>reset("export")}/>Ganzes Projekt</label>
                <label><input type="radio" name="scope" value="selection" bind:group={scope} onchange={()=>reset("export")}/>Ausgewählte Gebäude oder Schaltschränke</label>
              </fieldset>
              {#if scope==="selection"}
                <fieldset class="areas" aria-describedby={structureError?"export-areas-error":undefined}>
                  <legend>Gebäude und Schaltschränke</legend>
                  {#if !nodesLoaded&&!structureError}<p class="hint" role="status">Wird geladen …</p>
                  {:else if structureError}<p class="feedback" id="export-areas-error">{structureError}</p><button type="button" class="retry" onclick={readNodes}>Erneut laden</button>
                  {:else if !areas.length}<p class="hint">Das Projekt enthält noch keine Gebäude.</p>
                  {:else}
                    {#each areas as area (area.node.id)}
                      <label class:nested={area.nested}><input type="checkbox" value={area.node.id} bind:group={selected} onchange={()=>reset("export")}/>{area.node.name}</label>
                    {/each}
                  {/if}
                </fieldset>
              {/if}
              <div class="form-actions">
                <button type="submit" class="start-job" disabled={!!busy}>Export starten</button>
              </div>
              {#if issues.export}<p class="feedback" role="alert">{issues.export}</p>{/if}
            </form>
          </section>
          {#if project.canWrite}
            <section class="transfer-panel" aria-labelledby="import-heading">
              <div class="panel-heading"><h2 id="import-heading">Excel importieren</h2></div>
              <form class="transfer-form" aria-labelledby="import-heading" onsubmit={check}>
                <div class="field">
                  <label for="import-file">Arbeitsmappe (.xlsx)</label>
                  <input id="import-file" type="file" name="workbook" accept=".xlsx" aria-invalid={fileInvalid} aria-describedby="import-limit" required disabled={!!busy}
                    onchange={(event)=>{file=event.currentTarget.files?.[0]??null;preview=null;fileInvalid=false;reset("import");}}/>
                  <p class="hint" id="import-limit">Exportierte Arbeitsmappe dieses Projekts, höchstens 2 MiB und 5000 Zeilen. Zeilen ohne ID werden neu angelegt. Die Vorschau ändert nichts.</p>
                </div>
                <div class="form-actions">
                  <button type="submit" class={preview?"retry":"start-job"} disabled={!!busy}>{busy==="preview"?"Vorschau wird geprüft …":"Vorschau prüfen"}</button>
                </div>
                {#if issues.import}<p class="feedback" role="alert">{issues.import}</p>{/if}
              </form>
              {#if preview}
                <div class="preview">
                  <h3 id="import-preview-heading" tabindex="-1">
                    {#if preview.error}Arbeitsmappe nicht übernehmbar{:else if preview.total===1}1 Änderung{:else}{preview.total} Änderungen{/if}
                  </h3>
                  {#if preview.error}
                    <p class="feedback" role="alert">{errors[preview.error.code??""]??"Die Arbeitsmappe ist ungültig."}{located(preview.error)}</p>
                  {:else if !preview.total}
                    <p class="hint">Die Arbeitsmappe entspricht dem aktuellen Projektstand.</p>
                  {:else}
                    <div class="preview-table">
                      <table>
                        <thead><tr><th scope="col">Zeile</th><th scope="col">Kennzeichen</th><th scope="col">Feld</th><th scope="col">Bisher</th><th scope="col">Neu</th></tr></thead>
                        <tbody>
                          {#each preview.changes as change (change.row+":"+change.field)}
                            <tr><td>{change.row}</td><td>{change.designation||"—"}</td><td>{change.field}</td><td class="before">{change.before||"—"}</td><td>{change.after||"—"}</td></tr>
                          {/each}
                        </tbody>
                      </table>
                    </div>
                    {#if preview.total>preview.changes.length}<p class="hint">Angezeigt werden die ersten {preview.changes.length} Änderungen.</p>{/if}
                  {/if}
                  <div class="form-actions">
                    {#if !preview.error&&preview.total}<button type="button" class="start-job" disabled={!!busy} onclick={apply}>Import anwenden</button>{/if}
                    <button type="button" class="retry" disabled={!!busy} onclick={discard}>Verwerfen</button>
                  </div>
                </div>
              {/if}
            </section>
          {/if}
          <section class="transfer-panel" aria-labelledby="more-heading">
            <div class="panel-heading"><h2 id="more-heading">Weitere Aufträge</h2></div>
            <div class="transfer-form">
              <div class="form-actions">
                <button type="button" class="retry" disabled={!!busy} onclick={()=>start("handoff",{kind:"handoff"})}>Übergabebericht erstellen</button>
                <p class="hint">Steuerungen mit IP-Adressen als Tabelle.</p>
              </div>
              {#if issues.handoff}<p class="feedback" role="alert">{issues.handoff}</p>{/if}
            </div>
            {#if project.canWrite}
              <form method="post" class="transfer-form copy-form" aria-labelledby="copy-heading" onsubmit={copy}>
                <h3 id="copy-heading">Schaltschrank kopieren</h3>
                <div class="form-row">
                  <div class="field">
                    <label for="job-node">Schaltschrank</label>
                    <select id="job-node" name="cabinet" required bind:value={source} onchange={()=>reset("copy")} disabled={!!busy} aria-describedby={nodesLoaded&&!cabinets.length?"job-source-hint":undefined}>
                      <option value="">Bitte auswählen</option>
                      {#each cabinets as node(node.id)}<option value={node.id}>{node.name}</option>{/each}
                    </select>
                    {#if nodesLoaded&&!cabinets.length}<p class="hint" id="job-source-hint">Das Projekt enthält keine Schaltschränke.</p>{/if}
                  </div>
                  <div class="field">
                    <label for="job-target">Zielprojekt</label>
                    <select id="job-target" name="target" required value={target} onchange={(event)=>loadTarget(event.currentTarget.value)} disabled={!!busy} aria-describedby={!targets.length?"job-target-hint":undefined}>
                      <option value="">Bitte auswählen</option>
                      {#each targets as item(item.id)}<option value={item.id}>{item.name}</option>{/each}
                    </select>
                    {#if !targets.length}<p class="hint" id="job-target-hint">Zum Kopieren benötigen Sie ein weiteres Projekt mit Schreibzugriff.</p>{/if}
                  </div>
                  <div class="field">
                    <label for="job-parent">Gebäude im Zielprojekt</label>
                    <select id="job-parent" name="parent" required bind:value={parent} onchange={()=>reset("copy")} disabled={!target||targetBusy||!!busy} aria-describedby={target&&!targetBusy&&!buildings.length?"job-parent-hint":undefined}>
                      <option value="">Bitte auswählen</option>
                      {#each buildings as item(item.id)}<option value={item.id}>{item.name}</option>{/each}
                    </select>
                    {#if target&&!targetBusy&&!buildings.length}<p class="hint" id="job-parent-hint">Im Zielprojekt fehlt ein verfügbares Gebäude.</p>{/if}
                  </div>
                </div>
                {#if structureError&&scope!=="selection"}
                  <p role="alert" class="feedback">{structureError}</p>
                  <button type="button" class="retry" onclick={()=>target?loadTarget(target):readNodes()}>Auswahl neu laden</button>
                {/if}
                <div class="form-actions">
                  <button type="submit" class="start-job" disabled={!!busy||!source||!parent}>Schaltschrank kopieren</button>
                </div>
                {#if issues.copy}<p class="feedback" role="alert">{issues.copy}</p>{/if}
              </form>
            {/if}
          </section>
        </div>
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
                    {#if job.detail?.code}<p class="job-detail">{errors[job.detail.code]??"Auftrag fehlgeschlagen."}{located(job.detail)}</p>{/if}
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
  .hint, .note-state, .entry-summary time, .live-notice {
    margin: 0;
    color: var(--muted);
    font-size: 0.8125rem;
    line-height: 1.45;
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
  .transfer-grid { display: grid; gap: 16px; align-items: start; }
  .live-notice:empty { display: none; }
  .choice, .areas { display: grid; gap: 6px; min-width: 0; margin: 0; padding: 0; border: 0; }
  .choice legend, .areas legend { margin-bottom: 4px; padding: 0; font-size: .8125rem; font-weight: 500; }
  .choice label, .areas label { display: flex; align-items: center; gap: 8px; min-height: 32px; margin: 0; font-size: .875rem; overflow-wrap: anywhere; }
  .areas { max-height: 16rem; overflow: auto; overscroll-behavior: contain; padding: 8px 10px; border: 1px solid var(--border); border-radius: 6px; }
  .areas label.nested { padding-inline-start: 24px; }
  .copy-form { border-top: 1px solid var(--border); }
  .transfer-form h3, .preview h3 { margin: 0; font-size: .875rem; font-weight: 600; }
  .preview { display: grid; gap: 10px; padding: 0 16px 16px; }
  .preview h3:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .preview-table { max-height: 22rem; overflow: auto; border: 1px solid var(--border); border-radius: 6px; }
  .preview table { width: 100%; border-collapse: collapse; font-size: .8125rem; }
  .preview th, .preview td { padding: 6px 10px; text-align: start; border-bottom: 1px solid var(--border); overflow-wrap: anywhere; }
  .preview th { position: sticky; top: 0; background: var(--surface); font-weight: 500; color: var(--muted); }
  .preview td:first-child { font-variant-numeric: tabular-nums; }
  .preview .before { color: var(--muted); text-decoration: line-through; }
  @container (min-width: 52rem) { .transfer-grid { grid-template-columns: repeat(2, minmax(0,1fr)); } }
  @media (pointer: coarse), (max-width: 760px) { .choice label, .areas label { min-height: 44px; } }
</style>
