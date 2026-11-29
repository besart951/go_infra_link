ALTER TABLE memberships ADD COLUMN administer boolean NOT NULL DEFAULT false;
UPDATE memberships m SET administer=true WHERE EXISTS(SELECT 1 FROM customer_starts c WHERE c.tenant_id=m.tenant_id AND c.claimed_by=m.person_id)
 OR EXISTS(SELECT 1 FROM tenants t JOIN project_members pm ON pm.tenant_id=t.id WHERE t.id=m.tenant_id AND t.is_demo AND pm.person_id=m.person_id AND pm.role='owner');

-- Facility nodes are shared inside a company; a project has a direct link to
-- a node and inherits its descendants. Device assignments stay project-scoped.
CREATE TABLE facility_nodes (
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    parent_id uuid,
    kind text NOT NULL CHECK(kind IN ('building','cabinet','controller','system')),
    name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 160),
    address text NOT NULL DEFAULT '',
    revision bigint NOT NULL DEFAULT 1,
    PRIMARY KEY(tenant_id,id),
    FOREIGN KEY(tenant_id,parent_id) REFERENCES facility_nodes(tenant_id,id)
);
CREATE INDEX facility_children ON facility_nodes(tenant_id,parent_id);
CREATE TABLE facility_links (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    node_id uuid NOT NULL,
    PRIMARY KEY(tenant_id,project_id,node_id),
    FOREIGN KEY(tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE CASCADE,
    FOREIGN KEY(tenant_id,node_id) REFERENCES facility_nodes(tenant_id,id) ON DELETE CASCADE
);
CREATE VIEW project_facilities AS
WITH RECURSIVE visible(tenant_id,project_id,node_id) AS (
    SELECT tenant_id,project_id,node_id FROM facility_links
    UNION
    SELECT v.tenant_id,v.project_id,n.id FROM visible v JOIN facility_nodes n ON (n.tenant_id,n.parent_id)=(v.tenant_id,v.node_id)
)
SELECT v.tenant_id,v.project_id,n.id,n.parent_id,n.kind,n.name,n.address,n.revision,
       EXISTS(SELECT 1 FROM facility_links l WHERE (l.tenant_id,l.project_id,l.node_id)=(v.tenant_id,v.project_id,n.id)) AS direct
FROM visible v JOIN facility_nodes n ON (n.tenant_id,n.id)=(v.tenant_id,v.node_id);

CREATE TABLE planning_catalog (
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    kind text NOT NULL CHECK(kind IN ('system_part','device_type','alarm_field','alarm_definition','notification_class')),
    name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 160),
    parent_id uuid,
    notification_id uuid,
    revision bigint NOT NULL DEFAULT 1,
    PRIMARY KEY(tenant_id,id),
    UNIQUE(tenant_id,kind,name),
    FOREIGN KEY(tenant_id,parent_id) REFERENCES planning_catalog(tenant_id,id),
    FOREIGN KEY(tenant_id,notification_id) REFERENCES planning_catalog(tenant_id,id)
);
CREATE TABLE device_assignments (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    device_id uuid NOT NULL,
    system_id uuid,
    type_id uuid,
    alarm_id uuid,
    revision bigint NOT NULL DEFAULT 1,
    PRIMARY KEY(tenant_id,project_id,device_id),
    FOREIGN KEY(tenant_id,project_id,device_id) REFERENCES editor_rows(tenant_id,project_id,id) ON DELETE CASCADE,
    FOREIGN KEY(tenant_id,system_id) REFERENCES facility_nodes(tenant_id,id),
    FOREIGN KEY(tenant_id,type_id) REFERENCES planning_catalog(tenant_id,id),
    FOREIGN KEY(tenant_id,alarm_id) REFERENCES planning_catalog(tenant_id,id)
);
CREATE TABLE planning_history (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    entry_id bigint GENERATED ALWAYS AS IDENTITY,
    actor_id uuid NOT NULL REFERENCES identities(id),
    entity_id uuid NOT NULL,
    kind text NOT NULL,
    operation text NOT NULL,
    before_state jsonb,
    after_state jsonb,
    revision bigint NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(tenant_id,project_id,entry_id),
    FOREIGN KEY(tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE CASCADE
);

CREATE TABLE project_templates (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    version integer NOT NULL DEFAULT 0,
    PRIMARY KEY(tenant_id,project_id,id),
    FOREIGN KEY(tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE CASCADE
);
CREATE TABLE template_versions (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    template_id uuid NOT NULL,
    version integer NOT NULL,
    body jsonb NOT NULL,
    PRIMARY KEY(tenant_id,project_id,template_id,version),
    FOREIGN KEY(tenant_id,project_id,template_id) REFERENCES project_templates ON DELETE CASCADE
);
CREATE TABLE template_origins (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    device_id uuid NOT NULL,
    template_id uuid NOT NULL,
    version integer NOT NULL,
    PRIMARY KEY(tenant_id,project_id,device_id),
    FOREIGN KEY(tenant_id,project_id,device_id) REFERENCES editor_rows(tenant_id,project_id,id) ON DELETE CASCADE,
    FOREIGN KEY(tenant_id,project_id,template_id,version) REFERENCES template_versions
);

CREATE TABLE planning_commands (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    actor_id uuid NOT NULL REFERENCES identities(id),
    operation_id text NOT NULL,
    command jsonb NOT NULL,
    result jsonb NOT NULL,
    PRIMARY KEY(tenant_id,project_id,actor_id,operation_id),
    FOREIGN KEY(tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE CASCADE
);
