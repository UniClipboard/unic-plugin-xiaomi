#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off

go vet ./...
python3 - <<'PY'
import hashlib, pathlib, tomllib
spec = tomllib.loads(pathlib.Path('spec.toml').read_text())
assert spec['management'] == [{'id': 'login', 'label': 'Xiaomi QR sign-in'}]
assert spec['settings_sha256'] == hashlib.sha256(pathlib.Path('settings.schema.json').read_bytes()).hexdigest()
assert spec['capabilities'] == ['sync_backend', 'original_receive:image/jpeg', 'original_send:image/jpeg'] and spec['external_channels']
assert spec["image_files_as_images"] is True
assert spec['default_channel'] == 'HyperOS' and spec['transport_kind'] == 'object_store'
PY
scratch=$(mktemp -d)
trap 'rm -f "$scratch/schema" "$scratch/plugin" && rmdir "$scratch"' EXIT
go run ./cmd/schema "$scratch/schema"
cmp settings.schema.json "$scratch/schema"
CGO_ENABLED=0 go build -mod=readonly -o "$scratch/plugin" ./cmd/unic-plugin-xiaomi
go test -race ./... -count=1 -v
