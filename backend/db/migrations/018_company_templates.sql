-- Company object data: versioned device templates with their BACnet objects.
-- Projects copy a version into their own object templates.
CREATE TABLE company_templates (
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 160),
    apparat_ids uuid[] NOT NULL DEFAULT '{}',
    active_version integer NOT NULL CHECK (active_version >= 1),
    revision bigint NOT NULL DEFAULT 1,
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, name)
);
CREATE TABLE company_template_versions (
    tenant_id uuid NOT NULL,
    template_id uuid NOT NULL,
    version integer NOT NULL CHECK (version >= 1),
    body jsonb NOT NULL,
    actor_id uuid NOT NULL REFERENCES identities(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (tenant_id, template_id, version),
    FOREIGN KEY (tenant_id, template_id) REFERENCES company_templates ON DELETE CASCADE
);
ALTER TABLE project_templates
    ADD COLUMN source_template_id uuid,
    ADD COLUMN source_version integer,
    ADD FOREIGN KEY (tenant_id, source_template_id) REFERENCES company_templates (tenant_id, id);
CREATE INDEX project_templates_source ON project_templates (tenant_id, source_template_id);

DO $$
DECLARE tab text;
BEGIN
    FOREACH tab IN ARRAY ARRAY['company_templates', 'company_template_versions'] LOOP
        EXECUTE format('CREATE TRIGGER migration_fence BEFORE INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION check_company_writable()', tab);
    END LOOP;
END;
$$;

-- New demo companies receive two object data templates, so the template
-- flow can be tried without setup. Catalogue entries stay the company's own.
CREATE FUNCTION seed_company_templates(company uuid, actor uuid) RETURNS void LANGUAGE plpgsql AS $$
DECLARE template uuid;
BEGIN
    IF EXISTS (SELECT 1 FROM company_templates WHERE tenant_id = company) THEN RETURN; END IF;
    INSERT INTO company_templates (tenant_id, name, active_version) VALUES (company, 'Temperaturfühler', 1)
        RETURNING id INTO template;
    INSERT INTO company_template_versions (tenant_id, template_id, version, body, actor_id) VALUES (company, template, 1, jsonb_build_object(
        'device', jsonb_build_object('name', 'Temperaturfühler'),
        'children', jsonb_build_array(jsonb_build_object('fixedText', 'Temperatur', 'softwareType', 'AI', 'softwareNumber', '1'))), actor);
    INSERT INTO company_templates (tenant_id, name, active_version) VALUES (company, 'Ventil stetig', 1)
        RETURNING id INTO template;
    INSERT INTO company_template_versions (tenant_id, template_id, version, body, actor_id) VALUES (company, template, 1, jsonb_build_object(
        'device', jsonb_build_object('name', 'Ventil'),
        'children', jsonb_build_array(
            jsonb_build_object('fixedText', 'Stellsignal', 'softwareType', 'AO', 'softwareNumber', '1'),
            jsonb_build_object('fixedText', 'Rückmeldung', 'softwareType', 'AI', 'softwareNumber', '1'),
            jsonb_build_object('fixedText', 'Störung', 'softwareType', 'BI', 'softwareNumber', '1'))), actor);
END;
$$;
