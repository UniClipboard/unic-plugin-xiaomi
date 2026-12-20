# Reproduce isolated acceptance

Use Go 1.27.4 or later, Python 3.11 or later and a race-enabled Go toolchain.
The release build uses CGO_ENABLED=0.

```sh
mkdir -p .artifacts
git rev-parse HEAD > .artifacts/revision
sh scripts/verify.sh > .artifacts/verification.log 2>&1
cat .artifacts/verification.log
```

The script checks vet, settings generation, manifest fields and the pure Go
build. TestHyperOS runs Engine in a temporary profile with a self-executing
plugin subprocess. The test substitutes a synthetic HTTP transport and a
synthetic AppData record. It runs real KCP over loopback with ephemeral
certificates and checks the inbound record in Engine history.

The phone first presents a valid certificate for another account. The
next connection must complete mutual authentication. The test exercises
a fragmented 3072-byte transfer, overflow, invalid UTF-8, duplicates,
reflection, disconnect, reauthentication, process restart and channel disablement.
The simulator shares wire helpers with the client. It cannot certify real
firmware compatibility. No OS clipboard adapter or multicast discovery runs.
