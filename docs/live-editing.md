# Collaborative project editing

A first login opens a personal demo with sample field devices and BACnet objects or the provisioned company project. A customer project starts empty and accepts its first device immediately. The local fixture company has explicitly added examples. A returning demo user receives the newly purchased project on the first customer sign-in.

Each create or edit carries a client operation ID. Edits also supply the expected row revision. PostgreSQL serializes the project journal position, checks current access, and commits the valid value, revision, actor, timestamp, before/after values and retrievable result in one transaction. An identical retry returns its saved result. A different operation against a stale revision returns the current row. Device designations are unique within a project. BACnet software addresses are unique within the owning field device. Fixed text can repeat.

A snapshot reads rows and a cursor from the same database snapshot. The event stream resumes after the last acknowledged position. It requests a fresh snapshot for a gap, an unknown cursor or a backlog above 64 changes. Each outbound data frame rechecks the session and current project grant and holds those permission locks across its bounded flush. Revocation can therefore commit between frames. The client preserves open drafts when it receives remote changes.

Presence counts distinct authorized people currently connected to the project. A short database lease covers abrupt disconnects and API restarts. Go replicas share the same durable history and presence store.
