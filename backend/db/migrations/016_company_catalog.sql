-- Catalogue entries belong to the company. Their history and idempotent
-- commands no longer depend on the project a change was made from.
CREATE TABLE catalog_history (
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    actor_id uuid NOT NULL REFERENCES identities(id),
    entity_id uuid NOT NULL,
    operation text NOT NULL,
    revision bigint NOT NULL,
    before_state jsonb,
    after_state jsonb,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (tenant_id, id)
);
CREATE INDEX catalog_history_entity ON catalog_history (tenant_id, entity_id, occurred_at DESC);

INSERT INTO catalog_history (tenant_id, actor_id, entity_id, operation, revision, before_state, after_state, occurred_at)
SELECT tenant_id, actor_id, entity_id, operation, revision, before_state, after_state, occurred_at
FROM planning_history WHERE kind = 'catalog';
DELETE FROM planning_history WHERE kind = 'catalog';

CREATE TABLE catalog_commands (
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    actor_id uuid NOT NULL REFERENCES identities(id),
    operation_id text NOT NULL,
    command jsonb NOT NULL,
    result jsonb NOT NULL,
    PRIMARY KEY (tenant_id, actor_id, operation_id)
);
