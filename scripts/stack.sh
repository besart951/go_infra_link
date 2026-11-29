#!/usr/bin/env bash
# Local Linux/WSL stack. Binding to loopback keeps disposable preview data local.
set -euo pipefail
cd "$(dirname "$0")/.."
mode=${1:-dev}
case "$mode" in dev|smoke) ;; *) exit 2 ;; esac
api_port=${INFRALINK_API_PORT:-8780}
web_port=${INFRALINK_WEB_PORT:-5187}
oidc_port=${INFRALINK_OIDC_PORT:-5556}
if [[ "$mode" == smoke ]]; then
  read -r free_api free_web free_oidc < <(node --input-type=module <<'JS'
import net from "node:net";
const ports = [];
for (let i = 0; i < 3; i++) {
  const server = net.createServer();
  await new Promise(resolve => server.listen(0, "127.0.0.1", resolve));
  ports.push(server);
}
console.log(...ports.map(server => server.address().port));
for (const server of ports) server.close();
JS
)
  api_port=${INFRALINK_API_PORT:-$free_api}
  web_port=${INFRALINK_WEB_PORT:-$free_web}
  oidc_port=${INFRALINK_OIDC_PORT:-$free_oidc}
fi
# Test the ability to bind all ports at once. A TCP connect probe can bind
# its outgoing socket to the same ephemeral port on a busy runner.
node --input-type=module - "$api_port" "$web_port" "$oidc_port" <<'JS'
import net from "node:net";
const sockets = [];
try {
  for (const port of process.argv.slice(2).map(Number)) {
    const socket = net.createServer();
    await new Promise((resolve, reject) => {
      socket.once("error", reject);
      socket.listen(port, "127.0.0.1", resolve);
    });
    sockets.push(socket);
  }
} catch (error) {
  process.stderr.write("Local port unavailable: " + error.message + "\n");
  process.exitCode = 1;
} finally {
  for (const socket of sockets) socket.close();
}
JS

workspace=$(mktemp -d)
database=""
dex=""
api=""
worker=""
web=""
cleanup() {
  if [[ -n "$web" ]]; then kill -- "-$web" 2>/dev/null || true; fi
  if [[ -n "$worker" ]]; then kill "$worker" 2>/dev/null || true; fi
  if [[ -n "$api" ]]; then kill "$api" 2>/dev/null || true; fi
  if [[ -n "$database" ]]; then docker rm -fv "$database" >/dev/null || true; fi
  if [[ -n "$dex" ]]; then docker rm -fv "$dex" >/dev/null || true; fi
  rm -f "$workspace/api" "$workspace/worker" "$workspace/dex.yaml" "$workspace/login-password"
  rmdir "$workspace" || true
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
db_name=infralink_dev
if [[ "$mode" == smoke ]]; then db_name=infralink_test; fi
database=$(docker run --rm -d -p 127.0.0.1::5432 -e POSTGRES_PASSWORD -e "POSTGRES_DB=$db_name" postgres:18.7)
db_port=$(docker port "$database" 5432/tcp | cut -d : -f 2)
export DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$db_port/$db_name?sslmode=disable"
export INFRALINK_LISTEN="127.0.0.1:$api_port"
export INFRALINK_API_ORIGIN="http://$INFRALINK_LISTEN"
export INFRALINK_WEB_URL="http://127.0.0.1:$web_port"
export INFRALINK_DEV_PREVIEW=1
export INFRALINK_BILLING_FIXTURE=1
export INFRALINK_BILLING_FIXTURE_SEED
INFRALINK_BILLING_FIXTURE_SEED=$(openssl rand -hex 32)
source scripts/dex-fixture.sh
for ((i=0; i<60; i++)); do
  if docker exec "$database" pg_isready -h 127.0.0.1 -U postgres -d "$db_name" >/dev/null; then break; fi
  sleep 1
done
if ! docker exec "$database" pg_isready -h 127.0.0.1 -U postgres -d "$db_name" >/dev/null; then
  echo "PostgreSQL did not become ready." >&2
  exit 1
fi
if [[ "$mode" == smoke ]]; then
  INFRALINK_TEST_DATABASE_URL="$DATABASE_URL" go -C backend test -count=1 ./...
fi
go -C backend build -o "$workspace/api" .
"$workspace/api" &
api=$!
wait_http() {
  for ((i=0; i<60; i++)); do
    kill -0 "$2" || return 1
    if curl --connect-timeout 1 --max-time 2 --fail --silent --output /dev/null "$1"; then return 0; fi
    sleep 1
  done
  echo "Service did not become ready at $1" >&2
  return 1
}
wait_http "$INFRALINK_API_ORIGIN/health/ready" "$api"
go -C backend run ./cmd/demo-customer
go -C backend build -o "$workspace/worker" ./cmd/worker
"$workspace/worker" &
worker=$!
setsid pnpm --filter @infralink/web dev --host 127.0.0.1 --port "$web_port" --strictPort &
web=$!
wait_http "$INFRALINK_WEB_URL" "$web"
if [[ "$mode" == smoke ]]; then
  pnpm --filter @infralink/web test:e2e
  bash scripts/verify-restore.sh "$database"
else
  echo "InfraLink: $INFRALINK_WEB_URL"
  wait -n "$api" "$web" "$worker"
fi
