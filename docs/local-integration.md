# Reproduce isolated acceptance

Use Go 1.27.4 or later, Python 3.11 or later and a race-enabled Go toolchain.
The release build uses CGO_ENABLED=0.

```sh
mkdir -p .artifacts
git rev-parse HEAD > .artifacts/revision
sh scripts/verify.sh > .artifacts/verification.log 2>&1
cat .artifacts/verification.log
```

The script checks vet, absence of static settings, manifest fields and the pure Go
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

## Settings sign-in

`TestSettingsLogin` extends the process suite. Engine drives the Desktop
management sequence against a real child process and a synthetic Xiaomi
transport. The test checks one-use reveal, absence of a QR file, refresh,
stale submission, rejection, a late certificate after cancellation, a failed
private write, retry and authenticated loopback connection. The start-to-reveal
measurement includes test polling and excludes Desktop rendering.

Run the following from the repository root to include real deadline expiry.
Allow about two minutes. Keep only the revision and safe test output.

```sh
mkdir -p .artifacts
git rev-parse HEAD > .artifacts/revision
XIAOMI_E2E_EXPIRY=1 go test -race -count=1 -v -run '^TestSettingsLogin$' ./e2e/process > .artifacts/settings.log 2>&1
```

For live acceptance, use an authorized test account and a dedicated profile.
Follow the Desktop setup steps. Verify refresh, close, expiry and retry before
approving. Check connection and restart with the same identity. Verify text
and image paste in each direction separately. Never record a live challenge.
