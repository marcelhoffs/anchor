# Anchor Bookmarks extension: privacy policy

The Anchor Bookmarks browser extension (for Chrome, Edge and Firefox) is a client for [Anchor](https://github.com/marcelhoffs/anchor), a bookmark manager you host yourself. It talks only to the Anchor server you connect it to. The extension's developer runs no server for it and receives no data from it.

## What the extension sends, and where

Everything below goes only to the Anchor server whose address you enter in the extension's settings, over the connection you choose (`https`, or plain `http` on your own network). Nothing goes to the developer or to anyone else.

- **The address of each page you open**, to ask your server whether you've already saved it, so the toolbar button can show a check mark.
- **The address and title of a page or link you save**, with the tags, notes and favourite you add, when you click Save or *Save to Anchor* in the right-click menu.
- **Your API token**, with every request, so your server knows it's you.

The extension doesn't read the content of the pages you visit, and it uses no analytics, tracking or advertising.

## What the extension keeps in the browser

In the browser's local extension storage, on this device only (never synced): your Anchor server's address, your API token, and the space you used last. **Disconnect** in the extension's settings deletes them, and removing the extension deletes them too. Revoking the token in Anchor (Settings → API tokens) stops it working at once.

## Your Anchor server

What your server does with your bookmarks is up to whoever runs it: usually you, or your family or team. Anchor itself stores the bookmarks you save, and fetches each saved page's title, description and icon; see [How Anchor works](how-it-works.md).

## Permissions

- **Access to your Anchor server's address**, asked for when you connect, to call its API.
- **Tabs**, to know the address of the page you open, for the check mark.
- **Active tab**, to read the address and title of the page when you click the toolbar button.
- **Context menus**, for *Save page to Anchor* and *Save link to Anchor*.
- **Storage**, to keep the settings above.

## Changes and contact

Changes to this policy are made in this file, and its history is public on GitHub. Questions and problems: [GitHub issues](https://github.com/marcelhoffs/anchor/issues).
