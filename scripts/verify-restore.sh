#!/usr/bin/env bash
# Restore a disposable smoke database into a separate PostgreSQL container.
set -euo pipefail
source_db=$1
[[ $(docker exec "$source_db" printenv POSTGRES_DB) == infralink_test ]]
export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
destination=$(docker run -d --rm -e POSTGRES_PASSWORD -e POSTGRES_DB=infralink_restore postgres:18.7)
trap 'docker rm -fv "$destination" >/dev/null || true' EXIT
for ((attempt=0; attempt<60; attempt++)); do
  if docker exec "$destination" pg_isready -h 127.0.0.1 -U postgres -d infralink_restore >/dev/null; then break; fi
  sleep 1
done
docker exec "$source_db" pg_dump -U postgres -Fc infralink_test | docker exec -i "$destination" pg_restore --exit-on-error --no-owner -U postgres -d infralink_restore
fingerprint() {
  docker exec -i "$1" psql -XAtq -v ON_ERROR_STOP=1 -U postgres -d "$2" <<'SQL'
SELECT format(
  'SELECT %L, count(*), md5(coalesce(string_agg(to_jsonb(r)::text, %L ORDER BY to_jsonb(r)::text COLLATE "C"), %L)) FROM %I AS r',
  relation, '', '', relation)
FROM unnest(ARRAY[
  'projects','memberships','project_members','phase_grants','org_teams','org_team_members','org_phases','org_roles',
  'org_role_rights','project_role_scopes','project_role_assignments','organization_audit','facility_nodes','facility_links',
  'device_assignments','device_project_overrides','planning_catalog','editor_rows','editor_changes','project_streams',
  'editor_batch_receipts','editor_invalidations','planning_history','project_templates','template_versions','template_origins',
  'project_jobs','copied_devices','company_subscriptions'
]) AS relation ORDER BY relation
\gexec
SQL
}
original=$(fingerprint "$source_db" infralink_test)
restored=$(fingerprint "$destination" infralink_restore)
[[ "$original" == "$restored" ]] || { echo 'Restore verification failed.' >&2; exit 1; }
echo 'Fresh PostgreSQL restore verified for memberships, roles, assets, catalogues, BACnet values, template versions, journals, jobs and subscriptions.'
