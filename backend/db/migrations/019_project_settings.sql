-- Projects can be renamed with an expected revision and deleted softly, so
-- history and restores remain traceable. A deleted project is not accessible.
ALTER TABLE projects
    ADD COLUMN revision bigint NOT NULL DEFAULT 1,
    ADD COLUMN created_at timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN deleted_at timestamptz;

-- project_access builds on project_base_access (010); filter deleted projects there.
CREATE OR REPLACE VIEW project_base_access AS
SELECT m.tenant_id, m.project_id, m.person_id, m.role, p.name,
    NOT t.migration_frozen AND m.role IN ('owner','editor') AND (NOT m.restrict_phases OR coalesce(g.can_write,false))
    AND (sub.tenant_id IS NULL OR (sub.status='active' AND seat.person_id IS NOT NULL)) AS can_write
FROM project_members m JOIN tenants t ON t.id=m.tenant_id
JOIN projects p ON (p.tenant_id,p.id)=(m.tenant_id,m.project_id)
LEFT JOIN phase_grants g ON (g.tenant_id,g.project_id,g.person_id,g.phase)=(m.tenant_id,m.project_id,m.person_id,p.phase)
LEFT JOIN company_subscriptions sub ON sub.tenant_id=m.tenant_id
LEFT JOIN edit_seats seat ON (seat.tenant_id,seat.person_id)=(m.tenant_id,m.person_id)
WHERE (NOT m.restrict_phases OR g.phase IS NOT NULL) AND p.deleted_at IS NULL;
