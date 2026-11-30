<script lang="ts">
  import { untrack } from "svelte";
  import type { ValidationRules } from "./catalog";
  let {
    value = $bindable(),
    id,
    invalid = false,
  }: { value?: ValidationRules; id: string; invalid?: boolean } = $props();
  let draft = $state(
    untrack(() => (value ? JSON.stringify(value, null, 2) : "")),
  );
  let error = $state("");
  function edit(input: HTMLTextAreaElement) {
    draft = input.value;
    error = "";
    try {
      const parsed = draft.trim() ? JSON.parse(draft) : undefined;
      if (
        parsed !== undefined &&
        (parsed === null || typeof parsed !== "object" || Array.isArray(parsed))
      )
        throw new Error();
      value = parsed;
    } catch {
      error = "Geben Sie ein gültiges JSON-Objekt ein.";
    }
    input.setCustomValidity(error);
  }
</script>

<label for={id}>Prüfregeln (JSON)</label>
<textarea
  {id}
  rows="3"
  value={draft}
  spellcheck="false"
  placeholder={'{"min": 0, "max": 100}'}
  aria-invalid={!!error || invalid}
  aria-describedby={id + "-help"}
  oninput={(e) => edit(e.currentTarget)}
></textarea>
<p id={id + "-help"}>
  {error ||
    (invalid
      ? "Prüfen Sie die Regeln für diesen Datentyp."
      : "Zahlen: min, max, step, precision. Text: regex. Auswahl: options.")}
</p>

<style>
  textarea {
    width: 100%;
    font: inherit;
    min-height: 5rem;
    resize: vertical;
    color: var(--foreground);
    background: var(--control);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 0.45rem 0.6rem;
  }
  p {
    font-size: 0.8125rem;
    color: var(--muted);
    margin: 0;
  }
</style>
