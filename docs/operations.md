# Project jobs and recovery

The Go worker claims a queued job in PostgreSQL and renews work by reclaiming an expired lease. After three abandoned claims the job fails visibly. Start the API first so its migrations are available, then start the worker with the same database configuration. The development command manages both processes.

The job records its submitting session digest and actor. Copies require write access in source and destination. Imports require write access; a reader may export and generate a project handoff. The worker rechecks scope on execution and publication. Artifacts and completion notices are readable only by the submitting person with continuing project access. A retry with the same operation ID, file and options refers to the same job. A new worker may reclaim an abandoned lease. Database changes, the completed status, artifact and notification commit together.

Version 2 appends engineering fields and typed alarm data to the device sheet. The importer also accepts version 1 workbooks and preserves the fields absent from their original layout.

The XLSX workbook includes a company/project manifest, a device and BACnet sheet and a facility reference sheet. Update the editable values on the device sheet and import it back into the same project. Its IDs, relationships and row revisions identify the reviewed source records. Invalid or stale cells reject the entire job and report their sheet row and field. The supported pilot limit is 5,000 device/BACnet rows and 2 MiB compressed. Create new assets, change assignments and copy cabinets through the planning and editor workflows.

A handoff TSV lists missing controller details. Downloads use server-chosen filenames. The worker keeps uploaded bytes and generated artifacts in the database, so backup and access checks cover both.

Run the Go command `./cmd/opscheck` with a read-only database credential to collect aggregate counts for recent job failures, queue age, abandoned leases, active event streams lagging committed changes, inconsistent event cursors and local billing divergence. Exit 0 means all counts are zero, 1 reports an operational signal, and 2 reports an unavailable check. Examine the affected subsystem with an authorized operator. Retry abandoned jobs through the worker, reconcile billing from its provider ledger, and restore journal data from a verified backup when required.

The smoke suite performs a custom-format PostgreSQL backup and restores it into a new isolated container. It compares project, history, job and subscription fingerprints. Production backup retention, delivery channels and point-in-time recovery settings are deployment decisions.

The release smoke restore compares equipment IDs and field values, direct and inherited access records, organizations, roles, template versions, batch receipts and event positions. For a pilot upgrade, first restore its backup into a separate database and run the candidate migrations there. Compare existing project memberships, field values and revisions. Confirm the sample typed system, its device and its BACnet child can be read through the demo project. After publishing the pinned image, check both public hostnames and sign in to InfraLink to verify the editor, the project report and the expected organization actions.
