# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

People who run their own server and keep bookmarks for themselves first, then share with family or a small team. They come to save a link quickly or to find one again.

## Product Purpose

Anchor is a self-hosted bookmark manager: save links, tag them, find them again in seconds, and keep the whole collection on your own server.

## Positioning

Links are quick to save and find, the collection stays on the user's own server, and personal and shared spaces sit side by side.

## Operating Context

- Used in a desktop or phone browser, installed as an app (PWA), and through the browser extension for Chrome, Edge and Firefox.
- Links arrive from the add form, the extension, the Android share sheet, imports and the REST API.
- Admins run the server and manage users, invites, spaces, security policy and branding.

## Capabilities and Constraints

- Pages are rendered on the server from Go templates (`internal/web/templates`), with one stylesheet and small plain JavaScript files (`internal/web/static`). No frontend framework.
- A strict Content Security Policy allows only Anchor's own scripts, styles and images, with no inline scripts.
- New interface text needs a translation in every language: English, Dutch, Spanish and French.
- Light and dark themes, a choice of accent colours and fonts, and the sidebar on either side must keep working.
- Admins can replace the name, logo, accent colour and theme, so pages can't assume Anchor's own.
- Terms: bookmark, tag, space (personal or shared), favourite, archive, saved search, public link.

## Brand Commitments

- The Anchor name and icon (`docs/anchor-icon.svg`) stay.

## Evidence on Hand

- Screenshots in `docs/screenshots/` and `store/images/`.
- Feature descriptions in `README.md`, `docs/how-it-works.md` and `store/README.md`.
- There are no testimonials, usage numbers or press quotes in the repository; don't invent any.

## Product Principles

- Saving and finding a link come first.
- The user's collection stays theirs, on their own server.
- Personal use comes first; sharing sits beside it.
- Every change works in all four languages, both themes, on a phone and from the keyboard.

## Accessibility & Inclusion

Phone and keyboard use must keep working. No formal accessibility standard has been chosen yet.
