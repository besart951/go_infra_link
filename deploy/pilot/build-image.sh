#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
revision=$(git rev-parse HEAD)
builddir=$(mktemp -d)
trap 'rm -rf -- "$builddir"' EXIT
context="$builddir/image"
mkdir "$builddir/source" "$context"
git archive "$revision" | tar -x -C "$builddir/source"
cd "$builddir/source"
pnpm install --frozen-lockfile
pnpm --filter @infralink/web build
for item in 'api .' 'worker ./cmd/worker' 'hash-password ./cmd/fixture-password'; do
  read -r name package <<< "$item"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go -C backend build -trimpath -o "$context/$name" "$package"
done
cp -R web/build "$context/web"
cp deploy/pilot/{Dockerfile,nginx.conf} "$context/"
docker build --platform linux/amd64 --build-arg "REVISION=$revision" -t "infralink-pilot:$revision" "$context"
