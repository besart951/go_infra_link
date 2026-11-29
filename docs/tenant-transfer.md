# Company transfer and rollback

The confirmed cutover cohort has zero existing companies and zero active subscriptions. The rehearsal uses fictional companies and distinct database schemas. It exercises a rollback both before target writes and after an acknowledged edit. A real provider account, a private customer archive and a production switch are outside the rehearsal.

## Source contract

The CLinks scope consists of application ID, application tenant ID and owning company ID. Keep these three identifiers on every source mapping. Choose the destination company UUID explicitly. Retain a mapping for every source table/primary key, the independently counted distinct source records, and the reviewed destination row(s). Use the original UUID for unambiguous IDs. Record an explicit replacement where a legacy ID collides with a different company. The normalizer rejects missing source keys, unsupported destination tables, mixed scope and differing counts.

| Legacy domain                               | Normalized records and verification                                                                                                                                                                                                                                         |
| ------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Application tenant, users and participants  | Map the confirmed issuer and subject to the person's UUID. Map membership keys to that UUID and each project's owner, editor, reader and phase grants. Confirm multi-company accounts by subject.                                                                           |
| Projects and facilities                     | Preserve project IDs, names, phase and current revision. Map buildings, cabinets, controllers and systems to their hierarchy. Preserve direct project links. Materialize device/BACnet rows in each authorized project, with explicit per-project ID mappings where needed. |
| Catalogues, alarm definitions and templates | Map system parts, apparatus types, alarm fields and notification classes before assignments. Retain each immutable template version and its origin. Verify every child and referenced catalogue against the target project.                                                 |
| History and jobs                            | Preserve historical actors, revisions and ordered journal positions. Retain terminal jobs and their recipient mappings. Drain active jobs first. Sessions, presence and invitation credentials are transient.                                                               |
| Company billing                             | Retain the one existing customer/subscription mapping, invoice IDs and editing seats. The import uses local database inserts and issues no purchase or provider request. A restored company signs in again.                                                                 |

Use `tenant-transfer normalize-legacy -tenant <id>` for reviewed mappings and `verify -tenant <id>` for the destination archive. These commands read JSON from stdin and write JSON to stdout. Mapping source-specific fields and roles is an explicit input to normalization. The rehearsal uses synthetic records covering the table families above. Stored procedures, unrecognized source capabilities and arbitrary production exports require a reviewed mapping before import.

## Decision points

1. The operator identifies the company, operations owner, rollback owner and database targets. Confirm the external billing writer, drain jobs and verify a restorable backup. The empty cohort needs no production window.
2. Freeze source writes using the tenant argument. Source sessions can read. Verify the unaffected company's edits. Export the frozen baseline, store it in access-controlled storage and independently record its digest.
3. Import into the prepared target database with the explicit company and `-digest`. A successful import leaves the company frozen. Re-export and compare digest, counts, stable IDs, actor mappings, template versions, seats and invoice IDs. Identical retries return the same result.
4. Before target writes, a failed check leaves the source authoritative. Thaw it and record the aborted cutover.
5. Open target writes only after the checks pass. On a later rollback freeze the target, reconcile jobs and export its current archive. Replace the still-frozen source with `import -tenant <id> -base <source-baseline> -digest <target-current>`. A different current source baseline blocks replacement. Verify the new edit, its actor and revision, job results and billing continuity, then thaw the source. Keep the target frozen until the return is accepted.

Archive files contain tenant records and belong in protected storage. A digest detects changes against the separately recorded checkpoint. The tool omits login sessions and rekeys imported checkout capabilities. Keep original CLinks data and backups under the owner's retention decision.
