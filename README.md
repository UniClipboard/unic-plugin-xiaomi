# Xiaomi HyperOS for UniClipboard

Experimental external Go sync backend for one same-account phone. It uses
the built-in HyperOS interconnect service and the China-region Xiaomi account
endpoints. The desktop binary runs without CGO, Rust or an official desktop client.
This independent project has no affiliation with Xiaomi.

Live checks used a Xiaomi 14 and macOS with the standalone UniClipboard
daemon. Other firmware and platforms may behave differently. Run the
[isolated check](docs/local-integration.md) first.

## Setup for an authorized device

1. Use a UniClipboard host with external channels, default channel registration,
   channel resolution and MIME authorization. Build from a reviewed revision
   with Go 1.27.4 or later.

   ```sh
   unic plugin install https://github.com/UniClipboard/unic-plugin-xiaomi --ref REVISION --build
   ```

2. Enable interconnect on one phone. Use the same trusted IPv4 LAN. Only one
   matching phone should advertise during the first connection.
3. Save `{"values":{"login":true}}` as SETTINGS.json. The default is false.

   ```sh
   unic plugin settings save unic.xiaomi SETTINGS.json
   unic plugin enable unic.xiaomi
   ```

4. Restart the service if needed. Open `plugin-data/unic.xiaomi/login.png`
   under the service data directory. Keep the image private. Scan it with
   Xiaomi's account scanner and approve the sign-in on the phone. The plugin
   removes the image after polling. It stores the new private key, certificates,
   account ID, computer identity and authenticated phone ID in `identity.json`.
   Protect that file as a credential. The plugin keeps sign-in tokens in memory.
   Check `status.txt` beside the image for the last [sign-in or connection stage](docs/troubleshooting.md#sign-in-and-connection-status).
5. Keep the configuration unchanged. A valid identity is restored automatically.
   A configuration change revokes the host's previous channel authorization.
   Disable the HyperOS channel to stop transfers.

For a phone image, choose **Copy to clipboard** in Gallery or **Copy image**
in the browser. Paste on the desktop in an editor that accepts images.
The plugin forwards one JPEG or PNG exactly as received from the phone,
including any embedded metadata. Limits are 16 MiB and 24 megapixels.
JPEG requires a host that accepts original JPEGs from external channels.
Older hosts may reject the transfer.

To send an image, enable image sync for HyperOS, copy a JPEG or PNG on the
desktop, then paste into a phone app that accepts images within two minutes.
Keep the desktop connected and avoid copying another item before pasting.
The plugin sends the bytes supplied by the host. For tools such as PixPin
that copy a file, a compatible host can present one image file as PNG via
the manifest's `image_files_as_images` setting. The plugin never opens paths.
The host may reject an image below 16 MiB if the whole RPC exceeds its limit.

For images, the host's sent state records local acceptance of the announcement.
Check `status.txt` for `connected image_confirmed` to verify stream receipt.
Check the pasted image in the target app separately.

Both directions support nonempty UTF-8 plain text up to **3072 bytes**. Larger text
is rejected intact. The host controls sensitive content and routing. Incoming
text goes only to the host. A sent status means local KCP acceptance. The
plugin cannot confirm that the phone applied the text.

## Implementation and licensing

- [Design and failure inventory](docs/architecture.md)
- [Troubleshooting](docs/troubleshooting.md)
- The Go SDK is pinned to [UniClipboard b8687fb1](https://github.com/UniClipboard/UniClipboard/tree/b8687fb1eab0776e48f1a785dcf2441f939b6c94).
  [SyncClipboard db96153a](https://github.com/UniClipboard/unic-plugin-syncclipboard/tree/db96153a9005b06cbf38d6900366a1733c58faed)
  served as a host integration reference.
- The protocol implementation adapts the MIT-licensed identity, discovery,
  transport, daemon, protocol and clipboard work in
  [mi-connect-lite 66a2f3b5](https://github.com/CakeAL/mi-connect-lite/tree/66a2f3b5d3b4b157a895c1a0ede3b1384319307b).
  See [its license](LICENSE.mi-connect-lite) and [this project's license](LICENSE).
