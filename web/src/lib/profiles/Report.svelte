<script lang="ts">
  import Download from "@lucide/svelte/icons/download";
  import { templateLink, type Report } from "./model";
  import Findings from "./Findings.svelte";
  import GroupedPoints from "./GroupedPoints.svelte";

  let { report, project }: { report: Report; project: string } = $props();
  const firstPopulated = $derived(report.groups.find((group) => group.points.length)?.id);
  const exportURL = $derived("/api/projects/" + encodeURIComponent(project) + "/profiles/" + report.profile.id + "/points.csv");
</script>

<section class="ga-card" id="ga-befunde" aria-labelledby="ga-findings-title">
  <div class="ga-section-heading">
    <div>
      <h2 id="ga-findings-title">Prüfbefunde</h2>
      <p>{report.devices} Feldgeräte · {report.points} Datenpunkte · {report.findings.length} Befunde</p>
    </div>
  </div>
  {#if report.findings.length}
    {#each report.profile.rules.filter((rule) => rule.method !== "manuell") as rule (rule.id)}
      {@const findings = report.findings.filter((finding) => finding.rule === rule.id)}
      {#if findings.length}
        <Findings {findings} {project} {rule} />
      {/if}
    {/each}
  {:else}<p>Im aktuellen Datenbestand sind keine automatischen Befunde sichtbar.</p>{/if}
</section>

<section class="ga-card" id="ga-datenpunkte" aria-labelledby="ga-points-title">
  <div class="ga-section-heading">
    <div>
      <h2 id="ga-points-title">Datenpunktliste je Anlage</h2>
      <p>Enthält die für dieses Projekt sichtbaren Datenpunkte.</p>
    </div>
    <a class="secondary infra-action" href={exportURL} download><Download size={16} aria-hidden="true" />CSV herunterladen</a>
  </div>
  {#each report.groups as group (group.id)}
    <GroupedPoints {group} show={group.id === firstPopulated} />
  {:else}<p>Im Projekt sind noch keine Anlagen oder Datenpunkte erfasst.</p>{/each}
</section>

<section class="ga-card" id="ga-vorlagen" aria-labelledby="ga-templates-title">
  <h2 id="ga-templates-title">Geräte- und Objektvorlagen</h2>
  <p>InfraLink-Beispiele für die Planung. Kennzeichen und projektspezifische Werte lassen sich im Editor ergänzen.</p>
  <div class="ga-examples">
    {#each report.profile.templates as template (template.id)}
      <article>
        <p class="ga-edition">Version {template.revision}</p>
        <h3>{template.name}</h3>
        <p>{template.description}</p>
        <ul>
          {#each template.children as point (point.softwareType + point.softwareNumber)}
            <li><span class="ga-mono">{point.softwareType} {point.softwareNumber}</span> {point.fixedText}</li>
          {/each}
        </ul>
        {#if report.canWrite}
          <a class="secondary infra-action" href={templateLink(project, report.profile.id, template)} data-sveltekit-reload>Als Editor-Entwurf öffnen</a>
        {/if}
      </article>
    {/each}
  </div>
</section>

<section class="ga-card" id="ga-quellen" aria-labelledby="ga-sources-title">
  <h2 id="ga-sources-title">Regeln und Quellen</h2>
  <ul class="ga-rule-list">
    {#each report.profile.rules as rule (rule.id)}
      {@const source = report.profile.sources[rule.source]}
      <li>
        <p class="ga-edition">{rule.method === "manuell" ? "Fachlich prüfen" : rule.method === "hinweis" ? "Plausibilitätsprüfung" : "Automatischer Abgleich"}</p>
        <h3>{rule.title}</h3>
        <p>{rule.detail}</p>
        <p>{#if source.url}<a href={source.url} rel="noreferrer">{source.edition} · {rule.section}</a>{:else}{source.edition} · {rule.section}{/if}</p>
      </li>
    {/each}
  </ul>
  <ul class="ga-source-list">
    {#each report.profile.sources as source (source.title)}
      <li>{#if source.url}<a href={source.url} rel="noreferrer">{source.title}</a>{:else}{source.title}{/if}<small>{source.edition}</small></li>
    {/each}
  </ul>
</section>
