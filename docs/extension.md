# Browser extension

The Anchor extension (Anchor Bookmarks in the browser stores) saves the page you're on with one click, in Chrome, Edge and Firefox. It talks to your own Anchor server through the [REST API](api.md) with an API token, and nothing else: no tracking, and no data goes anywhere but your server.

- **The toolbar button** opens a small window to save the page with its title, tags, notes and favourite, in the space of your choice. On a page you've already saved, it says so, and you can change the bookmark, archive it or delete it. A tag the space doesn't have yet is created when you save.
- **A green check mark** on the toolbar button shows that the page you're on is already saved, in the space you used last.
- **Right-click** a page or a link and choose *Save page to Anchor* or *Save link to Anchor* to save it straight away, in the space you used last. A green check mark on the toolbar button says it worked.
- **Alt+Shift+A** opens the window, unless the browser or another extension already uses that combination. Change it under the browser's extension shortcuts (`chrome://extensions/shortcuts`, `edge://extensions/shortcuts`, or *Manage Extension Shortcuts* in Firefox's add-ons manager).

To show the check mark, the extension asks your Anchor server about the address of each page you open, so the browser asks for permission to see your tabs ("read your browsing history"). The addresses go to your server only, and the extension never reads the pages themselves: Anchor fetches the description and icon of a saved page itself, as it does for bookmarks saved any other way.

The extension speaks English, Dutch, Spanish and French, following the browser's language.

See the extension's [privacy policy](extension-privacy.md).

## Installing

The extension isn't in the browser stores yet. Each [release](https://github.com/marcelhoffs/anchor/releases) has it as `anchor-extension-<version>.zip`; one file serves all three browsers.

**Chrome and Edge.** Unzip the file into a folder you keep: the browser loads the extension from there. Open `chrome://extensions` (or `edge://extensions`), turn on *Developer mode*, choose *Load unpacked* and pick the folder. To update, replace the folder's contents with the new release and click the extension's reload button.

**Firefox.** Firefox only keeps extensions signed by Mozilla. Until the extension is signed, there are two ways:

- *For a try:* open `about:debugging#/runtime/this-firefox`, choose *Load Temporary Add-on* and pick the zip. It stays until Firefox restarts.
- *To keep it:* Firefox Developer Edition, Nightly and ESR can install unsigned extensions. Set `xpinstall.signatures.required` to `false` in `about:config`, rename the zip to `.xpi`, then open the add-ons manager, choose *Install Add-on From File* in the gear menu and pick it.

The extension needs Chrome or Edge 123, or Firefox 140, or later.

## Connecting

The settings page opens when the extension is installed, and later from the gear in its window or the browser's extension settings.

1. In Anchor, create a token under **Settings → API tokens**, with *Read & write* access. Name it after the browser, so you know which one to revoke.
2. Enter your Anchor address, such as `https://anchor.example.com`, and the token, then choose **Connect**.
3. The browser asks to let the extension reach that address. That's the only site it gets access to.

The extension checks the token and says whose it is. The token is kept in this browser only, never synced. **Disconnect** removes it, and the access to the server; revoking the token in Anchor stops it working everywhere.

An address with plain `http` works, which suits a server at home, but the token then crosses the network unencrypted: use `https` for anything reachable from the internet.

## Building from source

The extension is plain JavaScript in [`extension/`](../extension), with no build step. To try a change, load that folder as above (*Load unpacked*, or *Load Temporary Add-on* with its `manifest.json`). `scripts/extension.sh <version>` packs it as `build/anchor-extension-<version>.zip` with that version in the manifest; a release does this itself.
