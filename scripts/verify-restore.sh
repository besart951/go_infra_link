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
SELECT count(*), md5(coalesce(string_agg(to_jsonb(p)::text, '' ORDER BY tenant_id,id),'')) FROM projects p;
SELECT count(*), md5(coalesce(string_agg(to_jsonb(e)::text, '' ORDER BY tenant_id,project_id,cursor),'')) FROM editor_changes e;
SELECT count(*), md5(coalesce(string_agg(to_jsonb(a)::text, '' ORDER BY tenant_id,project_id,entry_id),'')) FROM planning_history a;
SELECT count(*), md5(coalesce(string_agg(to_jsonb(j)::text, '' ORDER BY id),'')) FROM project_jobs j;
SELECT count(*), md5(coalesce(string_agg(to_jsonb(s)::text, '' ORDER BY tenant_id),'')) FROM company_subscriptions s;
SQL
}
original=$(fingerprint "$source_db" infralink_test)
restored=$(fingerprint "$destination" infralink_restore)
[[ "$original" == "$restored" ]] || { echo 'Restore verification failed.' >&2; exit 1; }
echo 'Fresh PostgreSQL restore verified for projects, edit history, planning history, jobs and subscriptions.'
