-- A device has one canonical row and one revision. Its original project
-- remains its storage namespace, independently of which projects can open it.
CREATE UNIQUE INDEX editor_tenant_identity ON editor_rows(tenant_id,id);
CREATE TABLE device_project_overrides (
    tenant_id uuid NOT NULL, project_id uuid NOT NULL, device_id uuid NOT NULL,
    direct boolean NOT NULL, inherit boolean NOT NULL DEFAULT true,
    PRIMARY KEY(tenant_id,project_id,device_id),
    FOREIGN KEY(tenant_id,project_id) REFERENCES projects ON DELETE CASCADE,
    FOREIGN KEY(tenant_id,device_id) REFERENCES editor_rows(tenant_id,id) ON DELETE CASCADE
);
CREATE TRIGGER migration_fence BEFORE INSERT OR UPDATE OR DELETE ON device_project_overrides
FOR EACH ROW EXECUTE FUNCTION check_company_writable();

-- Carry the pre-migration audience forward for equipment already assigned to
-- an ancestor shared with another project. A new explicit link can admit it.
INSERT INTO device_project_overrides(tenant_id,project_id,device_id,direct,inherit)
SELECT d.tenant_id,f.project_id,d.device_id,false,false FROM device_assignments d
JOIN project_facilities f ON (f.tenant_id,f.id)=(d.tenant_id,d.system_id) WHERE f.project_id<>d.project_id;

CREATE VIEW project_devices AS
WITH paths AS (
 SELECT tenant_id,project_id,id AS device_id,true AS direct,false AS inherited FROM editor_rows WHERE kind='device'
 UNION ALL SELECT tenant_id,project_id,device_id,direct,false FROM device_project_overrides WHERE direct
 UNION ALL SELECT a.tenant_id,f.project_id,a.device_id,false,true FROM device_assignments a
 JOIN project_facilities f ON (f.tenant_id,f.id)=(a.tenant_id,a.system_id)
), grouped AS (
 SELECT tenant_id,project_id,device_id,bool_or(direct) AS direct,bool_or(inherited) AS inherited
 FROM paths GROUP BY tenant_id,project_id,device_id
)
SELECT g.tenant_id,g.project_id,g.device_id,coalesce(o.direct,g.direct) AS direct,
       (g.inherited AND coalesce(o.inherit,true)) AS inherited
FROM grouped g LEFT JOIN device_project_overrides o USING(tenant_id,project_id,device_id)
WHERE coalesce(o.direct,g.direct) OR (g.inherited AND coalesce(o.inherit,true));

CREATE VIEW project_editor_rows AS
SELECT d.tenant_id,d.project_id,r.project_id AS storage_project_id,r.id,r.kind,r.parent_id,r.revision,r.fields
FROM project_devices d JOIN editor_rows r ON r.tenant_id=d.tenant_id AND coalesce(r.parent_id,r.id)=d.device_id;

CREATE INDEX editor_device_children ON editor_rows(tenant_id,(coalesce(parent_id,id)));
CREATE INDEX assignments_system ON device_assignments(tenant_id,system_id);

CREATE VIEW project_device_assignments AS
SELECT d.tenant_id,d.project_id,d.device_id,f.id AS system_id,a.type_id,a.alarm_id,a.revision
FROM project_devices d JOIN device_assignments a USING(tenant_id,device_id)
LEFT JOIN project_facilities f ON (f.tenant_id,f.project_id,f.id)=(d.tenant_id,d.project_id,a.system_id);

-- Metadata-only invalidations occupy a real journal position and carry no
-- source-project identity. Older clients already reconcile such a gap.
CREATE TABLE editor_invalidations (
    tenant_id uuid NOT NULL, project_id uuid NOT NULL, cursor bigint NOT NULL,
    PRIMARY KEY(tenant_id,project_id,cursor),
    FOREIGN KEY(tenant_id,project_id) REFERENCES project_streams ON DELETE CASCADE
);
CREATE TRIGGER migration_fence BEFORE INSERT OR UPDATE OR DELETE ON editor_invalidations
FOR EACH ROW EXECUTE FUNCTION check_company_writable();

CREATE FUNCTION invalidate_editor_stream(company uuid,target uuid) RETURNS void LANGUAGE sql AS $$
    WITH advance AS (UPDATE project_streams SET cursor=cursor+1
        WHERE tenant_id=company AND project_id=target RETURNING tenant_id,project_id,cursor)
    INSERT INTO editor_invalidations SELECT * FROM advance;
$$;
