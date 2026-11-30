#!/usr/bin/env bash
# Run on the pilot host once, from the directory containing the Compose file.
set -euo pipefail
umask 077
image=${1:?Pass the locally loaded pilot image reference}
exec 9>.init.lock
flock -x 9
if [[ -e private ]]; then
  echo 'The private directory already exists.' >&2
  exit 1
fi
stage=$(mktemp -d .private.XXXXXXXX)
trap 'rm -rf -- "$stage"' EXIT
database_password=$(openssl rand -hex 32)
client_secret=$(openssl rand -hex 32)
printf 'POSTGRES_USER=postgres\nPOSTGRES_DB=infralink\nPOSTGRES_PASSWORD=%s\nINFRALINK_DATABASE_PASSWORD=%s\n' \
  "$(openssl rand -hex 32)" "$database_password" > "$stage/database.env"
printf 'DATABASE_URL=postgres://infralink_app:%s@database:5432/infralink?sslmode=disable&pool_max_conns=6\n' \
  "$database_password" > "$stage/app.env"
printf 'INFRALINK_OIDC_CLIENT_SECRET=%s\n' "$client_secret" > "$stage/oidc.env"
cat > "$stage/dex.yaml" <<YAML
issuer: http://127.0.0.1:19870/oidc
storage:
  type: sqlite3
  config:
    file: /var/dex/pilot.db
web:
  http: 0.0.0.0:5556
oauth2:
  skipApprovalScreen: true
enablePasswordDB: true
staticClients:
  - id: infralink-pilot
    name: InfraLink
    secret: "$client_secret"
    redirectURIs: ["http://127.0.0.1:19870/api/auth/callback"]
staticPasswords:
YAML
for user in pilot planung; do
  password=$(openssl rand -hex 20)
  hash=$(printf %s "$password" | docker run --rm -i --network none --read-only --cap-drop ALL \
    --user 65532:65532 --entrypoint /opt/infralink/hash-password "$image")
  printf '%s\n' "$password" > "$stage/$user.password"
  cat >> "$stage/dex.yaml" <<YAML
  - email: $user@example.test
    username: $user
    userID: infralink-pilot-$user
    hash: '$hash'
YAML
done
chown 0:1001 "$stage/dex.yaml"
chmod 0440 "$stage/dex.yaml"
mv -T "$stage" private
