CREATE TABLE org_teams (
    tenant_id uuid NOT NULL REFERENCES tenants, id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL, description text NOT NULL DEFAULT '', version bigint NOT NULL DEFAULT 1,
    PRIMARY KEY(tenant_id,id), UNIQUE(tenant_id,name)
);
CREATE TABLE org_team_members (
    tenant_id uuid NOT NULL, team_id uuid NOT NULL, person_id uuid NOT NULL,
    role text NOT NULL CHECK(role IN ('member','manager','owner')),
    PRIMARY KEY(tenant_id,team_id,person_id),
    FOREIGN KEY(tenant_id,team_id) REFERENCES org_teams ON DELETE CASCADE,
    FOREIGN KEY(tenant_id,person_id) REFERENCES memberships ON DELETE CASCADE
);
CREATE TABLE org_phases (
    tenant_id uuid NOT NULL REFERENCES tenants, id text NOT NULL DEFAULT gen_random_uuid()::text,
    name text NOT NULL, version bigint NOT NULL DEFAULT 1,
    PRIMARY KEY(tenant_id,id), UNIQUE(tenant_id,name)
);
-- Previously projects and their grants used stable text keys. Keep those keys
-- addressable even when a company has never opened its phase directory.
CREATE VIEW organization_phases AS
SELECT tenant_id,id,name,version FROM org_phases
UNION ALL
SELECT k.tenant_id,k.id,CASE k.id WHEN 'planning' THEN 'Planung' ELSE k.id END,0::bigint
FROM (SELECT id AS tenant_id,'planning' AS id FROM tenants
      UNION SELECT tenant_id,phase FROM projects UNION SELECT tenant_id,phase FROM phase_grants) k
WHERE NOT EXISTS(SELECT 1 FROM org_phases p WHERE (p.tenant_id,p.id)=(k.tenant_id,k.id));
CREATE TABLE org_roles (
    tenant_id uuid NOT NULL REFERENCES tenants, id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL, version bigint NOT NULL DEFAULT 1, archived boolean NOT NULL DEFAULT false,
    PRIMARY KEY(tenant_id,id), UNIQUE(tenant_id,name)
);
CREATE TABLE org_role_rights (
    tenant_id uuid NOT NULL, role_id uuid NOT NULL, phase_id text NOT NULL, can_write boolean NOT NULL,
    PRIMARY KEY(tenant_id,role_id,phase_id),
    FOREIGN KEY(tenant_id,role_id) REFERENCES org_roles ON DELETE CASCADE
);
CREATE TABLE project_role_scopes (
    tenant_id uuid NOT NULL, project_id uuid NOT NULL, person_id uuid NOT NULL,
    PRIMARY KEY(tenant_id,project_id,person_id),
    FOREIGN KEY(tenant_id,project_id,person_id) REFERENCES project_members ON DELETE CASCADE
);
CREATE TABLE project_role_assignments (
    tenant_id uuid NOT NULL, project_id uuid NOT NULL, person_id uuid NOT NULL, role_id uuid NOT NULL,
    PRIMARY KEY(tenant_id,project_id,person_id,role_id),
    FOREIGN KEY(tenant_id,project_id,person_id) REFERENCES project_role_scopes ON DELETE CASCADE,
    FOREIGN KEY(tenant_id,role_id) REFERENCES org_roles
);
CREATE TABLE organization_audit (
    tenant_id uuid NOT NULL REFERENCES tenants, id uuid NOT NULL DEFAULT gen_random_uuid(),
    actor_id uuid NOT NULL REFERENCES identities, action text NOT NULL, command jsonb NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(), PRIMARY KEY(tenant_id,id)
);
DO $$
DECLARE tab text;
BEGIN
    FOREACH tab IN ARRAY ARRAY['org_teams','org_team_members','org_phases','org_roles','org_role_rights','project_role_scopes','project_role_assignments','organization_audit'] LOOP
        EXECUTE format('CREATE TRIGGER migration_fence BEFORE INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION check_company_writable()',tab);
    END LOOP;
END $$;

-- Keep the former access policy as a lower bound on restrictions, including
-- legacy phase grants, seat entitlement, subscription and migration freeze.
ALTER VIEW project_access RENAME TO project_base_access;
CREATE VIEW project_access AS
SELECT b.tenant_id,b.project_id,b.person_id,b.role,b.name,
    b.can_write AND (s.person_id IS NULL OR rights.can_write) AS can_write
FROM project_base_access b
JOIN projects p ON (p.tenant_id,p.id)=(b.tenant_id,b.project_id)
LEFT JOIN project_role_scopes s ON (s.tenant_id,s.project_id,s.person_id)=(b.tenant_id,b.project_id,b.person_id)
LEFT JOIN LATERAL (
    SELECT bool_or(r.can_write) AS can_write FROM project_role_assignments a
    JOIN org_roles o ON (o.tenant_id,o.id)=(a.tenant_id,a.role_id) AND NOT o.archived
    JOIN org_role_rights r ON (r.tenant_id,r.role_id)=(o.tenant_id,o.id) AND r.phase_id=p.phase
    WHERE (a.tenant_id,a.project_id,a.person_id)=(b.tenant_id,b.project_id,b.person_id)
) rights ON true
WHERE s.person_id IS NULL OR rights.can_write IS NOT NULL;
