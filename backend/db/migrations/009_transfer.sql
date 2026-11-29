ALTER TABLE tenants ADD COLUMN migration_frozen boolean NOT NULL DEFAULT false;

CREATE TABLE transfer_receipts (
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    digest text NOT NULL,
    imported_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(tenant_id,digest)
);

-- Fence normal database writers while a company is under transfer. The
-- exclusive tenant row lock acquired by freeze waits for admitted mutations.
CREATE FUNCTION check_company_writable() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE company uuid; frozen boolean;
BEGIN
    IF TG_TABLE_NAME IN ('billing_invoices','billing_events','fixture_subscriptions','fixture_invoices','fixture_commands') THEN
        SELECT tenant_id INTO company FROM billing_orders WHERE id=CASE WHEN TG_OP='DELETE' THEN OLD.order_id ELSE NEW.order_id END FOR SHARE;
    ELSIF TG_TABLE_NAME='job_notifications' THEN
        SELECT tenant_id INTO company FROM project_jobs WHERE id=CASE WHEN TG_OP='DELETE' THEN OLD.job_id ELSE NEW.job_id END FOR SHARE;
    ELSIF TG_OP='DELETE' THEN company=OLD.tenant_id;
    ELSE company=NEW.tenant_id;
    END IF;
    IF company IS NOT NULL THEN
       SELECT migration_frozen INTO frozen FROM tenants WHERE id=company FOR SHARE;
       IF frozen THEN RAISE EXCEPTION USING ERRCODE='P0001',MESSAGE='company_frozen'; END IF;
    END IF;
    IF TG_OP='DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END;
$$;
DO $$
DECLARE tab text;
BEGIN
    FOREACH tab IN ARRAY ARRAY['projects','memberships','project_members','phase_grants','project_streams','editor_rows','editor_changes',
      'customer_starts','billing_orders','company_subscriptions','edit_seats','facility_nodes','facility_links','planning_catalog','device_assignments',
      'planning_history','project_templates','template_versions','template_origins','planning_commands','project_jobs','copied_devices','billing_invoices','billing_events','fixture_subscriptions','fixture_invoices','fixture_commands','job_notifications'] LOOP
        EXECUTE format('CREATE TRIGGER migration_fence BEFORE INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION check_company_writable()',tab);
    END LOOP;
END;
$$;

CREATE OR REPLACE VIEW project_access AS
SELECT m.tenant_id, m.project_id, m.person_id, m.role, p.name,
    NOT t.migration_frozen AND m.role IN ('owner','editor') AND (NOT m.restrict_phases OR coalesce(g.can_write,false))
    AND (sub.tenant_id IS NULL OR (sub.status='active' AND seat.person_id IS NOT NULL)) AS can_write
FROM project_members m JOIN tenants t ON t.id=m.tenant_id
JOIN projects p ON (p.tenant_id,p.id)=(m.tenant_id,m.project_id)
LEFT JOIN phase_grants g ON (g.tenant_id,g.project_id,g.person_id,g.phase)=(m.tenant_id,m.project_id,m.person_id,p.phase)
LEFT JOIN company_subscriptions sub ON sub.tenant_id=m.tenant_id
LEFT JOIN edit_seats seat ON (seat.tenant_id,seat.person_id)=(m.tenant_id,m.person_id)
WHERE NOT m.restrict_phases OR g.phase IS NOT NULL;
