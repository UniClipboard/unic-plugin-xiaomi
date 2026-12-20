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
