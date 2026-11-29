CREATE TABLE project_streams (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    cursor bigint NOT NULL DEFAULT 0 CHECK (cursor >= 0),
    PRIMARY KEY (tenant_id, project_id),
    FOREIGN KEY (tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE CASCADE
);

CREATE TABLE editor_rows (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    kind text NOT NULL CHECK (kind IN ('device','bacnet')),
    parent_id uuid,
    parent_kind text GENERATED ALWAYS AS (CASE WHEN kind = 'bacnet' THEN 'device'::text END) STORED,
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    fields jsonb NOT NULL CHECK (jsonb_typeof(fields)='object'),
    PRIMARY KEY (tenant_id,project_id,id),
    UNIQUE (tenant_id,project_id,id,kind),
    FOREIGN KEY (tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id,project_id,parent_id,parent_kind) REFERENCES editor_rows(tenant_id,project_id,id,kind),
    CHECK ((kind='bacnet')=(parent_id IS NOT NULL))
);
CREATE UNIQUE INDEX device_designation ON editor_rows (tenant_id,project_id,(lower(fields->>'designation'))) WHERE kind='device';
CREATE UNIQUE INDEX software_address ON editor_rows (tenant_id,project_id,parent_id,(fields->>'softwareType'),(fields->>'softwareNumber')) WHERE kind='bacnet';

-- This journal supplies both history and ordered, resumable delivery.
CREATE TABLE editor_changes (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    cursor bigint NOT NULL,
    actor_id uuid NOT NULL REFERENCES identities(id),
    operation_id text NOT NULL,
    row_id uuid NOT NULL,
    field text NOT NULL,
    before_value text NOT NULL,
    after_value text NOT NULL,
    expected_revision bigint NOT NULL,
    row_after jsonb NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (tenant_id,project_id,cursor),
    UNIQUE (tenant_id,project_id,actor_id,operation_id),
    FOREIGN KEY (tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE CASCADE
);

CREATE TABLE editor_presence (
    connection_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    session_hash bytea NOT NULL REFERENCES sessions(token_hash) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    FOREIGN KEY (tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE CASCADE
);
CREATE INDEX editor_presence_project ON editor_presence(tenant_id,project_id,expires_at);

CREATE FUNCTION init_editor_stream() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO project_streams(tenant_id,project_id) VALUES (NEW.tenant_id,NEW.id);
    RETURN NEW;
END;
$$;
CREATE TRIGGER project_editor_stream AFTER INSERT ON projects FOR EACH ROW EXECUTE FUNCTION init_editor_stream();
INSERT INTO project_streams(tenant_id,project_id) SELECT tenant_id,id FROM projects;

CREATE FUNCTION seed_editor_example(company uuid,project uuid) RETURNS void LANGUAGE plpgsql AS $$
DECLARE sensor uuid;
BEGIN
    INSERT INTO editor_rows(tenant_id,project_id,kind,fields)
      VALUES(company,project,'device','{"designation":"T01","name":"Raumtemperatur"}') RETURNING id INTO sensor;
    INSERT INTO editor_rows(tenant_id,project_id,kind,fields)
      VALUES(company,project,'device','{"designation":"V01","name":"Heizventil"}');
    INSERT INTO editor_rows(tenant_id,project_id,kind,parent_id,fields) VALUES
      (company,project,'bacnet',sensor,'{"fixedText":"Raumtemperatur","softwareType":"AI","softwareNumber":"1"}'),
      (company,project,'bacnet',sensor,'{"fixedText":"Raumtemperatur","softwareType":"AV","softwareNumber":"2"}');
END;
$$;
SELECT seed_editor_example(p.tenant_id,p.id) FROM projects p JOIN tenants t ON t.id=p.tenant_id WHERE t.is_demo;
