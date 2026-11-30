# Collaborative project editing

A first login opens a personal demo with sample field devices and BACnet objects or the provisioned company project. A customer project starts empty and accepts its first device immediately. The local fixture company has explicitly added examples. A returning demo user receives the newly purchased project on the first customer sign-in.

Each create or edit carries a client operation ID. Edits also supply the expected row revision. PostgreSQL serializes the project journal position, checks current access, and commits the valid value, revision, actor, timestamp, before/after values and retrievable result in one transaction. An identical retry returns its saved result. A different operation against a stale revision returns the current row. Device designations are unique within a project. BACnet software addresses are unique within the owning field device. Fixed text can repeat.

A snapshot reads rows and a cursor from the same database snapshot. The event stream resumes after the last acknowledged position. It requests a fresh snapshot for a gap, an unknown cursor or a backlog above 64 changes. Each outbound data frame rechecks the session and current project grant and holds those permission locks across its bounded flush. Revocation can therefore commit between frames. The client preserves open drafts when it receives remote changes.

Presence counts distinct authorized people currently connected to the project. A short database lease covers abrupt disconnects and API restarts. Go replicas share the same durable history and presence store.

## Reviewing and saving changes

An edit creates a local draft. Enter or leaving a cell keeps the value in the draft. The save action submits the reviewed rows, BACnet deletions and new items in one transaction. Each existing row carries its expected revision. Validation errors, conflicting revisions and duplicate device-local software addresses reject the entire batch. Compare the conflicting value before choosing whether to keep the draft or the server value. The current tab retains the edited values, base revisions and an unacknowledged operation across reloads. A fresh access check gates recovery. For a recovered field edit, the server checks the complete history since its base revision, including edits made through a linked project. It combines changes to different fields when every revision is accounted for. An overlapping edit, a special operation or a gap requires explicit conflict resolution. Deletions always require the original revision. When a device becomes inaccessible its previous server values disappear. Signing out clears the tab’s drafts.

The device list loads in pages of 100. Opening a device loads its detailed fields, BACnet objects and referenced labels. A system link opens the devices assigned to that system in the current project. Shared equipment has one stored value and revision across its permitted projects. Link changes request a new snapshot wherever the visible equipment changes.

Device templates preserve references between their BACnet children, including forward links. Each application creates independent object IDs. Project catalogue entries define typed alarm values, state texts and notification classes.

An apparat number occupies a slot within its SPS system, system part and device type. Numbered devices in a system need a valid part and type combination. An unassigned device can retain its number until it is moved into a system. A batch can swap numbers in one transaction. The editor assigns a newly drafted device to the active system when there is one. Reusable templates leave the apparat number open so that the target device can receive its own number.

## Alarm fields and rules

A BACnet object can use an alarm type on its own or a named definition. The type supplies ordered fields, defaults, units, validation and editability. A definition can override supported settings on those assignments. The editor identifies the effective rule and the source of each stored value. Older values without source information are labelled accordingly.

The service checks changes to an alarm schema against existing objects and immutable project template versions before publishing it. Manual values, imported values and defaults retain their meaning across compatible schema revisions. The server resolves the original template version when a planner applies a template in the editor. The workbook importer assigns the import origin. Decimal rule limits travel as text through the browser and are checked without rounding to JavaScript numbers.
