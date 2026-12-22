// The options page: connect to an Anchor server with an API token. The
// browser is asked for access to that server only, and the token is
// checked with GET /user before it's kept.
const { t } = anchor;
const $ = (id) => document.getElementById(id);

anchor.localize(document);
init();

async function init() {
  const c = await anchor.config();
  $("server").value = c.server;
  $("token").value = c.token;
  updateTokensLink();
  setConnected(!!c.server);
  if (c.server && c.token) check(c.server, c.token);
  // Firefox for Android has no keyboard shortcuts.
  const cmds = chrome.commands ? await chrome.commands.getAll().catch(() => []) : [];
  const key = (cmds.find((c) => c.name === "_execute_action") || {}).shortcut;
  $("shortcut").textContent = key ? t("usingShortcut", [key]) : t("usingNoShortcut");
}

$("server").addEventListener("input", updateTokensLink);

// The tokens page of the server typed in, to create a token there.
function updateTokensLink() {
  const a = $("tokens-link");
  try {
    a.href = anchor.webURL(anchor.normalizeServer($("server").value), "settings/tokens");
    a.hidden = !$("server").value.trim();
  } catch {
    a.hidden = true;
  }
}

$("form").addEventListener("submit", async (e) => {
  e.preventDefault();
  let server;
  try {
    server = anchor.normalizeServer($("server").value);
  } catch {
    return show(t("errBadAddress"), true);
  }
  const token = $("token").value.trim();
  if (!token) return show(t("errNoToken"), true);
  // Asked straight away: browsers only show the prompt in answer to a click.
  let granted;
  try {
    granted = await chrome.permissions.request({ origins: [anchor.originPattern(server)] });
  } catch (err) {
    return show(err.message || t("errPermissionDenied"), true);
  }
  if (!granted) return show(t("errPermissionDenied"), true);
  if (!(await check(server, token))) return;
  const old = await anchor.config();
  // The space last used belongs to the old account: start from the personal
  // space unless it's the same server and token.
  const same = old.server === server && old.token === token;
  await chrome.storage.local.set({ server, token, space: same ? old.space : 0 });
  if (old.server && anchor.originPattern(old.server) !== anchor.originPattern(server)) anchor.removePermission(old.server);
  $("server").value = server;
  setConnected(true);
  const u = new URL(server);
  if (u.protocol === "http:" && !isLocal(u.hostname)) show(`${$("message").textContent} ${t("warnHttp")}`, true);
});

$("disconnect").addEventListener("click", async () => {
  const c = await anchor.config();
  await chrome.storage.local.remove(["server", "token", "space"]);
  if (c.server) anchor.removePermission(c.server);
  $("token").value = "";
  setConnected(false);
  show(t("disconnected"));
});

// setConnected: once there's a connection the button saves changes to it, and
// Disconnect removes it.
function setConnected(on) {
  $("save").textContent = t(on ? "save" : "connect");
  $("disconnect").hidden = !on;
}

// check calls GET /user with the token and says who it belongs to, and
// whether it can save (a read-only token can't).
async function check(server, token) {
  $("save").disabled = true;
  try {
    const me = await anchor.request("GET", "/user", { server, token });
    const scopes = (me.token && me.token.scopes) || [];
    if (!scopes.includes("write")) {
      show(t("connectedReadOnly", [me.username]), true);
    } else {
      show(t("connectedAs", [me.username, new URL(server).host]), false, true);
    }
    return true;
  } catch (e) {
    show(e.message, true);
    return false;
  } finally {
    $("save").disabled = false;
  }
}

// Plain http is fine on this machine or the home network.
function isLocal(host) {
  return host === "localhost" || /^127\./.test(host) || /^10\./.test(host) || /^192\.168\./.test(host) ||
    /^172\.(1[6-9]|2\d|3[01])\./.test(host) || host.endsWith(".local") || host.endsWith(".lan") || host === "[::1]";
}

// show puts a message beside the buttons: red for an error, green (ok) when
// connected.
function show(text, error, ok) {
  const m = $("message");
  m.textContent = text;
  m.classList.toggle("error", !!error);
  m.classList.toggle("ok", !!ok);
  m.hidden = false;
}
