<script lang="ts">
  import { money, readOrder, simulate, stateNames, type Action, type Plan, type Receipt } from "./api";
  let { receipt, plans, updated }: {receipt: Receipt; plans: Plan[]; updated: (value: Receipt) => void} = $props();
  let busy = $state(false);
  let notice = $state("");
  let lifecycle = $state<Action>("renew");
  let target = $state("");
  let order = $derived(receipt.order);
  let terms = $derived(receipt.subscription);
  let selected = $derived(plans.find((plan) => plan.id === terms.plan));
  let alternatives = $derived(plans.filter((plan) => !plan.negotiated && plan.id !== terms.plan));

  async function act(action: Action) {
    if (busy) return;
    const plan = action === "change_plan" ? (target || alternatives[0]?.id) : undefined;
    const key = ["infralink-billing", order.id, action, plan ?? ""].join("/");
    busy = true;
    notice = "";
    try {
      const operation = sessionStorage.getItem(key) ?? crypto.randomUUID();
      sessionStorage.setItem(key, operation);
      await simulate(order.id, action, plan, operation);
      const latest = await readOrder(order.id);
      updated(latest);
      sessionStorage.removeItem(key);
      lifecycle = "renew";
      target = "";
      notice = "Testbestellung aktualisiert.";
    } catch {
      notice = "Die Änderung wurde nicht bestätigt. Bitte prüfen Sie die Bestellung und versuchen Sie es erneut.";
    } finally { busy = false; }
  }
</script>

<section class="billing-panel" aria-labelledby="order-title">
  <h2 id="order-title" tabindex="-1">Ihre Testbestellung</h2>
  <p>{order.company} · {order.email}</p>
  <dl class="billing-values">
    <div><dt>Aktuelles Abo</dt><dd>{selected?.name ?? terms.plan}</dd></div>
    {#if terms.plan !== order.plan}<div><dt>Ursprünglich bestellt</dt><dd>{plans.find((plan) => plan.id === order.plan)?.name ?? order.plan}</dd></div>{/if}
    <div><dt>Vertragsstatus</dt><dd>{stateNames[order.status]}</dd></div>
    <div><dt>Monatliche Lizenz</dt><dd>{money(terms.monthlyCents)}</dd></div>
    <div><dt>Einmalige Einrichtung</dt><dd>{money(order.setupCents)}</dd></div>
    <div><dt>Bearbeitungssitze</dt><dd>{terms.seats}</dd></div>
  </dl>
  {#if order.status === "pending" || order.status === "failed"}
    {#if order.status === "failed"}<p>Die Testzahlung ist fehlgeschlagen. Sie können dieselbe Bestellung erneut bezahlen.</p>{/if}
    <div class="billing-actions">
      <button type="button" disabled={busy} onclick={() => act("pay")}>{order.status === "failed" ? "Testzahlung wiederholen" : "Testzahlung bestätigen"}</button>
      <button type="button" class="secondary" disabled={busy} onclick={() => act("fail")}>Fehlzahlung simulieren</button>
    </div>
  {:else}
    {#if order.status === "active" && order.tenantId}
      <p>Melden Sie sich mit {order.email} an, um das Kundenprojekt zu öffnen.</p>
      <a class="primary-link" href="/workspace">Zum Arbeitsbereich</a>
    {/if}
    {#if order.status === "active" || order.status === "past_due"}
      <details class="lifecycle"><summary>Vertragsereignis simulieren</summary>
        <form method="post" aria-label="Vertragsereignis" onsubmit={(event) => {event.preventDefault(); void act(lifecycle);}}>
          <label for="event">Ereignis</label>
          <select id="event" name="event" bind:value={lifecycle} disabled={busy}>
            <option value="renew">Monatliche Verlängerung</option>
            {#if order.status === "active"}<option value="past_due">Zahlungsverzug</option><option value="change_plan">Abo wechseln</option>{/if}
            <option value="cancel">Vertrag kündigen</option>
          </select>
          {#if lifecycle === "change_plan"}
            <label for="next-plan">Neues Abo</label>
            <select id="next-plan" name="plan" value={target || alternatives[0]?.id} onchange={(event) => target = event.currentTarget.value} disabled={busy}>
              {#each alternatives as plan (plan.id)}<option value={plan.id}>{plan.name} · {money(plan.monthlyCents)} pro Monat</option>{/each}
            </select>
          {/if}
          <button type="submit" class="secondary" disabled={busy}>{lifecycle === "cancel" ? "Testvertrag kündigen" : "Ereignis bestätigen"}</button>
        </form>
      </details>
    {/if}
  {/if}
  <p role="status">{notice}</p>
</section>

{#if receipt.invoices.length}
  <section class="billing-panel" aria-labelledby="invoices-title">
    <h2 id="invoices-title">Testrechnungen</h2>
    <div class="invoice-scroll">
      <table>
        <caption>Bezahlte Rechnungen in CHF</caption>
        <thead><tr><th scope="col">Rechnung</th><th scope="col">Monat</th><th scope="col">Einrichtung</th><th scope="col">Total</th></tr></thead>
        <tbody>
          {#each receipt.invoices as invoice (invoice.id)}
            <tr><th scope="row">{invoice.initial ? "Erstrechnung" : "Folgerechnung"}</th>
              <td>{money(invoice.monthlyCents)}</td><td>{money(invoice.setupCents)}</td>
              <td>{money(invoice.monthlyCents + invoice.setupCents)}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
{/if}
