# Troubleshooting

- Missing sign-in button. Check that Desktop and the service both run
  UniClipboard 2.7.0 or later. Enable the plugin and
  apply any pending restart.
- Signed in before uninstalling. UniClipboard keeps the identity. Starting
  with plugin 0.1.32, choose **重新扫码登录** to replace it. For a new profile,
  choose **小米手机扫码登录**. Desktop builds that list all declared operations
  may show both. The plugin accepts only the action for the current state.
  For a failed or expired attempt, open sign-in again. Keep the code private.
- Scan rejected before **Continue**. The released v0.1.30 plugin waits for
  **Continue** to start polling. In a build from this revision, a slow connection
  can delay the code. Scan the current code, approve on the phone and select
  **Continue** if shown. If the attempt fails, refresh and scan the new code.
  A report of 70036 alone cannot identify the cause.
- Invalid identity. A corrupt or expired certificate prevents a connection.
  Choose **重新扫码登录** to recover. The plugin leaves the existing file in
  place until the new identity passes verification and the save succeeds.
  Check directory permissions if the save fails. Replacing local state does
  not revoke a cloud credential.
- Missing connection. Check global sync, text policy, the HyperOS channel,
  local UDP multicast and client isolation. Discovery requires a private or
  link-local IPv4 address. Multiple matching device IDs block first selection.
- No phone update. Check the byte limit and the ten-second echo window.
  A failed send is never replayed automatically. A local send cannot prove
  that the peer accepted or applied text.
- Keep login images, account data, addresses and clipboard content out of
  issue reports. Report only the plugin revision and failed stage.

## Sign-in and connection status

Read `status.txt` in the plugin data directory after scanning. Desktop
reports enrollment completion separately from the Mesh connection.
The file records the last transition, so check that the plugin is running.
During re-enrollment it follows the existing connection. Use the dialog for
the pending sign-in result.
It contains local stage and reason codes only, including HTTP status numbers.

- `signed_out` means the plugin is waiting for a settings action.
- `waiting_for_scan` covers connection setup and the pending long poll.
  Wait for the dialog to display the code.
- `qr_confirm` covers the phone response. If you approved on the phone and
  Desktop still shows **Continue**, select it to finish signing in.
- `failed channel unavailable` means the host did not authorize the channel.
- `failed <stage> <reason>` identifies the last failure. A phone approval
  still requires service login, token exchange, certificate issuance,
  identity verification and local storage. Record the status before restart.
- `waiting_for_channel` means identity setup finished. Check channel access.
- `discovering` and `mesh_handshake` precede a connection.
- `connected` means an authenticated Mesh session opened. It does not
  confirm clipboard delivery.

During identity verification, `ca_encoding` means the certificate envelope
or base64 was malformed. `ca_x509` indicates an X.509 parsing error.
`ca_constraints` means the certificate does not qualify as a CA.
Do not disable certificate verification to work around these failures.

Only the authenticated cloud endpoint supplies the issuer. Standard CA
and X.509 v1 profiles require a two-certificate chain verified by Go.
For a Lyra v3 Cert2 with absent basic constraints, the plugin uses its
public key directly to verify each device certificate signature. It checks
validity, issuer binding and key usage. Explicit non-CA constraints remain
a hard failure. An `issuer_signature` failure means the cloud signing key
could not authenticate the device certificate.

The [reference enrollment](https://github.com/CakeAL/mi-connect-lite/blob/66a2f3b5d3b4b157a895c1a0ede3b1384319307b/crates/mc-identity/src/cloud_cert.rs#L615-L618)
decodes both PEM blocks. Its [account handshake](https://github.com/CakeAL/mi-connect-lite/blob/66a2f3b5d3b4b157a895c1a0ede3b1384319307b/crates/mc-identity/src/account_pair.rs#L432-L449)
checks the account hash and the ECDSA proof over both ephemeral keys.
The plugin retains both checks in addition to verifying the issuer signature.

During discovery, the last completed scan may report a reason after
`discovering`. `no_records` means the resolver returned no service entries.
`no_ipv4` and `no_app_data` indicate incomplete or unusable records.
`account_mismatch` means the advertised two-byte account hint differs
from the local hint. It does not establish which account owns a device.
`peer_mismatch` indicates a different phone from the previously paired one.
The plugin continues scanning without exposing addresses or device IDs.

The resolver suppresses multicast write errors. A separate Lyra PTR query
checks the default route. If discovery returns no records, `query_denied`
indicates a denied send and `query_unreachable` indicates an unreachable
network or host. Check the application's Local Network permission on macOS.

On macOS, if desktop-managed discovery reports `query_unreachable` despite
Local Network permission, quit the app and start the bundled service with
`/Applications/UniClipboard.app/Contents/MacOS/unic daemon start`.
Reopen the desktop app. It can reuse the standalone service. That service
continues after the app quits. To restore desktop management, quit the app,
run the bundled `unic daemon stop` and reopen the app.

A `failed mesh_handshake` reason identifies the failed handshake step.
Discovery succeeded, but clipboard delivery still requires a live session.

After connection, the status file shows the last handoff in the current session.
`connected sent_locally` means that the plugin wrote the encrypted message to
the local transport. It cannot confirm a paste on the phone.
`connected received` means that the host accepted an incoming text event.
`connected receive_error` means that the host returned an error.

To check both directions, use two distinct, non-sensitive text markers.
Copy the first on the phone, then paste into an empty local editor on the Mac.
Copy the second on the Mac, then paste into an empty field on the phone.
Compare each paste with the original on the sending device. Use fresh markers
for every run to exclude stale clipboard contents and duplicate suppression.

## Desktop image paste

- `connected image_announced` means the local transport accepted the notice.
  Paste in a phone app that accepts images while the desktop stays online.
- `connected image_pair` and `connected image_port` identify authentication
  and data channel setup. A failure suffix indicates the last failed step.
- `connected image_confirmed` means the phone acknowledged the stream.
  Check that the destination app actually inserted the picture.
- If a screenshot appears as a file, use a host with image file projection
  and enable image sync for the HyperOS channel. Copy a fresh image.
