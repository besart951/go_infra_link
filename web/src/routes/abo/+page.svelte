<script lang="ts">
  import { onMount, tick } from "svelte";
  import { replaceState } from "$app/navigation";
  import "@fontsource-variable/geist/wght.css";
  import "../project.css";
  import "$lib/workspace/workspace.css";
  import "$lib/billing/billing.css";
  import OrderSummary from "$lib/billing/OrderSummary.svelte";
  import { createOrder, money, readCatalog, readCompany, readOrder, stateNames, type Catalog, type Company, type Receipt } from "$lib/billing/api";

  let catalog = $state.raw<Catalog | null>(null);
  let receipt = $state.raw<Receipt | null>(null);
  let subscription = $state.raw<Company | null>(null);
  let planId = $state("starter");
  let email = $state("");
  let company = $state("");
  let phase = $state<"loading" | "ready" | "error">("loading");
  let busy = $state(false);
  let issue = $state("");
  let invalid = $state("");
  let requestId: string | undefined;
  let selected = $derived(catalog?.plans.find((plan) => plan.id === planId));
  const audiences: Record<string, string> = {
    starter: "Kleine Planungsbüros", professional: "GA-Planer und Integratoren",
    business: "Grössere Engineering-Teams", enterprise: "Flughäfen, Spitäler und Grossunternehmen",
  };

  async function load() {
    phase = "loading";
    try {
      catalog = await readCatalog();
      if (catalog.fixture) {
        const id = new URLSearchParams(location.search).get("bestellung");
        if (id) receipt = await readOrder(id);
        await refreshCompany();
      }
      phase = "ready";
    } catch { phase = "error"; }
  }

  async function refreshCompany() {
    try { subscription = await readCompany(); }
    catch { subscription = null; }
  }

  async function order(event: SubmitEvent) {
    event.preventDefault();
    if (busy || !catalog?.fixture || !selected) return;
    issue = "";
    invalid = "";
    const emailField = document.getElementById("buyer-email") as HTMLInputElement;
    if (!company.trim() || new TextEncoder().encode(company.trim()).length > 180) {
      invalid = "company";
      issue = "Geben Sie einen gültigen Firmennamen ein.";
    } else if (!emailField.validity.valid) {
      invalid = "email";
      issue = "Geben Sie eine gültige E-Mail-Adresse ein.";
    }
    if (invalid) {
      await tick();
      document.getElementById("buyer-" + invalid)?.focus();
      return;
    }
    busy = true;
    try {
      requestId ??= crypto.randomUUID();
      const created = await createOrder({ email:email.trim(), company:company.trim(), plan:planId, requestId });
      replaceState("/abo?bestellung=" + encodeURIComponent(created.id), {});
      receipt = await readOrder(created.id);
      await tick();
      document.getElementById("order-title")?.focus();
    } catch { issue = "Die Testbestellung konnte nicht bestätigt werden. Bitte versuchen Sie es erneut."; }
    finally { busy = false; }
  }

  function changed() { requestId = undefined; invalid = ""; issue = ""; }
  onMount(() => { void load(); });
</script>

<svelte:head><title>Abonnemente · InfraLink</title></svelte:head>
<div class="workspace billing">
  <header><div class="topbar"><span class="wordmark">InfraLink</span><a href="/workspace">Arbeitsbereich</a></div></header>
  <main>
    <h1>Abonnemente</h1>
    {#if phase === "loading"}<p role="status">Abonnemente werden geladen …</p>
    {:else if phase === "error"}
      <p role="alert">Die Abonnementdaten sind nicht verfügbar.</p>
      <button type="button" onclick={load}>Erneut laden</button>
      <a class="billing-reset" href="/abo" data-sveltekit-reload>Zur Aboübersicht</a>
    {:else if catalog}
      {#if subscription}
        <section class="billing-panel" aria-labelledby="company-abo">
          <h2 id="company-abo">Abo des aktiven Mandanten</h2>
          <p>{catalog.plans.find((plan) => plan.id === subscription?.plan)?.name ?? subscription.plan} · {stateNames[subscription.status]} · {money(subscription.monthlyCents)} pro Monat</p>
          <p>{subscription.occupied} von {subscription.seats} Bearbeitungssitzen belegt.</p>
        </section>
      {/if}
      {#if catalog.fixture}
        <p class="fixture-note">Lokaler Zahlungssimulator. Alle Zahlungen und Rechnungen sind Testdaten. Es wird kein Geld belastet.</p>
      {/if}
      {#if receipt}
        <OrderSummary {receipt} plans={catalog.plans} updated={(value) => { receipt = value; void refreshCompany(); }} />
      {:else}
        <form method="post" onsubmit={order} class="checkout" aria-label="Abo auswählen" novalidate>
          <fieldset class="offers"><legend>Monatliche Lizenz</legend>
            <div class="plans">
              {#each catalog.plans as plan (plan.id)}
                <label class="plan" for={"plan-" + plan.id}>
                  {#if catalog.fixture}
                    <input id={"plan-" + plan.id} type="radio" name="plan" value={plan.id} bind:group={planId} disabled={busy} onchange={changed}/>
                  {/if}
                  <span class="plan-name">{plan.name}</span>
                  <span class="audience">{audiences[plan.id]}</span>
                  <strong>{plan.negotiated ? "Ab " : ""}{money(plan.monthlyCents)}</strong>
                  <span>{plan.negotiated ? "Sitze nach Vereinbarung" : plan.seats + " Bearbeitungssitze"}</span>
                </label>
              {/each}
            </div>
          </fieldset>
          {#if catalog.fixture && selected}
            <section class="billing-panel buyer" aria-labelledby="buyer-title">
              <h2 id="buyer-title">{selected.negotiated ? "Verhandeltes Enterprise-Testangebot" : selected.name + " bestellen"}</h2>
              {#if selected.negotiated}
                <p>Dieses Testangebot umfasst 30 Bearbeitungssitze für {money(240000)} pro Monat.</p>
              {/if}
              <p>Einmalige Einrichtung {money(25000)}. Erste Testrechnung einschliesslich erstem Monat: {money((selected.negotiated ? 240000 : selected.monthlyCents) + 25000)}.</p>
              <label for="buyer-company">Firma</label>
              <input id="buyer-company" name="company" autocomplete="organization" required bind:value={company} oninput={changed} disabled={busy}
                aria-invalid={invalid === "company"} aria-describedby={invalid === "company" ? "company-error" : undefined}/>
              {#if invalid === "company"}<p id="company-error">{issue}</p>{/if}
              <label for="buyer-email">E-Mail-Adresse der verantwortlichen Person</label>
              <input id="buyer-email" name="email" type="email" autocomplete="email" maxlength="254" required bind:value={email} oninput={changed} disabled={busy}
                aria-invalid={invalid === "email"} aria-describedby={invalid === "email" ? "email-error" : undefined}/>
              {#if invalid === "email"}<p id="email-error">{issue}</p>{/if}
              <button type="submit" disabled={busy}>{busy ? "Bestellung wird erstellt …" : "Testbestellung erstellen"}</button>
              <p role="status">{invalid ? "" : issue}</p>
            </section>
          {/if}
        </form>
      {/if}
    {/if}
  </main>
</div>
