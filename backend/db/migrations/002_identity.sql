CREATE TABLE identities (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    issuer text NOT NULL,
    subject text NOT NULL,
    email text NOT NULL,
    UNIQUE (issuer, subject)
);

CREATE INDEX identity_email ON identities(email);

ALTER TABLE projects ADD CONSTRAINT project_global_id UNIQUE(id);

CREATE TABLE memberships (
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    person_id uuid NOT NULL REFERENCES identities(id),
    PRIMARY KEY (tenant_id, person_id)
);

ALTER TABLE projects ADD COLUMN phase text NOT NULL DEFAULT 'planning';

CREATE TABLE project_members (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    person_id uuid NOT NULL,
    role text NOT NULL CHECK (role IN ('owner','editor','reader')),
    restrict_phases boolean NOT NULL DEFAULT false,
    PRIMARY KEY (tenant_id, project_id, person_id),
    FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, person_id) REFERENCES memberships ON DELETE CASCADE
);

CREATE TABLE phase_grants (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    person_id uuid NOT NULL,
    phase text NOT NULL,
    can_write boolean NOT NULL,
    PRIMARY KEY (tenant_id, project_id, person_id, phase),
    FOREIGN KEY (tenant_id, project_id, person_id) REFERENCES project_members ON DELETE CASCADE
);

CREATE VIEW project_access AS
SELECT m.tenant_id, m.project_id, m.person_id, m.role, p.name,
    m.role IN ('owner','editor') AND (NOT m.restrict_phases OR coalesce(g.can_write,false)) AS can_write
FROM project_members m
JOIN projects p ON (p.tenant_id,p.id)=(m.tenant_id,m.project_id)
LEFT JOIN phase_grants g ON (g.tenant_id,g.project_id,g.person_id,g.phase)=(m.tenant_id,m.project_id,m.person_id,p.phase)
WHERE NOT m.restrict_phases OR g.phase IS NOT NULL;

CREATE TABLE login_flows (
    state_hash bytea PRIMARY KEY,
    browser_hash bytea NOT NULL,
    nonce text NOT NULL,
    verifier text NOT NULL,
    invite_hash bytea,
    expires_at timestamptz NOT NULL
);
CREATE INDEX login_flow_expiry ON login_flows(expires_at);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    person_id uuid NOT NULL REFERENCES identities(id),
    tenant_id uuid REFERENCES tenants(id),
    project_id uuid,
    expires_at timestamptz NOT NULL,
    FOREIGN KEY (tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE SET NULL (project_id)
);
CREATE INDEX session_expiry ON sessions(expires_at);

CREATE TABLE invitations (
    token_hash bytea PRIMARY KEY,
    id uuid UNIQUE NOT NULL DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    creator_id uuid NOT NULL REFERENCES identities(id),
    email text NOT NULL,
    role text NOT NULL CHECK (role IN ('editor','reader')),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    recipient_id uuid REFERENCES identities(id),
    accepted_by uuid REFERENCES identities(id),
    FOREIGN KEY (tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE CASCADE
);
