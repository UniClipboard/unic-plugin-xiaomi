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
