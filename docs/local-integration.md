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

`TestQRScanOrder` and `TestSettingsLogin` use Engine's management API and a
real plugin child process in a fresh profile. The synthetic account service
routes long polls through Go's HTTP transport to a loopback TLS server.
Every challenge has its own identifier. The fixture rejects a second poll
or a request for a different challenge.

- `TestQRScanOrder` checks the first display, both orders of approval and
  **Continue**, duplicate receipts, a delayed connection, a failed write,
  cancellation and restart with an uncommitted approval. The host must stay
  on the wait step during a blocked HTTP/1.1 write and while the HTTP/2
  client pauses between HEADERS and END_STREAM.
- `TestSettingsLogin` checks single-use reveal, absence of a QR file, refresh,
  stale submission, rejection, a late certificate after replacement, failed
  private storage, retry and authenticated connection.
- `TestSettingsRelogin` checks the operation after sign-in, delivery on
  the previous link during approval, cancellation, denial, a late or invalid
  certificate, disabled channel access, successful replacement and a restart
  with a pending approval. The loopback phone checks the saved certificate
  against the live session and accepts the same publication after replacement.
- `TestUnusableIdentity` checks explicit recovery and cancellation with a
  malformed file. `TestHyperOS` checks the operation after restoration.

For a quick check, run the settings cases without the long waits.

```sh
go test -race -count=1 -v -run '^(TestQRScanOrder|TestSettingsLogin|TestSettingsRelogin|TestUnusableIdentity)$' ./e2e/process
```

For a complete run, use the following commands from a clean checkout.
They add the 11-second observation without **Continue** and the real
two-minute expiry for both initial and replacement sign-in. Use a fresh
output directory for each run.

```sh
set -eu
mkdir -p .artifacts
out=$(mktemp -d .artifacts/settings.XXXXXX)
git rev-parse HEAD > "$out/revision"
go version > "$out/toolchain"
XIAOMI_E2E_EXPIRY=1 sh scripts/verify.sh > "$out/verification.log" 2>&1
cat "$out/verification.log"
```

The start-to-reveal measurement includes Engine polling and excludes Desktop
rendering. The fixture models a missing poll at scan time as a rejection.
It cannot establish the meaning of Xiaomi error 70036 or verify live service
timing. Retain only the revision, toolchain and safe test output.

For live acceptance, use an authorized test account and a dedicated profile.
Follow the Desktop setup steps. Verify refresh, close, expiry and retry before
approving. Check connection and restart with the same identity. Verify text
and image paste in each direction separately. Never record a live challenge.
