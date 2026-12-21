# Xiaomi HyperOS for UniClipboard

**Plugin 0.1.30 and later require UniClipboard 2.7.0 or later.**

This backend syncs only short text and PNG or JPEG images with one same-account
HyperOS phone. It does not transfer files or folders. You can turn off file
and folder sync for this instance in Desktop. An eligible single image file
can still sync as an image under the image policy.

This experimental external Go backend uses
the built-in HyperOS interconnect service and the China-region Xiaomi account
endpoints. The desktop binary runs without CGO, Rust or an official desktop client.
This independent project has no affiliation with Xiaomi.

Live checks used a Xiaomi 14 and macOS with the standalone UniClipboard
daemon. Other firmware and platforms may behave differently. Run the
[isolated check](docs/local-integration.md) first.

## Setup for an authorized device

1. Upgrade both UniClipboard Desktop and the service to 2.7.0 or later
   before installing the plugin. On earlier hosts, keep plugin 0.1.29
   (revision `f221a4b82`). The installer does not enforce the minimum version.
   Install the community plugin by `mkdir700` from the UniClipboard marketplace.
   To build from source with Go 1.27.4 or later, check the `unic.xiaomi` entry
   in the [marketplace registry](https://github.com/UniClipboard/unic-plugins/blob/main/registry.json).
   Verify the repository below and replace `REVISION` with the full commit
   from the entry's `ref` field.

   ```sh
   unic plugin install https://github.com/mkdir700/unic-plugin-xiaomi --ref REVISION --build
   ```

2. Enable interconnect on one phone. Use the same trusted IPv4 LAN. Only one
   matching phone should advertise during the first connection.
3. In Desktop, open **Plugins → Xiaomi HyperOS**.
   Enable the plugin and restart the service if requested. Check that the
   HyperOS channel is enabled. An existing valid identity connects automatically.
4. Select **小米手机扫码登录** for first sign-in. If you have a saved identity,
   select **重新扫码登录** to replace it. Uninstalling preserves the identity.
   Older Desktop builds may show both buttons. Only the applicable one works.
   Keep the code private. Scan as soon as the code appears.
   Approve in Xiaomi Account on the phone. If Desktop shows **Continue**,
   select it after approval to finish signing in. Keep the dialog open until
   Desktop reports the result.
   Use **Refresh** to replace the challenge or **Close** to cancel. Each attempt
   lasts up to two minutes. After failure or expiry, start sign-in again.
   The existing connection can keep syncing while you scan. The plugin checks
   channel access, cancellation and expiry before it starts saving. If a check
   or the save fails, you keep the previous identity. Once saving starts,
   closing the dialog, a timeout or a channel change cannot undo the save.
   A successful replacement starts a new phone connection. Never copy or
   capture a real code.
5. Completion means the plugin verified and saved the identity. Discovery
   starts automatically. Check [connection status](docs/troubleshooting.md#sign-in-and-connection-status)
   separately. Protect `plugin-data/unic.xiaomi/identity.json` as a credential.
   It contains a private key, certificates, account ID, computer identity and,
   after pairing, the authenticated phone ID. Sign-in tokens stay in memory.
   Changing settings can revoke channel authorization.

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
- The Go SDK is pinned to [UniClipboard 1f2670cbe](https://github.com/UniClipboard/UniClipboard/tree/1f2670cbe7c56ceefe96b08a047a15809959628a).
  [SyncClipboard db96153a](https://github.com/UniClipboard/unic-plugin-syncclipboard/tree/db96153a9005b06cbf38d6900366a1733c58faed)
  served as a host integration reference.
- The protocol implementation adapts the MIT-licensed identity, discovery,
  transport, daemon, protocol and clipboard work in
  [mi-connect-lite 66a2f3b5](https://github.com/CakeAL/mi-connect-lite/tree/66a2f3b5d3b4b157a895c1a0ede3b1384319307b).
  See [its license](LICENSE.mi-connect-lite) and [this project's license](LICENSE).
