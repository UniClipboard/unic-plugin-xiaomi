#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off

go vet ./...
python3 - <<'PY'
import pathlib, tomllib
spec = tomllib.loads(pathlib.Path('spec.toml').read_text())
assert spec['management'] == [
    {'id': 'login', 'label': '小米手机扫码登录'},
    {'id': 'relogin', 'label': '重新扫码登录'},
]
assert 'settings_schema' not in spec and 'settings_sha256' not in spec
assert spec['capabilities'] == ['sync_backend', 'original_receive:image/jpeg', 'original_send:image/jpeg'] and spec['external_channels']
assert spec["image_files_as_images"] is True
assert spec['default_channel'] == 'HyperOS' and spec['transport_kind'] == 'object_store'
PY
scratch=$(mktemp -d)
trap 'rm -f "$scratch/plugin" && rmdir "$scratch"' EXIT
CGO_ENABLED=0 go build -mod=readonly -o "$scratch/plugin" ./cmd/unic-plugin-xiaomi
go test -race ./... -count=1 -v
