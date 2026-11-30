ALTER TABLE planning_catalog
    DROP CONSTRAINT planning_catalog_kind_check,
    ADD CONSTRAINT planning_catalog_kind_check CHECK(kind IN ('system_part','device_type','alarm_field','alarm_definition','notification_class','system_type')),
    ADD COLUMN code text NOT NULL DEFAULT '',
    ADD COLUMN number_min integer NOT NULL DEFAULT 0,
    ADD COLUMN number_max integer NOT NULL DEFAULT 0,
    ADD CONSTRAINT planning_catalog_system_type_range CHECK(
        (kind='system_type' AND code<>'' AND number_min>=1 AND number_max>=number_min)
        OR (kind<>'system_type' AND code='' AND number_min=0 AND number_max=0)
    );

CREATE UNIQUE INDEX planning_catalog_system_code ON planning_catalog(tenant_id,code) WHERE kind='system_type';

ALTER TABLE facility_nodes
    ADD COLUMN details jsonb NOT NULL DEFAULT '{}',
    ADD COLUMN system_type_id uuid,
    ADD CONSTRAINT facility_nodes_system_type FOREIGN KEY(tenant_id,system_type_id) REFERENCES planning_catalog(tenant_id,id),
    ADD CONSTRAINT facility_nodes_system_kind CHECK(system_type_id IS NULL OR kind='system');

CREATE UNIQUE INDEX facility_building_code ON facility_nodes(tenant_id,(details->>'code'),(details->>'buildingGroup'))
    WHERE kind='building' AND details->>'code'<>'';
CREATE UNIQUE INDEX facility_cabinet_number ON facility_nodes(tenant_id,parent_id,(details->>'number'))
    WHERE kind='cabinet' AND details->>'number'<>'';
CREATE UNIQUE INDEX facility_controller_ga ON facility_nodes(tenant_id,parent_id,(details->>'gaDevice'))
    WHERE kind='controller' AND details->>'gaDevice'<>'';
CREATE UNIQUE INDEX facility_system_number ON facility_nodes(tenant_id,parent_id,system_type_id,(details->>'number'))
    WHERE kind='system' AND system_type_id IS NOT NULL;

CREATE OR REPLACE VIEW project_facilities AS
WITH RECURSIVE visible(tenant_id,project_id,node_id) AS (
    SELECT tenant_id,project_id,node_id FROM facility_links
    UNION
    SELECT v.tenant_id,v.project_id,n.id FROM visible v JOIN facility_nodes n ON (n.tenant_id,n.parent_id)=(v.tenant_id,v.node_id)
)
SELECT v.tenant_id,v.project_id,n.id,n.parent_id,n.kind,n.name,n.address,n.revision,
       EXISTS(SELECT 1 FROM facility_links l WHERE (l.tenant_id,l.project_id,l.node_id)=(v.tenant_id,v.project_id,n.id)) AS direct,
       n.details,n.system_type_id
FROM visible v JOIN facility_nodes n ON (n.tenant_id,n.id)=(v.tenant_id,v.node_id);

CREATE FUNCTION seed_structure_example(company uuid,demo_project uuid,assign_demo boolean) RETURNS void LANGUAGE plpgsql AS $$
DECLARE building uuid;
DECLARE cabinet uuid;
DECLARE controller uuid;
DECLARE system uuid;
DECLARE system_type uuid;
DECLARE sensor uuid;
DECLARE designation text;
DECLARE suffix integer := 1;
BEGIN
    IF NOT EXISTS(SELECT 1 FROM tenants t WHERE t.id=company AND t.is_demo AND NOT t.migration_frozen)
       OR EXISTS(SELECT 1 FROM project_facilities f WHERE f.tenant_id=company AND f.project_id=demo_project) THEN
        RETURN;
    END IF;

    INSERT INTO planning_catalog(tenant_id,kind,name,code,number_min,number_max)
        VALUES(company,'system_type','Demotyp Heizung','DEMO-HZG',1,19)
        ON CONFLICT DO NOTHING RETURNING id INTO system_type;
    IF system_type IS NULL THEN
        SELECT id INTO system_type FROM planning_catalog WHERE tenant_id=company AND kind='system_type'
            AND code='DEMO-HZG' AND number_min=1 AND number_max=19;
        IF system_type IS NULL THEN RETURN; END IF;
    END IF;

    INSERT INTO facility_nodes(tenant_id,kind,name,details)
        VALUES(company,'building','Schulhaus Sonnenrain','{"code":"SONN","buildingGroup":1,"description":"Demogebäude"}')
        RETURNING id INTO building;
    INSERT INTO facility_links(tenant_id,project_id,node_id) VALUES(company,demo_project,building);
    INSERT INTO facility_nodes(tenant_id,parent_id,kind,name,details)
        VALUES(company,building,'cabinet','Schaltschrank 1','{"number":"1"}') RETURNING id INTO cabinet;
    INSERT INTO facility_nodes(tenant_id,parent_id,kind,name,address,details)
        VALUES(company,cabinet,'controller','SONN_1_HEI','192.0.2.10',
               '{"gaDevice":"HEI","description":"Heizungssteuerung","location":"Technikraum","subnet":"255.255.255.0","gateway":"192.0.2.1","vlan":"20"}')
        RETURNING id INTO controller;
    INSERT INTO facility_nodes(tenant_id,parent_id,kind,name,system_type_id,details)
        VALUES(company,controller,'system','Demo-Heizung',system_type,'{"number":"1","documentName":"Heizung"}')
        RETURNING id INTO system;
    IF assign_demo THEN
        SELECT id INTO sensor FROM editor_rows
        WHERE tenant_id=company AND project_id=demo_project AND kind='device' AND fields->>'designation'='T01';
    ELSE
        -- Existing demo devices retain their current assignment and revision.
        LOOP
            designation := 'DEMO-SPS-' || CASE WHEN suffix<10 THEN '0' || suffix::text ELSE suffix::text END;
            EXIT WHEN NOT EXISTS(SELECT 1 FROM editor_rows
                WHERE tenant_id=company AND project_id=demo_project AND kind='device' AND lower(fields->>'designation')=lower(designation));
            suffix := suffix + 1;
        END LOOP;
        INSERT INTO editor_rows(tenant_id,project_id,kind,fields)
            VALUES(company,demo_project,'device',jsonb_build_object('designation',designation,'name','Demo Raumtemperatur'))
            RETURNING id INTO sensor;
        INSERT INTO editor_rows(tenant_id,project_id,kind,parent_id,fields)
            VALUES(company,demo_project,'bacnet',sensor,'{"fixedText":"Demo Raumtemperatur","softwareType":"AI","softwareNumber":"1"}');
    END IF;
    IF sensor IS NOT NULL THEN
        INSERT INTO device_assignments(tenant_id,project_id,device_id,system_id)
            VALUES(company,demo_project,sensor,system) ON CONFLICT DO NOTHING;
    END IF;
END;
$$;

ALTER FUNCTION seed_editor_example(uuid,uuid) RENAME TO seed_editor_rows_example;
CREATE FUNCTION seed_editor_example(company uuid,demo_project uuid) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    PERFORM seed_editor_rows_example(company,demo_project);
    PERFORM seed_structure_example(company,demo_project,true);
END;
$$;

SELECT seed_structure_example(p.tenant_id,p.id,false)
FROM projects p JOIN tenants t ON t.id=p.tenant_id
WHERE t.is_demo AND p.name='Schulhaus Sonnenrain'
  AND NOT EXISTS(SELECT 1 FROM facility_nodes n WHERE n.tenant_id=t.id);
