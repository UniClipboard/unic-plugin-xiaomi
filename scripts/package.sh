#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

directory="${1:-.cache/package}"
mkdir -p "$directory"
directory=$(cd "$directory" && pwd)

version=$(sed -n 's/^version = "\([^"]*\)"$/\1/p' spec.toml | head -n 1)
package_path=$(sed -n 's/^package = "\([^"]*\)"$/\1/p' spec.toml | head -n 1)
binary_name=$(basename "$package_path")

test -n "$version"
test -n "$package_path"
test -n "$binary_name"

export GOWORK=off CGO_ENABLED=0

for os in darwin linux windows; do
    for arch in amd64 arm64; do
        executable="$binary_name"
        if [ "$os" = windows ]; then
            executable="$executable.exe"
        fi
        GOOS="$os" GOARCH="$arch" go build -trimpath -buildvcs=false -o "$directory/$executable" "$package_path"
        python3 - "$directory" "$version" "$os" "$arch" "$executable" "$binary_name" <<'PY'
import gzip
import hashlib
import io
import pathlib
import sys
import tarfile

directory, version, goos, goarch, executable, binary_name = sys.argv[1:]
directory = pathlib.Path(directory)
binary = (directory / executable).read_bytes()
asset = f"{binary_name}_{goos}_{goarch}.tar.gz"
path = directory / asset
with path.open("wb") as output:
    with gzip.GzipFile(filename="", fileobj=output, mode="wb", mtime=0) as compressed:
        with tarfile.open(fileobj=compressed, mode="w", format=tarfile.USTAR_FORMAT) as archive:
            entry = tarfile.TarInfo(executable)
            entry.size = len(binary)
            entry.mode = 0o755
            archive.addfile(entry, io.BytesIO(binary))
            for name in ("LICENSE", "LICENSE.mi-connect-lite"):
                data = pathlib.Path(name).read_bytes()
                entry = tarfile.TarInfo(name)
                entry.size = len(data)
                entry.mode = 0o644
                archive.addfile(entry, io.BytesIO(data))
digest = hashlib.sha256(path.read_bytes()).hexdigest()
print(f'''
[[artifacts]]
goos = "{goos}"
goarch = "{goarch}"
release = "v{version}"
asset = "{asset}"
executable = "{executable}"
sha256 = "{digest}"''')
(directory / executable).unlink()
PY
    done
done
