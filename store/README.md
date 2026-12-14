# Store listings of the browser extension

What the Chrome Web Store and Mozilla Add-ons (AMO) ask for, ready to paste. The extension is the zip attached to each release (`anchor-extension-<version>.zip`); upload that one, so the store version matches a release. `images/` holds the screenshots and the promo tile, taken by `shoot.js` (see its header to retake them).

## Texts

**Name:** Anchor Bookmarks

**Summary** (Chrome: 132 characters at most; AMO: 250):

> Save the page you're on to your self-hosted Anchor bookmark manager, with tags, notes, favourites and spaces.

**Description:**

> Anchor Bookmarks is the browser extension for Anchor, a bookmark manager you host yourself (https://github.com/marcelhoffs/anchor). It needs an Anchor server: yours, or your family's or team's.
>
> • Save the page you're on with one click: title, tags, notes, favourite and the space it goes in. A tag that doesn't exist yet is created for you.
> • On a page you've already saved, change the bookmark, mark it as a favourite, archive it or delete it.
> • A green check mark on the toolbar button shows that the page you're on is already saved.
> • Right-click a page or a link to save it straight away.
> • Alt+Shift+A opens the extension.
> • In English, Dutch, Spanish and French.
>
> Connect it with your Anchor address and an API token (Settings → API tokens in Anchor). The extension talks only to that server: no tracking, no analytics, and nothing goes to the developer. To show the check mark, it asks your server about the address of each page you open.
>
> Anchor is free software under the AGPL-3.0.

**Category:** Chrome: *Productivity › Tools* (or *Workflow & Planning*). AMO: *Bookmarks*.

**Links:**
- Homepage: https://github.com/marcelhoffs/anchor
- Support: https://github.com/marcelhoffs/anchor/issues
- Privacy policy: https://github.com/marcelhoffs/anchor/blob/main/docs/extension-privacy.md
- License (AMO): GNU Affero General Public License v3.0

**Images:** `images/1-save.png`, `images/2-saved.png`, `images/3-settings.png` (1280×800); Chrome's small promo tile `images/promo-440x280.png`; the store icon is `extension/icons/icon-128.png`.

## Chrome Web Store: privacy practices

**Single purpose:**

> Save web pages as bookmarks to the user's own self-hosted Anchor server, and show whether the current page is already saved there.

**Permission justifications:**
- *activeTab:* reads the address and title of the current tab when the user clicks the toolbar button, to save it.
- *contextMenus:* adds "Save page to Anchor" and "Save link to Anchor" to the right-click menu.
- *storage:* keeps the user's Anchor server address, API token and last-used space, locally.
- *tabs:* reads the address of each page the user opens, to ask the user's own Anchor server whether it's saved and show a check mark on the toolbar button.
- *Host permissions:* only optional ones; the extension asks for access to the one Anchor server the user enters, to call its API. It requests no access to the sites the user visits.

**Remote code:** No, the extension runs no remote code.

**Data usage:** tick *Web history* (the addresses of pages, sent to the user's own server) and *Authentication information* (the API token the user enters, sent only to their own server). Tick the three statements: not sold to third parties, not used for purposes unrelated to the single purpose, not used for creditworthiness or lending.

## Mozilla Add-ons

- Choose **On this site** (listed).
- **Source code:** not needed. The extension is plain JavaScript, not minified or bundled; answer *No* to "Do you need to submit source code?".
- **Data collection:** declared in the manifest (`browsingActivity`); Firefox shows it at install.
- The add-on ID is `anchor@marcelhoffs.github.io`. It can't change once published.

## Notes for reviewers

Both stores' reviewers need an Anchor server to try the extension. Paste this, filled in:

> The extension is a client for Anchor, a self-hosted bookmark manager (https://github.com/marcelhoffs/anchor). To test it: open the extension's settings (they open on install), enter the address <ADDRESS> and the API token <TOKEN>, and choose Connect. Then click the toolbar button on any web page to save it, or right-click a page or link and choose "Save page to Anchor". A test account's bookmarks are at <ADDRESS> (user <USER>, password <PASSWORD>).
>
> Anchor can also run locally with Docker: `docker run -p 8080:8080 -e ANCHOR_BASE_URL=http://localhost:8080 -e ANCHOR_SECRET_KEY=$(openssl rand -base64 32) ghcr.io/marcelhoffs/anchor`, then create an account at http://localhost:8080 and a token under Settings → API tokens.

Make the reviewers' account a separate one with only demo bookmarks, and a token you revoke once the review is done.
