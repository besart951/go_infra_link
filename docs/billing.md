# Company subscriptions in the local pilot

| Plan         | Monthly CHF |          Editing seats |
| ------------ | ----------: | ---------------------: |
| Starter      |         149 |                      2 |
| Professional |         349 |                      5 |
| Business     |         749 |                     15 |
| Enterprise   |  from 1’990 | agreed in the contract |

Every plan includes live editing. A project role defines what a person can do. A company subscription determines the available editing seats. A person working on multiple projects uses one seat in that company. Readers do not take a seat. Releasing the last editing role releases the seat.

The agreed setup amount is billed once on the first paid invoice. The local sample offers specify CHF 250 for setup and CHF 2’400 per month for 30 Enterprise seats. Future sales need their own documented onboarding scope, fee, applicable tax registration and invoice presentation. The fixture calculates no VAT and creates no financial transaction.

A failed initial payment leaves the order open for another attempt. Confirmed payment creates one company and project, and binds its owner to a verified login. A confirmed upgrade expands capacity. A downgrade below occupancy keeps the assigned editors and blocks additional seats until occupancy permits another assignment. Overdue and cancelled subscriptions retain read access and existing role assignments. Writes resume on a reconciled active subscription. A renewed invoice carries only the monthly amount.

## Fixture verification

The local checkout simulator and Enterprise invoice fixture have an independent provider ledger. The Go API validates a Stripe-format webhook signature and reads the current provider state by the stored order mapping. The reconciliation transaction verifies the customer, subscription, currency and first invoice lines, stores all invoices, and provisions the company once. Late events reconcile current provider state. The simulator records command IDs so retries after an interrupted response do not create another invoice.

The fixture routes run only in the disposable loopback stack. Use `vp run smoke` for the signed event, multi-company, seat race and browser checks. The Stripe-hosted Checkout, a connected sandbox invoice, tax settings and the first real sale each require separate verification before enabling external payments.
