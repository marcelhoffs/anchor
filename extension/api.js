// Shared by the background script, the popup and the options page: the
// stored connection and calls to Anchor's REST API (docs/api.md). Plain
// script, no modules, so Chrome's service worker can importScripts it and
// Firefox's background page can list it before background.js.
var anchor = (() => {
  // t looks up a message in _locales; a missing one shows its key.
  const t = (key, subs) => chrome.i18n.getMessage(key, subs) || key;

  class ApiError extends Error {
    constructor(message, status) {
      super(message);
      this.status = status; // 0 when Anchor wasn't reached
    }
  }

  // config is the server address, the API token and the last space used
  // (0 for the personal space). The token stays in this browser: local
  // storage, never sync.
  async function config() {
    const c = await chrome.storage.local.get(["server", "token", "space"]);
    return { server: c.server || "", token: c.token || "", space: c.space || 0 };
  }

  // normalizeServer turns what was typed into an address: https:// when no
  // scheme is given, and a trailing slash so Anchor can live under a path.
  function normalizeServer(raw) {
    let s = raw.trim();
    if (!/^https?:\/\//i.test(s)) s = "https://" + s;
    const u = new URL(s);
    u.search = "";
    u.hash = "";
    if (!u.pathname.endsWith("/")) u.pathname += "/";
    return u.href;
  }

  // originPattern is the host permission the extension asks for: the
  // server's host only. Without the port: Firefox refuses a pattern with one,
  // and a pattern without one covers every port.
  const originPattern = (server) => {
    const u = new URL(server);
    return `${u.protocol}//${u.hostname}/*`;
  };
  // The pattern with the port, which versions before 0.8.3 asked Chrome for.
  const portPattern = (server) => new URL(server).origin + "/*";
  const patterns = (server) => [...new Set([originPattern(server), portPattern(server)])];

  async function hasPermission(server) {
    for (const p of patterns(server)) {
      if (await chrome.permissions.contains({ origins: [p] }).catch(() => false)) return true;
    }
    return false;
  }

  // removePermission gives up access to a server, in either form.
  function removePermission(server) {
    for (const p of patterns(server)) chrome.permissions.remove({ origins: [p] }).catch(() => {});
  }

  // request calls the API and returns the parsed JSON (null for 204). space
  // is a space id, or 0 for the personal space, which needs no ?space=.
  // server and token default to the stored ones, but only together: a token
  // must never go to a server it wasn't stored for. meta, if given, gets the
  // response status.
  async function request(method, path, { body, space, query, server, token, meta } = {}) {
    if (server === undefined) {
      const c = await config();
      server = c.server;
      token = c.token;
    }
    if (!server || !token) throw new ApiError(t("errNotConnected"), 0);
    const url = new URL("api/v1" + path, server);
    for (const [k, v] of Object.entries(query || {})) url.searchParams.set(k, v);
    if (space) url.searchParams.set("space", space);
    const headers = { Authorization: "Bearer " + token, Accept: "application/json" };
    if (body !== undefined) headers["Content-Type"] = "application/json";
    let res;
    try {
      res = await fetch(url, {
        method, headers, credentials: "omit", cache: "no-store",
        body: body === undefined ? undefined : JSON.stringify(body),
      });
    } catch {
      // Without the host permission the browser blocks the request as
      // cross-origin, which looks the same as a network error.
      const allowed = await hasPermission(server).catch(() => false);
      throw new ApiError(t(allowed ? "errNetwork" : "errPermission", [new URL(server).host]), 0);
    }
    if (meta) meta.status = res.status;
    if (res.status === 204) return null;
    let data = null;
    try {
      data = await res.json();
    } catch {}
    if (!res.ok) {
      const msg = res.status === 401 ? t("errToken") : (data && data.detail) || `${res.status} ${res.statusText}`;
      throw new ApiError(msg, res.status);
    }
    return data;
  }

  // webURL is a page of the Anchor web interface, in a space.
  function webURL(server, path, space) {
    const u = new URL(path.replace(/^\//, ""), server);
    if (space) u.searchParams.set("space", space);
    return u.href;
  }

  const savable = (url) => /^https?:\/\//i.test(url || "");

  // localize fills elements marked data-i18n (text), data-i18n-placeholder
  // and data-i18n-title from _locales. Pages only.
  function localize(root) {
    document.documentElement.lang = chrome.i18n.getUILanguage();
    for (const el of root.querySelectorAll("[data-i18n]")) el.textContent = t(el.dataset.i18n);
    for (const el of root.querySelectorAll("[data-i18n-placeholder]")) el.placeholder = t(el.dataset.i18nPlaceholder);
    for (const el of root.querySelectorAll("[data-i18n-title]")) el.title = t(el.dataset.i18nTitle);
  }

  return { t, ApiError, config, normalizeServer, originPattern, hasPermission, removePermission, request, webURL, savable, localize };
})();
