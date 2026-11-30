ALTER TABLE planning_catalog
    ADD COLUMN metadata jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(metadata)='object'),
    DROP CONSTRAINT planning_catalog_kind_check,
    ADD CONSTRAINT planning_catalog_kind_check CHECK(kind IN
      ('system_part','device_type','system_type','alarm_field','alarm_definition','notification_class','state_text','unit','alarm_type'));

CREATE UNIQUE INDEX catalog_state_text_reference ON planning_catalog(tenant_id, (metadata->>'referenceNumber'))
    WHERE kind='state_text' AND metadata ? 'referenceNumber';
CREATE UNIQUE INDEX catalog_notification_number ON planning_catalog(tenant_id, (metadata->>'number'))
    WHERE kind='notification_class' AND metadata ? 'number';
