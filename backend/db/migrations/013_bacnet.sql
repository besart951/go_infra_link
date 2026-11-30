-- Technical addresses can be exchanged within one explicit batch.
-- Ordinary single-cell writes still check uniqueness immediately.
DROP INDEX software_address;
ALTER TABLE editor_rows
    ADD COLUMN bacnet_type text GENERATED ALWAYS AS (CASE WHEN kind='bacnet' THEN fields->>'softwareType' END) STORED,
    ADD COLUMN bacnet_number text GENERATED ALWAYS AS (CASE WHEN kind='bacnet' THEN fields->>'softwareNumber' END) STORED,
    ADD CONSTRAINT editor_bacnet_address_unique UNIQUE (tenant_id,project_id,parent_id,bacnet_type,bacnet_number)
        DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE planning_catalog DROP CONSTRAINT planning_catalog_kind_check;
ALTER TABLE planning_catalog ADD CONSTRAINT planning_catalog_kind_check
    CHECK (kind IN ('system_part','device_type','alarm_field','alarm_definition','notification_class','state_text','system_type'));

CREATE TABLE editor_batch_receipts (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    actor_id uuid NOT NULL REFERENCES identities(id),
    operation_id uuid NOT NULL,
    request_digest bytea NOT NULL,
    PRIMARY KEY(tenant_id,project_id,actor_id,operation_id),
    FOREIGN KEY(tenant_id,project_id) REFERENCES projects(tenant_id,id) ON DELETE CASCADE
);

CREATE TRIGGER migration_fence
    BEFORE INSERT OR UPDATE OR DELETE ON editor_batch_receipts
    FOR EACH ROW EXECUTE FUNCTION check_company_writable();

CREATE INDEX editor_bacnet_reference_lookup ON editor_rows(tenant_id,project_id,parent_id,(fields->>'softwareReferenceId'))
    WHERE kind='bacnet' AND fields->>'softwareReferenceId' IS NOT NULL;

