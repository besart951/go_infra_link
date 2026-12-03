-- Where a person works in a project. NULL means the field device list,
-- tab:<section> a project tab without live stream.
ALTER TABLE editor_presence ADD COLUMN location text
    CHECK (location ~ '^(device:[0-9a-f-]{36}|tab:(structure|templates|participants|excel|history|settings))$');

-- Personal notifications. project_id has no foreign key, so a notification
-- outlives its project; the reader checks access before linking to it.
CREATE TABLE notifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants (id),
    person_id uuid NOT NULL REFERENCES identities (id),
    project_id uuid,
    kind text NOT NULL CHECK (kind IN ('job.completed', 'job.failed', 'invitation.accepted', 'project.added')),
    subject text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    read_at timestamptz
);
CREATE INDEX notifications_person ON notifications (tenant_id, person_id, created_at DESC);

-- A person added to a project by someone else hears about it. Owners are
-- the creators of their projects and need no notice.
CREATE FUNCTION notify_project_member() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.role <> 'owner' AND current_setting('infralink.restoring', true) IS DISTINCT FROM 'on' THEN
        INSERT INTO notifications (tenant_id, person_id, project_id, kind)
        VALUES (NEW.tenant_id, NEW.person_id, NEW.project_id, 'project.added');
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER notify_project_member AFTER INSERT ON project_members FOR EACH ROW EXECUTE FUNCTION notify_project_member();

CREATE FUNCTION notify_invitation_accepted() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF current_setting('infralink.restoring', true) IS DISTINCT FROM 'on' THEN
    INSERT INTO notifications (tenant_id, person_id, project_id, kind, subject)
    VALUES (NEW.tenant_id, NEW.creator_id, NEW.project_id, 'invitation.accepted', NEW.email);
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER notify_invitation_accepted AFTER UPDATE OF accepted_by ON invitations FOR EACH ROW
    WHEN (OLD.accepted_by IS NULL AND NEW.accepted_by IS NOT NULL) EXECUTE FUNCTION notify_invitation_accepted();

DO $$
DECLARE tab text;
BEGIN
    -- catalog_history and catalog_commands (016) were not fenced yet.
    FOREACH tab IN ARRAY ARRAY['notifications', 'catalog_history', 'catalog_commands'] LOOP
        EXECUTE format('CREATE TRIGGER migration_fence BEFORE INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION check_company_writable()', tab);
    END LOOP;
END;
$$;
