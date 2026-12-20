# HyperOS acceptance design

The host owns capture, policy, history, routing, channel enablement and target status.
One worker owns a single authenticated phone connection. Only the host can enqueue
a publication. A local KCP write cannot establish remote clipboard application.

## Failure inventory before implementation

- Missing channel, removed channel, wrong target, policy change during queueing, unavailable reverse RPC.
- Invalid configuration, expired QR, foreign redirect, rejected login, invalid certificate or corrupt local state.
- Malformed advert, account mismatch, multiple phones, changed device, spoofed hello, bad signature or proof.
- Datagram loss, reordered fragments, stale session, disconnect during write, duplicate and reflected messages.
- Unsupported MIME, invalid UTF-8, empty text, 3072-byte boundary, overflow and pull-only messages.
- Slow network, queue saturation, cancellation during startup or shutdown, restart and inadvertent credential logging.

Run an isolated Engine with a real plugin subprocess, synthetic account service,
discovery records and loopback KCP phone. Keep the private state temporary and
record only assertion names, revision, command and result. Live acceptance requires
separate consent.

## Receiving a phone image

A static clipboard topic can announce an image without the long-text bit.
Ignore the advertised filename. Check host PNG permission before opening
a separate same-account clipboard service connection to the pinned phone.
Use the returned port on that phone only. The port is a routing hint.
Each transfer requires a fresh transport key sent inside the authenticated
connection. Require authenticated records, ordered fragments, the announced
length, contiguous offsets and a complete decodable image. Bound the transfer
to 12 seconds. The shared session worker processes other events afterwards.

The host reserves original JPEG attachments for native channels. Decode the
JPEG and send a PNG representation through the external channel. Recheck
authorization at submission. Never write the remote file to the filesystem.

For a live check, create a fresh synthetic image with a known pattern. Verify
the pattern in Gallery before copying. Repeat with a different PNG in a browser.
Check the actual desktop pasteboard dimensions and decoded pixels for each.
A successful local handoff alone does not establish clipboard application.
