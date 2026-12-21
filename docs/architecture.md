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
Ignore the advertised filename. Check permission for the advertised MIME type before opening
a separate same-account clipboard service connection to the pinned phone.
Use the returned port on that phone only. The port is a routing hint.
Each transfer requires a fresh transport key sent inside the authenticated
connection. Require authenticated records, ordered fragments, the announced
length, contiguous offsets and a complete decodable image. Bound the transfer
to 12 seconds. The shared session worker processes other events afterwards.

Decode only to validate the image. Check the detected MIME type against
the announcement and recheck authorization for that exact type before
submission. Pass the original bytes and MIME type to the host. A rejected
image stays rejected. Never write the remote file to the filesystem.

For a live check, create a fresh synthetic image with a known pattern. Verify
the pattern in Gallery before copying. Repeat with a different PNG in a browser.
Compare the original bytes at host ingress, then check the desktop pasteboard.
A successful local handoff alone does not establish clipboard application.

## Publishing a desktop image

The host selects the target and representation. Accept one validated PNG
or JPEG, keep its original bytes in memory and announce its MIME code and a
synthetic name on topic 2. Do not expose the local path or file name. Keep
only the current image for up to two minutes within the paired session.

When HyperOS opens the clipboard service, authenticate the initiator again
with AccountPair and verify its pinned identity. Negotiate a separate KCP
socket for the authenticated phone IP. Require the channel key from the
encrypted service request. Only serve item zero for the current sequence.
Answer file metadata requests, wait for stream acceptance, send bounded
chunks and an empty end marker, and check the completion event. An accepted
announcement, a completed stream and a visible paste are distinct outcomes.

For an unrecognized cached-session handshake, reply once with Lyra status
203 on the same transaction and wait for a fresh AccountPair exchange.
Keep the original deadline. Reject a repeated probe, a key-only exchange
or a certificate for any phone other than the pinned peer. The retry does
not change the local sign-in state or authorize a clipboard read.

## Settings enrollment

The plugin pins UniClipboard at `1f2670cbe7c56ceefe96b08a047a15809959628a`.
The manifest and SDK declare `login` and `relogin` on each instance. Startup
checks local state before answering the first management request. Only a
missing identity enables `login`. A saved or invalid identity enables only
`relogin`. The host retains private data on uninstall.
Engine owns request deduplication, single-use reveal, revision checks and expiry.
The signed-out worker makes no account requests until a login starts.

Each attempt has one two-minute deadline. The worker sends the long poll
from the same Xiaomi response as the QR link. The host sees a wait step
until that request has been written successfully. A successful local write
cannot prove when the remote service registered the poll.

For a bodyless HTTP/1.1 GET, Go can invoke `WroteRequest` before flushing
the transport buffer. An empty identity stream makes the transport flush
the headers before reporting success. The GET carries no data or chunk
framing. Only the poll has this trace. The first successful callback can
publish its own challenge once while the attempt is current.

Phone approval and the host's display acknowledgement can arrive in either
order. The plugin keeps an early approval in memory. It waits for both before
exchanging credentials, requesting certificates or saving an identity.
**Continue** only acknowledges the display. The plugin verifies the identity
and checks channel access before committing it.

A single enrollment worker serves both operations. The existing Mesh session
continues to sync while a replacement awaits approval. It owns `status.txt`
during that time. The dialog reports progress for the pending sign-in.

Once the candidate passes verification and channel authorization, the worker
stops and joins the old session so a late peer pin cannot overwrite the new
identity. The worker asks the host for channel access again. Under the lock
shared with cancellation and refresh, it checks the response, attempt
ownership and deadline before starting the atomic save. A failed check or
save restarts the previous session.

The host grants access at the time of its response. Later policy changes
affect sync independently of the local save. Once the worker admits the
save, expiry and cancellation cannot abort it. On restart the plugin loads
the last committed identity. Closing the dialog cannot undo a completed
remote action.

Submissions retain their original session through payload reads. A session
change fails pending work and discards its image offer. A successful identity
change clears the echo history before connecting to the next phone.
