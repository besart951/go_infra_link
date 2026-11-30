-- Reconcile restored drafts against the canonical row across all linked projects.
CREATE INDEX editor_changes_row_revisions ON editor_changes (tenant_id, row_id, expected_revision);
