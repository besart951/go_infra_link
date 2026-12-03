# Sourced only by the disposable local stack.
export INFRALINK_PUBLIC_ORIGIN="$INFRALINK_WEB_URL"
export INFRALINK_OIDC_ISSUER="http://127.0.0.1:$oidc_port"
export INFRALINK_OIDC_CLIENT_ID=infralink-fixture
export INFRALINK_OIDC_CLIENT_SECRET
INFRALINK_OIDC_CLIENT_SECRET=$(openssl rand -hex 32)
export INFRALINK_FIXTURE_PASSWORD
INFRALINK_FIXTURE_PASSWORD=$(openssl rand -hex 12)
password_hash=$(printf '%s' "$INFRALINK_FIXTURE_PASSWORD" | go -C backend run ./cmd/fixture-password)
cat > "$workspace/dex.yaml" <<YAML
issuer: $INFRALINK_OIDC_ISSUER
storage:
  type: memory
web:
  http: 0.0.0.0:5556
oauth2:
  skipApprovalScreen: true
enablePasswordDB: true
staticClients:
  - id: $INFRALINK_OIDC_CLIENT_ID
    name: InfraLink
    secret: "$INFRALINK_OIDC_CLIENT_SECRET"
    redirectURIs:
      - "$INFRALINK_PUBLIC_ORIGIN/api/auth/callback"
staticPasswords:
YAML
for name in alice bob chris reader alice-desktop bob-desktop alice-touch bob-touch live-{owner,editor,reader,foreign}-{desktop,touch} paid-{owner,editor}-{desktop,touch} org-{owner,member}-{desktop,touch} schema-{desktop,touch} catalog-{desktop,touch} ga-{desktop,touch} structure-{desktop,touch} stammdaten-{desktop,touch} raster-{desktop,touch} vorlagen-{desktop,touch} projekte-{desktop,touch} excel-{desktop,touch} team-{desktop,touch} team-guest-{desktop,touch} tabelle-{desktop,touch} erzeugen-{desktop,touch}; do
  cat >> "$workspace/dex.yaml" <<YAML
  - email: $name@example.test
    hash: '$password_hash'
    username: $name
    userID: fixture-$name
YAML
done
dex=$(docker create -p "127.0.0.1:$oidc_port:5556" ghcr.io/dexidp/dex:v2.45.1 dex serve /tmp/infralink.yaml)
docker cp "$workspace/dex.yaml" "$dex:/tmp/infralink.yaml"
docker start "$dex" > /dev/null
ready=false
for ((i=0; i<60; i++)); do
  if curl --connect-timeout 1 --max-time 2 --fail --silent --output /dev/null "$INFRALINK_OIDC_ISSUER/.well-known/openid-configuration"; then ready=true; break; fi
  sleep 1
done
if [[ "$ready" != true ]]; then echo "Local OpenID provider did not start." >&2; exit 1; fi
if [[ "$mode" == dev ]]; then
  (umask 077; printf '%s\n' "$INFRALINK_FIXTURE_PASSWORD" > "$workspace/login-password")
  echo "Testkonto alice@example.test · lokales Passwort in $workspace/login-password"
fi
