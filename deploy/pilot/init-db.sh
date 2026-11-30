#!/bin/sh
set -eu
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<'SQL'
\getenv app_password INFRALINK_DATABASE_PASSWORD
CREATE ROLE infralink_app LOGIN PASSWORD :'app_password';
ALTER DATABASE infralink OWNER TO infralink_app;
SQL
