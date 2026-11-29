CREATE TABLE customer_starts (
    reference text PRIMARY KEY,
    email text NOT NULL,
    tenant_id uuid NOT NULL UNIQUE,
    project_id uuid NOT NULL,
    opened_at timestamptz,
    claimed_by uuid REFERENCES identities(id),
    FOREIGN KEY (tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE CASCADE
);
CREATE INDEX unclaimed_customer_start ON customer_starts(email) WHERE claimed_by IS NULL;
