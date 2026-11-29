# InfraLink rebuild master plan

InfraLink is a standalone SaaS for planning building automation. Build it in this repository as a separate Go API and worker, PostgreSQL database and SvelteKit 5 app. Use the current CLinks InfraLink workflows and contracts as reference material for migration and parity. Record the source revision in the parity inventory before implementation. The destination repository is public. Use synthetic fixtures and build new code here. Check publication rights before carrying source or assets into this repository.

## Release outcomes

- A confirmed customer or invited colleague can open an editable project on their first sign-in. An unaffiliated prospect can try the same workflow in an isolated demo with synthetic data and a second invite.
- Field-device and BACnet grids save a valid cell on confirmation. A collaborator sees acknowledged changes without a reload. The editor retains the active cell and local drafts, handles reconnects and presents conflicting edits.
- Each company owns its membership, roles, projects and subscription. A user can belong to multiple companies. Access to records and live events follows authenticated membership and project or phase permissions.
- The four company subscriptions are Starter CHF 149/month, Professional CHF 349/month, Business CHF 749/month and Enterprise from CHF 1’990/month. All include live editing. Starting assumptions are 2, 5 and 15 editor seats respectively and a negotiated Enterprise limit. Bill onboarding separately or as a single line on the first invoice. Decide its price and tax presentation before accepting payments.
- The final release preserves agreed existing workflows and data, switches customers one company at a time and removes the InfraLink runtime from CLinks after verification.

## Architecture and contracts

- Start with one Go module. Place business rules and transactions in feature packages. Keep HTTP handlers, database adapters, billing integration and realtime delivery at their edges. Share the API and worker composition where they use the same commands. Represent the authenticated actor and authorised tenant explicitly.
- Use PostgreSQL to commit each edit, its revision, audit and durable event together. Keep tenant scope transaction-local. Preserve database constraints for BACnet and field-device relationships. Design client commands around stable IDs, expected revisions and an operation ID. Use the same operation ID to retry the same edit after an uncertain response.
- Deliver committed changes over a project-scoped stream. Load an authorised snapshot and its matching cursor from one consistent view. On reconnect resume after that cursor. Reload an authorised snapshot on a gap or if a bounded delivery buffer overflows. Recheck current authority for subscription, delivery and writes. Discard deleted or revoked scopes without broadcasting their content. Treat the live event as a signal for an authorised read if it carries no record data.
- Use SvelteKit with server-authoritative access. Keep the editor usable with keyboard and touch. Preserve focus across updates and defer reordering while a user is editing. Follow [Stille UI and UX](ui-ux.md).
- Billing owns company subscription state, the current seat limit and the billing owner. Confirm payment and renewal server-side, process duplicate or late events idempotently and reconcile against the provider. Define read, export and write behavior for overdue and cancelled accounts before launch. Enterprise uses an offer and invoice flow. Verified and reconciled subscription state determines product capacity. Membership and project permissions still govern each operation.

## Pull request sequence

Open each PR when its changes and acceptance evidence exist. Split a row into additional PRs if its acceptance checks can be verified independently. Merge in dependency order.

| PR | Scope | Acceptance evidence |
| --- | --- | --- |
| 00 | Master plan and review sequence | Published plan covers rollout, migration and CLinks removal. |
| 01 | Vite+ and CI foundation | A fresh checkout installs from a frozen lockfile and runs the same quality command as CI. |
| 02 | First runnable vertical slice | One command starts the development stack. Go API and SvelteKit render a synthetic project with a disposable PostgreSQL database. Vite+ invokes Go build and checks. |
| 03 | Sign-in, tenants, invites and roles | Provisioning is retry-safe. One invited user lands in the correct project on their first sign-in. Two tenants and a user with multiple memberships exercise the denial and selection paths. |
| 04 | Field devices, BACnet and live editing | Two authorised browser sessions exercise save, concurrent change, reconnect and access revocation. A third session in another tenant cannot see the records or events. Edit, revision, audit and event are atomic. |
| 05 | Demo and first customer onboarding | First sign-in opens an isolated synthetic demo or a pre-provisioned customer project. A second team member can join immediately. Verify onboarding, editor and read-only states in the browser. |
| 06 | Four plans, billing lifecycle and seat limits | A sandbox confirms purchase, one-time setup, renewal, downgrade, late or duplicate events, cancellation and Enterprise invoicing. Test confirmed payment through idempotent provisioning of the tenant, owner and initial project, then first sign-in. Reject forged events and wrong-company payment mappings and avoid double charges. |
| 07 | Workflow parity and operating readiness | Cover projects, facilities, catalogs, alarm definitions, templates, Excel, history/undo, jobs and the reports or notifications required by migration. Verify backups and restore, operational alerts and job recovery. |
| 08 | Data and subscription migration | Rehearse the migration with synthetic fixtures, verify IDs, references, permissions, history, counts and account/Stripe mappings. Prove the recovery path after the new app has accepted writes. |
| 09 | CLinks cutover and retirement | After authorised production cutover, verify customer acceptance and independent deploys. Remove the old CLinks entry points, worker and InfraLink integrations in companion CLinks PRs. Retire legacy data only after backup verification and approval. |

The first live editing milestone is PR 04. An end-to-end paid pilot follows PR 06 with staging checks and a deployment decision. The earlier estimate of 126–212 active AI hours assumed reuse of existing implementations. Re-estimate after PR 02 once the clean rewrite scope and legacy parity inventory are clear.

## Verification and cutover

- Use `vp` as the development and CI entry point. Use its formatter, linter, task runner, build and unit tests where applicable. Invoke native Go tools, browser tests and database checks through Vite+ tasks where possible. Keep environment-dependent checks uncached.
- Every PR lists its expected behavior, evidence and recovery path. Review against [repository instructions](../AGENTS.md) and this plan. Fix findings before merging. CI uses synthetic data and disposable dependencies.
- Before migrating a company, freeze legacy writes, drain or reconcile its jobs and save a verified backup. Import, cross-check counts and samples, reconcile subscriptions and open the new app for that company. Repeat in waves.
- If checks fail before opening writes, resume CLinks after recording the failed migration. After opening writes, pause InfraLink writes and reconcile the new records before any switch back. Confirm data ownership, customer acceptance and billing continuity before retiring CLinks paths. Production data, external infrastructure and access-boundary changes need explicit authorisation under the repository instructions.
