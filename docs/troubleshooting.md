# Troubleshooting

- Missing QR image. Enable login and start the plugin. An existing identity
  suppresses login. Restart after an expired scan. Keep the image private.
- Invalid identity. Stop the plugin before inspecting permissions. A corrupt
  or expired certificate stops the worker. To enroll again, secure the old
  private state outside the instance directory and start with no identity file.
  Removing local state does not revoke a cloud credential.
- Missing connection. Check global sync, text policy, the HyperOS channel,
  local UDP multicast and client isolation. Discovery requires a private or
  link-local IPv4 address. Multiple matching device IDs block first selection.
- No phone update. Check the byte limit and the ten-second echo window.
  A failed send is never replayed automatically. A local send cannot prove
  that the peer accepted or applied text.
- Keep login images, account data, addresses and clipboard content out of
  issue reports. Report only the plugin revision and failed stage.

## Sign-in and connection status

Read `status.txt` in the plugin data directory after scanning. Background
work runs outside the host notification RPC. No desktop popup is expected.
The file records the last transition, so check that the plugin is running.
It contains local stage and reason codes only, including HTTP status numbers.

- `waiting_for_scan` means the QR image is ready.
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

The authenticated cloud endpoint supplies the sole trust anchor. X.509 v1
issuers have no extensions. Both local and peer certificates still require
a two-certificate chain verified by Go. A v3 issuer without basic constraints
fails with `ca_v3_missing_constraints`. An explicit non-CA issuer is rejected.
