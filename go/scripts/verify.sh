#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off

echo "==> go vet"
go vet ./...

echo "==> go test -race (unit + schema/manifest parity + real subprocess RPC E2E)"
go test -race ./... -count=1 -v
