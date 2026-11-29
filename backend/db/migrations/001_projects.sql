CREATE TABLE tenants (
    id uuid PRIMARY KEY,
    name text NOT NULL CHECK (length(trim(name)) > 0),
    is_demo boolean NOT NULL DEFAULT false
);

CREATE TABLE projects (
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    id uuid NOT NULL,
    name text NOT NULL CHECK (length(trim(name)) > 0),
    PRIMARY KEY (tenant_id, id)
);
