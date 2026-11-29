CREATE TABLE project_jobs (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    actor_id uuid NOT NULL REFERENCES identities(id),
    session_hash bytea NOT NULL,
    operation_id text NOT NULL,
    kind text NOT NULL CHECK(kind IN ('export','import','copy','handoff')),
    request jsonb NOT NULL,
    input_hash bytea NOT NULL,
    input_file bytea,
    status text NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','running','completed','failed','revoked')),
    lease uuid,
    lease_until timestamptz,
    attempts integer NOT NULL DEFAULT 0,
    detail jsonb NOT NULL DEFAULT '{}',
    artifact bytea,
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    PRIMARY KEY(tenant_id,project_id,id),
    FOREIGN KEY(tenant_id,project_id) REFERENCES projects(tenant_id,id),
    UNIQUE(tenant_id,project_id,actor_id,operation_id)
);
CREATE INDEX job_dispatch ON project_jobs(status,lease_until,created_at);
CREATE TABLE job_notifications (
    job_id uuid NOT NULL REFERENCES project_jobs(id),
    recipient uuid NOT NULL REFERENCES identities(id),
    at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(job_id,recipient)
);

CREATE TABLE copied_devices (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    device_id uuid NOT NULL,
    source_project_id uuid NOT NULL,
    source_device_id uuid NOT NULL,
    job_id uuid NOT NULL REFERENCES project_jobs(id),
    PRIMARY KEY(tenant_id,project_id,device_id),
    FOREIGN KEY(tenant_id,project_id,device_id) REFERENCES editor_rows(tenant_id,project_id,id)
);
