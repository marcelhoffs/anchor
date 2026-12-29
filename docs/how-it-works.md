# How Anchor works

This page explains what Anchor does behind its pages: how it stores bookmarks, searches them, fetches page details, imports and exports, and keeps accounts safe. For running it, see [Deployment](deployment.md); for the API, see [REST API](api.md).

- [Overview](#overview)
- [Spaces](#spaces)
- [Bookmarks](#bookmarks)
- [Tags](#tags)
- [Search](#search)
- [Saved searches and sharing](#saved-searches-and-sharing)
- [Page details and icons](#page-details-and-icons)
- [Import and export](#import-and-export)
- [Accounts and sign-in](#accounts-and-sign-in)
- [Installing as an app](#installing-as-an-app)
- [Languages](#languages)
- [Security measures](#security-measures)

## Overview

Anchor is a single Go program. It serves HTML pages rendered on the server (with a little JavaScript for passkeys, pickers, dragging tags, keyboard shortcuts, the list's toolbar, swapping the list without a reload, and web search), a JSON API under `/api/v1`, and runs two background workers: one for imports and one for fetching page details.

Everything is stored in one SQLite database, `anchor.db`, in write-ahead-log mode. All writes go through one connection, so they never conflict; reads use a separate pool and don't wait for writes. Background work keeps its queue in the database too, so a restart picks up where it left off.

Bookmarks, tags and saved searches live in [spaces](#spaces): every user's personal space, and shared spaces with several members. The data layer only hands out access to a space after checking the user is a member, and every query on bookmarks, tags or saved searches needs that access, so nobody can reach a space they aren't in. Account data (sessions, tokens, second factors) is filtered on the user. The only things shared beyond a space are site icons, which belong to a domain, not a person.

## Spaces

Every user has a **personal space**, which only they can see. **Shared spaces** hold bookmarks and tags for a family or a team: everyone in a shared space sees the same bookmarks, tags, favourites and archive.

Each member of a shared space has a role:

| Role | Can |
| --- | --- |
| Owner | Everything an editor can, plus rename the space or give it an icon, add and remove members, change roles, make someone else the owner, and delete the space |
| Can edit | Add, change, archive, share and delete bookmarks; create, rename and delete tags; import |
| Read only | See the bookmarks and tags, search them and export them |

Every space has exactly one owner. The owner adds people by username (the field suggests matching users as you type) and can't leave without first making someone else the owner; they then stay on as an editor. Deleting a space deletes its bookmarks, tags and saved searches for every member. Under Admin → Spaces admins choose whether everyone or only admins may create shared spaces, see every shared space with its members and size (never its bookmarks), and can make another member the owner, for instance when the owner's account is disabled, or delete a space.

**Switching.** Once you're in a shared space, the top bar shows a space switcher. The space you pick is remembered per browser session and shows in the address bar as `/?space=<id>`, so you can bookmark a space: opening such a link from Anchor itself or from your browser's bookmarks switches to it. A link from another website, or to a space you aren't in, leaves you where you are. Forms act on the space their page showed, so tabs open on different spaces don't mix them up. The list, sidebar, tags, saved searches, import and export all show that space. Pages about one bookmark follow the bookmark's own space, so a link to it works whichever space you're in. Membership is checked again on every request: someone removed from a space is back in their personal space at once.

**Adding.** A new bookmark goes into the space you're looking at if you can edit it, otherwise into your personal space; the add form says which. Read-only members don't see the controls that would change anything, and Anchor refuses those changes if they're sent anyway.

**Saved searches** stay personal: each member keeps their own in each space, so readers can save searches too.

## Bookmarks

A bookmark has a URL, a title, a description, your notes, tags, and two flags: favourite and archived.

**One bookmark per URL.** Before saving, Anchor normalises the URL: it adds `https://` if no scheme was given, lower-cases the scheme and host, drops the default port (`:443` for https, `:80` for http), and adds a `/` path if there is none. Only `http` and `https` links are accepted. Two spellings of the same address therefore become the same bookmark: saving a URL the space already has opens the existing bookmark instead of making a second one. Different spaces can each have the same URL.

**Favourites and archive.** Favourites are a filter, not a separate list: they stay in the main list and also appear under Favourites. Archived bookmarks leave the main list and searches, and are found under Archive or with `!archived`. Archiving takes one click, and the list then offers to undo it.

**The list.** Each row ends with a star, if it's a favourite, and the day it was saved. The menu above the list sorts it by date (newest or oldest first) or by title (A–Z or Z–A); a search for words shows the best matches first instead. Under Settings → Appearance you choose how the list looks: the same sort order, with or without descriptions (hiding them makes the list more compact), and the sidebar on the left or the right. On phones the views sit above the search box and the saved searches and tags open from the Tags button in the top bar. Next to the list, the sidebar stays in view as you scroll. Tick bookmarks and a toolbar takes the place of the sort menu, to act on them: edit one, favourite, archive or delete them, or copy or move them to another space. The box in the toolbar selects them all, or none.

**Keyboard shortcuts.** On the list, `/` jumps to the search box (Esc leaves it), `n` adds a bookmark, and `j` and `k` move down and up the rows. On the current row, Enter opens it, `e` edits it, `f` toggles favourite and `a` archives or unarchives it. `x` ticks it for the toolbar. After archiving, `u` undoes it. The help in the search box lists them too.

**Saving from anywhere.** Besides the add form there is the [browser extension](extension.md) for Chrome, Edge and Firefox. The [REST API](api.md) can save bookmarks too.

## Tags

Each space has its own tags. They are created on the Tags page before bookmarks can use them, which keeps typos from turning into new tags. Names may contain spaces but not commas or double quotes.

To tag a bookmark from the list, drag its icon onto a tag in the sidebar. Bookmarks that still need one are under Untagged, above the tags in the sidebar, or with `!untagged` in the search box.

Every tag has a colour, shown as a dot in the sidebar and on its chips. A new tag gets one picked from its name; choose another on the Tags page. There are eight: blue, teal, green, amber, orange, rose, purple and slate.

Renaming a tag to a name you already have merges the two: every bookmark gets the surviving tag. Deleting a tag removes it from its bookmarks and leaves the bookmarks themselves alone.

Imports are the exception to "create first": an import creates the tags it brings with it.

## Search

The search box understands a small query language. Terms combine: every condition must hold.

| Query | Finds |
| --- | --- |
| `kubernetes ingress` | Bookmarks containing all these words, as whole words or word beginnings |
| `"exact phrase"` | This exact phrase |
| `#homelab` | Bookmarks with this tag |
| `-#homelab` | Bookmarks without this tag |
| `#"home lab"` | A tag with spaces (also `-#"home lab"`) |
| `site:github.com` | Bookmarks on this site, including its subdomains |
| `!fav` | Favourites |
| `!shared` | Bookmarks with a public link |
| `!archived` | Search the archive instead of the main list |
| `!untagged` | Bookmarks without any tag |
| `!forgotten` | Bookmarks you never opened, or used to open and stopped (see [Statistics](#statistics)) |
| `after:2026-01-01` | Saved on or after this date (UTC) |
| `before:2026-06-01` | Saved before this date (UTC) |

Words are searched in titles, descriptions, notes, URLs and tags, ignoring case and accents (`cafe` finds `café`). Matches are ranked by relevance, with a match in the title counting three times as much as one elsewhere. Without search words, bookmarks are listed newest first, or in the order you chose above the list or under Settings → Appearance.

Search uses SQLite's full-text index (FTS5), which is kept up to date as bookmarks change.

### Web search

The search box can also search the web. Turn it on under Settings → Search and the box gets a menu to choose between your bookmarks and the web; the box starts in whichever you chose last in that browser. A web search opens the engine's results in a new tab. The search syntax above only applies to bookmark searches.

| Setting | Choices | Default |
| --- | --- | --- |
| Search engine | DuckDuckGo, Ecosia, Google, Qwant | DuckDuckGo |
| SafeSearch | Hide explicit results, or not | On |
| Region | The language and country of the results | Automatic: follows your browser's languages |

Ecosia keeps its region and SafeSearch in its own settings, so Anchor leaves them out of its links. Qwant searches leave out news, sponsored links and other extras around the results.

The query goes straight from your browser to the engine: Anchor never contacts the engine itself and doesn't keep the web searches you run. Web search is off by default and set per user.

## Saved searches and sharing

**Saved searches** keep a search one click away. Run a search, choose "Save search", and it appears in the sidebar. It stores the query, not a list of bookmarks, so new bookmarks that match show up in it automatically. The Saved searches page lists them with their queries, to rename or delete them.

**Public links** make one bookmark readable by anyone with the link, at `/s/<token>`. The page shows the bookmark's title, site and description; never your notes, tags or other bookmarks. The token is random and unguessable. Turning sharing off breaks the link for good; turning it on again makes a new one. Links from a personal space stop working when its owner's account is disabled; links from a shared space work as long as the space exists.

## Statistics

Statistics, in the account menu, shows which bookmarks you use most: your top 10, how often you open bookmarks over time, the tags you use most, the days and hours you open them, and bookmarks worth another look. Choose the period (7 or 30 days, 12 months or everything) and, if you're in shared spaces, the space; the page opens on the space you're in.

It also shows what you have saved, from the first visit on: how many bookmarks, how many you added in the last 30 days, favourites, tags in use, untagged and archived ones, and the latest added. These follow the chosen space but not the period, and leave archived bookmarks out, except for their own number.

**What counts.** Opening a bookmark from Anchor: from the list, its edit page or the Statistics page itself, with a click, a middle click or Enter. "Open in new tab" from the browser's own menu can't be counted, and neither can opening the site outside Anchor. For each one Anchor stores which bookmark, when, and your clock's distance from UTC, so days and hours are your own. The link goes straight to the site, as always. Counts disappear with a deleted bookmark, and those of a space you leave are no longer shown.

**Worth another look** lists bookmarks saved more than 30 days ago that you never opened, and ones you opened at least 3 times but not in the last 60 days. It starts once a month has been counted. `!forgotten` in the search box finds them all.

**Privacy.** Statistics are per user: only you see yours, in shared spaces too. There is no admin page for them, and they aren't in exports or the API. They're stored in Anchor's own database (`bookmark_opens`) and never sent anywhere; whoever can read the database file or its backups can read them there.

**Turning them off.** Statistics are on by default. Under Settings → Statistics you can turn them off: nothing is counted anymore and the menu option goes away. What was counted stays until you choose Clear there.

## Page details and icons

When a bookmark is saved or imported, it joins a queue for page details. A background fetcher takes the newest bookmarks first, four at a time, so a large import doesn't hold up the link you just saved.

**What is fetched.** The fetcher downloads the page (at most 10 seconds and the first 1 MiB) and reads its `<head>`: the title, the description (or the Open Graph title and description when the plain ones are missing) and the icon links. Fetched details only fill fields that are still empty, so they never overwrite what you typed. "Fetch again" on the edit page queues a bookmark again.

**Redirects.** If the page redirects to another host, that's usually a sign-in page or a cookie wall, whose title and icon would be wrong. Anchor then ignores that page. The exception is a redirect to the site's own main host (`online.example.com` to `www.example.com`): its icons are the site's, so Anchor uses them.

**Icons.** Anchor tries the icons the page links to, then `/favicon.ico`. It accepts PNG, GIF, JPEG, WebP and ICO files up to 100 KiB, checking the actual file contents rather than trusting the server's label. SVG icons are refused, because SVG can contain scripts. Icons with no visible pixel (some sites serve a fully transparent `favicon.ico`) are skipped as well.

Icons are stored once per host and shared by every bookmark, and every user, on that host. A stored icon is reused for 30 days before it is fetched again. If a site has no usable icon, the bookmark shows the first letter of the site instead.

**Icon services.** When enabled with `ANCHOR_FAVICON_FALLBACK`, Anchor asks DuckDuckGo or Google for an icon that a site doesn't provide itself, first for the host and then for its main domain. A service tends to answer for a product host (`keep.google.com`) with the parent company's logo, so such hosts get the letter instead. A host the service doesn't know at all is usually a customer's space on a platform (`yourcompany.sharepoint.com`), where the platform's icon fits.

**Network safety.** Users choose the URLs Anchor fetches, so by default Anchor refuses to connect to private, loopback and other non-public addresses. The address is checked on every connection, including after redirects and DNS lookups, so a public name that points to a private address is refused as well. See [Fetching page details](deployment.md#fetching-page-details) to allow your own network.

## Import and export

**Import** (Settings → Import & export, or the API) adds to the space you're in, if you can edit it. It reads:

- Netscape bookmark HTML, as exported by every browser, linkding, Pocket and Pinboard. Folders become tags (except browsers' own root folders such as "Bookmarks bar", which would tag almost everything), and the files' own tags, descriptions and dates are kept.
- Anchor's JSON export.

Files up to 32 MiB and 100,000 bookmarks are accepted, one import at a time per person. The import runs in the background in small batches, so it doesn't slow down other users, and the page shows its progress. A URL the space already has isn't duplicated: the existing bookmark gains the imported tags, empty fields are filled in, and favourite or archived can be turned on but never off. Links that aren't http or https are skipped and counted. Imported bookmarks then join the page-details queue.

**Export** writes all the bookmarks in the space you're in as Netscape HTML, which any browser can import, or as Anchor JSON, which keeps everything Anchor knows, including notes and flags. In the HTML, each tag is a folder: a bookmark with several tags is in each of their folders, and untagged bookmarks sit at the top level. Importing that file back into Anchor merges the copies again.

## Accounts and sign-in

**Signup** is `closed` (admins create accounts), `invite` (people sign up with a single-use link from an admin, valid for 7 days) or `open`. Admins choose on the Admin page, unless `ANCHOR_SIGNUP` fixes it.

**Passwords** are at least 10 characters and are hashed with Argon2id (19 MiB of memory, 2 passes). Anchor limits how many hashes it computes at once, so a burst of logins can't exhaust the server's memory.

**Two-factor authentication** adds a second step after the password, with any of:

- an authenticator app (TOTP). Its secret is stored encrypted, and each code works only once, even if two requests race;
- a passkey (a security key, phone or password manager). Passkeys need Anchor on a domain name over HTTPS;
- one of 10 single-use recovery codes, for when the other factors are lost. They are stored as hashes.

Admins can require two-factor authentication for everyone. Users without it are then held on the Security page until they set it up.

**Single sign-on.** With an OpenID Connect provider configured, people can sign in through it (the authorization code flow with PKCE; Anchor checks the ID token's signature, issuer, audience, expiry and nonce). An account at the provider is linked to one Anchor user by its issuer and subject, never by email address or name. A first sign-in creates an account only as far as the sign-up mode allows, and an optional provider group decides which linked accounts are admins (checked again with the provider's userinfo endpoint in the background at a page load once the last check is over a minute old, and before every request to the admin pages, renewing its tokens with the refresh token; a session the provider no longer accepts ends). The provider handles the second factor for these sign-ins. Starting a sign-in is limited per IP address. See [Deployment](deployment.md#single-sign-on-oidc).

**Sessions** last 30 days from the last visit, and at most 90 days from signing in. They are listed under Settings → Security, where each can be signed out. Changing or resetting a password, or an admin resetting two-factor, signs out every other session and revokes the account's API tokens, so whoever got in before can't stay in.

**API tokens** are personal, read-only or read & write, and can expire. See [REST API](api.md).

**Admins** invite users (accounts aren't created directly in the web interface), and can disable, re-enable and delete them, make them admins or not, reset a password (which shows a new one once) and reset two-factor authentication for someone who lost their device. Deleting an account removes it with its personal space for good; the shared spaces it owned go to the admin who deleted it, and what it added to shared spaces stays. They can also change the owner of a shared space or delete it. The same resets are available on the [command line](deployment.md#command-line), for when no admin can sign in.

**Branding.** Under Admin → Branding admins can replace the name and logo in the top left, which the sign-in page and the browser tab show too. The logo is a PNG or SVG of up to 256 KB, of any size: it's shown 24 pixels tall in the top left. The name can also be left out there, leaving only the logo. They can also set the accent colour, the theme, or both for everyone, to match the logo. Users then can't change these under Settings → Appearance. The tab icon and the installed app's icon stay Anchor's.

## Installing as an app

Anchor is a progressive web app: Chrome, Edge and Android offer to install it, and on iOS it's *Share → Add to Home Screen*. It then opens in its own window with Anchor's icon in your accent colour. On Android the status and navigation bars take the page's background colour; the navigation bar is fixed when the app is installed, so it's light only with the theme set to Light; with Dark or System it's dark. Bookmarks open in your normal browser, so the app keeps your list.

On Android, the installed app shows up in the share sheet: sharing a link from another app opens Anchor's add form with the link, title and text filled in. Many apps send the link inside the text; Anchor takes the first `http` or `https` link from it, and the rest becomes the description. A link you already saved opens its bookmark instead. Signed out, you sign in first and land on the filled-in form.

A service worker caches only static files (the stylesheet, scripts, fonts and icons) and an offline page, all without any user data. Pages always come from the server, so nothing with your bookmarks is stored on the device; without a connection, the app shows "You're offline" instead of the browser's error. Each deploy changes the worker, so browsers fetch the new files and drop the old ones.

iOS keeps an installed app's cookies apart from Safari's, so you sign in once more in the app.

## Languages

The web interface speaks English, Dutch, Spanish and French. It follows the browser's preferred language, falling back to English, unless the user picks one under Settings → Appearance. The API, the command line and the logs stay in English.

Messages are keyed by their English text, so English needs no translation file; each other language has one in `internal/i18n/locales`, with plurals as a `[one, other]` pair. A test finds every message in the templates and the Go code and fails when a language misses one, keeps one nothing uses any more, or changes the `%s` and `%d` placeholders. Adding a language means adding its file, its code to `i18n.Langs` and its month names.

## Security measures

- **Secrets at rest.** Session cookies, API tokens, invite links and recovery codes are random values of which Anchor stores only a SHA-256 hash: a copy of the database doesn't let anyone sign in. Authenticator-app secrets are encrypted with AES-256-GCM, under a key derived from `ANCHOR_SECRET_KEY` for that purpose alone.
- **Cookies.** Over HTTPS, cookies use the `__Host-` prefix, Secure and HttpOnly, so they can't be read by scripts or set by other sites or subdomains.
- **Cross-site requests.** Every form and state-changing request carries a CSRF token that is signed with a key derived from `ANCHOR_SECRET_KEY` and must match a cookie.
- **Rate limits.** Logins are limited to 10 attempts per account and 100 per client address every 15 minutes, second-factor codes to 10 per account every 15 minutes, signups to 10 per address per hour, and each API token to 600 requests a minute.
- **Response headers.** A strict Content Security Policy allows only Anchor's own scripts, styles and images, with no inline scripts; forms may only be sent to Anchor itself and to the [web search](#web-search) engines; pages can't be framed; HSTS is sent over HTTPS; and referrers aren't sent to other sites.
- **Fetching.** Page details are fetched only from public addresses unless you allow more, and SVG icons are never accepted (see [Page details and icons](#page-details-and-icons)).
- **Container.** The Docker image is distroless: no shell or package manager, and Anchor runs as an unprivileged user. The provided compose file also makes the container's file system read-only, so only the data volume is writable.
