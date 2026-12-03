-- Anlagenteile and Apparate carry a short code; together with the facility
-- hierarchy and the device number they form the BACnet designation.
ALTER TABLE planning_catalog DROP CONSTRAINT planning_catalog_system_type_range;

ALTER TABLE planning_catalog DISABLE TRIGGER migration_fence;
WITH base AS (
    SELECT tenant_id, id, kind,
        coalesce(nullif(left(upper(regexp_replace(name, '[^A-Za-z0-9]', '', 'g')), 3), ''), 'X') AS stem
    FROM planning_catalog WHERE kind IN ('system_part', 'device_type') AND code = ''
), numbered AS (
    SELECT tenant_id, id, stem,
        row_number() OVER (PARTITION BY tenant_id, kind, stem ORDER BY id) AS n
    FROM base
)
UPDATE planning_catalog c SET code = n.stem || CASE WHEN n.n > 1 THEN n.n::text ELSE '' END
FROM numbered n WHERE (c.tenant_id, c.id) = (n.tenant_id, n.id);
ALTER TABLE planning_catalog ENABLE TRIGGER migration_fence;

ALTER TABLE planning_catalog ADD CONSTRAINT planning_catalog_codes CHECK (
    (kind = 'system_type' AND code <> '' AND number_min >= 1 AND number_max >= number_min)
    OR (kind IN ('system_part', 'device_type') AND code ~ '^[A-Z0-9]{1,8}$' AND number_min = 0 AND number_max = 0)
    OR (kind NOT IN ('system_type', 'system_part', 'device_type') AND code = '' AND number_min = 0 AND number_max = 0)
);
CREATE UNIQUE INDEX planning_catalog_device_codes ON planning_catalog (tenant_id, kind, code)
    WHERE kind IN ('system_part', 'device_type');

-- The apparat of a field device is kept once, on the device itself. The
-- assignment keeps the SPS system and the alarm definition.
ALTER TABLE editor_rows DISABLE TRIGGER migration_fence;
UPDATE editor_rows r SET
    fields = r.fields
        || jsonb_build_object('apparatId', a.type_id::text)
        || CASE WHEN coalesce(r.fields->>'systemPartId', '') = '' AND t.parent_id IS NOT NULL
                THEN jsonb_build_object('systemPartId', t.parent_id::text) ELSE '{}'::jsonb END,
    revision = r.revision + 1
FROM device_assignments a JOIN planning_catalog t ON (t.tenant_id, t.id) = (a.tenant_id, a.type_id)
WHERE (r.tenant_id, r.project_id, r.id) = (a.tenant_id, a.project_id, a.device_id)
    AND r.kind = 'device' AND coalesce(r.fields->>'apparatId', '') = ''
    AND (coalesce(r.fields->>'systemPartId', '') = '' OR t.parent_id IS NULL OR r.fields->>'systemPartId' = t.parent_id::text);
ALTER TABLE editor_rows ENABLE TRIGGER migration_fence;

ALTER TABLE template_versions DISABLE TRIGGER migration_fence;
UPDATE template_versions SET body = jsonb_set(
        jsonb_set(body, '{device,apparatId}', to_jsonb(body->'assignment'->>'typeId')),
        '{assignment}', (body->'assignment') - 'typeId')
WHERE coalesce(body->'assignment'->>'typeId', '') <> '' AND coalesce(body->'device'->>'apparatId', '') = '';
UPDATE template_versions SET body = jsonb_set(body, '{assignment}', (body->'assignment') - 'typeId')
WHERE body->'assignment' ? 'typeId';
ALTER TABLE template_versions ENABLE TRIGGER migration_fence;

DROP VIEW project_device_assignments;
ALTER TABLE device_assignments DROP COLUMN type_id;
CREATE VIEW project_device_assignments AS
SELECT d.tenant_id, d.project_id, d.device_id, f.id AS system_id, a.alarm_id, a.revision
FROM project_devices d JOIN device_assignments a USING (tenant_id, device_id)
LEFT JOIN project_facilities f ON (f.tenant_id, f.project_id, f.id) = (d.tenant_id, d.project_id, a.system_id);

-- The designation follows the original InfraLink rule: building code,
-- building group, four-digit SPS system number, GA device of the
-- controller, then system part, apparat and two-digit number. It is NULL
-- while a part is missing, so the stored designation remains in use.
CREATE FUNCTION device_designation(company uuid, device uuid) RETURNS text LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN b.details->>'code' <> '' AND s.details->>'number' ~ '^[0-9]+$'
                 AND c.details->>'gaDevice' <> '' AND p.code <> '' AND t.code <> ''
                 AND r.fields->>'number' ~ '^[0-9]+$'
        THEN concat_ws('_', b.details->>'code', b.details->>'buildingGroup',
                lpad(s.details->>'number', greatest(4, length(s.details->>'number')), '0'), c.details->>'gaDevice',
                p.code || t.code || lpad(r.fields->>'number', greatest(2, length(r.fields->>'number')), '0'))
    END
    FROM editor_rows r
    JOIN device_assignments a ON (a.tenant_id, a.project_id, a.device_id) = (r.tenant_id, r.project_id, r.id)
    JOIN facility_nodes s ON (s.tenant_id, s.id) = (a.tenant_id, a.system_id) AND s.kind = 'system'
    JOIN facility_nodes c ON (c.tenant_id, c.id) = (s.tenant_id, s.parent_id) AND c.kind = 'controller'
    JOIN facility_nodes k ON (k.tenant_id, k.id) = (c.tenant_id, c.parent_id) AND k.kind = 'cabinet'
    JOIN facility_nodes b ON (b.tenant_id, b.id) = (k.tenant_id, k.parent_id) AND b.kind = 'building'
    JOIN planning_catalog p ON (p.tenant_id, p.id::text) = (r.tenant_id, r.fields->>'systemPartId')
    JOIN planning_catalog t ON (t.tenant_id, t.id::text) = (r.tenant_id, r.fields->>'apparatId')
    WHERE r.tenant_id = company AND r.id = device AND r.kind = 'device'
$$;
