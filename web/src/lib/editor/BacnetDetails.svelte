<script lang="ts">
  import X from "@lucide/svelte/icons/x";
  import EditorCell from "./EditorCell.svelte";
  import { columns, detailColumns, type EditorRow, type Field } from "./model";
  import type { ProjectSession } from "./session.svelte";

  let { row, session }: { row: EditorRow; session: ProjectSession } = $props();
  const title = $props.id();
  let open = $state(false);
  const groups: { name: string; fields: Field[] }[] = [
    { name: "Text und Anzeige", fields: ["fixedText", "description", "individualText", "gmsVisible", "optional"] },
    { name: "Technik", fields: ["softwareType", "softwareNumber", "hardwareType", "hardwareQuantity"] },
    { name: "Referenzen", fields: ["softwareReferenceId", "stateTextId", "notificationClassId"] },
    { name: "Alarmbindung und Werte", fields: ["alarm"] },
  ];
  const names = new Map([...columns.bacnet, ...detailColumns.bacnet].map((item) => [item.field, item.label]));
  function dialog(node: HTMLDialogElement) {
    const trigger = document.activeElement;
    node.showModal();
    return () => {
      node.close();
      queueMicrotask(() => {
        if (trigger instanceof HTMLElement && trigger.isConnected) trigger.focus();
        else document.getElementById("editor-filter")?.focus();
      });
    };
  }
</script>

<button type="button" class="secondary" aria-haspopup="dialog" onclick={() => open = true}>Objektdetails</button>
{#if open}
  <dialog {@attach dialog} class="bacnet-detail-dialog" aria-labelledby={title}
    oncancel={(event) => { event.preventDefault(); open = false; }}>
    <header>
      <div>
        <p>{session.value(row, "softwareType")} {session.value(row, "softwareNumber")}</p>
        <h2 id={title}>{session.value(row, "fixedText") || "BACnet-Objekt"}</h2>
      </div>
      <button type="button" class="infra-icon-button" aria-label="Schliessen" onclick={() => open = false}><X size={18} aria-hidden="true" /></button>
    </header>
    <div class="bacnet-detail-body">
      {#each groups as group (group.name)}
        <section aria-label={group.name}>
          <h3>{group.name}</h3>
          <div class="bacnet-detail-fields">
            {#each group.fields as field (field)}
              <div class:wide={["fixedText", "description", "individualText", "alarm"].includes(field)}>
                <span class="bacnet-field-name">{names.get(field)}</span>
                <EditorCell {row} {session} {field} label={names.get(field) ?? field} idPrefix="object-detail" />
              </div>
            {/each}
          </div>
        </section>
      {/each}
    </div>
    <footer>
      {#if session.has(row)}<span role="status">Änderungen im Arbeitsentwurf</span>{/if}
      <button type="button" onclick={() => open = false}>Zur Tabelle</button>
    </footer>
  </dialog>
{/if}

<style>
  .bacnet-detail-dialog {
    color: var(--text); background: var(--surface);
    width: min(47rem, calc(100vw - 2rem)); max-height: min(90dvh, 56rem);
    padding: 0; border: 1px solid var(--border); border-radius: 14px;
  }
  .bacnet-detail-dialog[open] { display: flex; flex-direction: column; }
  .bacnet-detail-dialog::backdrop { background: rgb(20 20 28 / 35%); }
  header, footer { display: flex; align-items: center; gap: 1rem; justify-content: space-between; padding: .9rem 1.25rem; }
  header { border-bottom: 1px solid var(--border); } header p { font: .8rem var(--font-mono, monospace); margin: 0 0 .2rem; }
  header h2 { margin: 0; font-size: 1.15rem; overflow-wrap: anywhere; }
  footer { border-top: 1px solid var(--border); justify-content: flex-end; } footer span { margin-right: auto; font-size: .875rem; }
  .bacnet-detail-body { overflow: auto; padding: 1rem; }
  .bacnet-detail-body section { padding: 1rem; border: 1px solid var(--border); border-radius: 10px; }
  .bacnet-detail-body section + section { margin-top: .75rem; }
  .bacnet-detail-body h3 { margin: 0 0 .85rem; font-size: 1rem; }
  .bacnet-detail-fields { display: grid; grid-template-columns: repeat(2,minmax(0,1fr)); gap: .75rem 1rem; }
  .wide { grid-column: 1 / -1; }
  .bacnet-field-name { display: block; margin-bottom: .25rem; font-weight: 500; font-size: .875rem; }
  .bacnet-detail-fields :global(input), .bacnet-detail-fields :global(select) { width: 100%; min-width: 0; }
  @media (max-width: 600px) {
    .bacnet-detail-dialog { width: calc(100vw - 1rem); max-height: 95dvh; }
    .bacnet-detail-fields { grid-template-columns: minmax(0,1fr); }
  }
</style>
