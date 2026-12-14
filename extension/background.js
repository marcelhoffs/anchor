// The background part: the right-click menu, which saves the page or a link
// on it to the space last used in the popup, and the green ✓ on the toolbar
// button for a page that's already saved there. Chrome runs this as a
// service worker, which loads api.js itself; Firefox runs it as a background
// page after api.js.
if (typeof anchor === "undefined") importScripts("api.js");

const MENU_PAGE = "save-page";
const MENU_LINK = "save-link";
const GREEN = "#16a34a";
const RED = "#dc2626";

chrome.runtime.onInstalled.addListener(({ reason }) => {
  chrome.contextMenus.removeAll(() => {
    chrome.contextMenus.create({ id: MENU_PAGE, title: anchor.t("menuSavePage"), contexts: ["page"] });
    chrome.contextMenus.create({ id: MENU_LINK, title: anchor.t("menuSaveLink"), contexts: ["link"] });
  });
  if (reason === "install") chrome.runtime.openOptionsPage();
  else refreshAll();
});
chrome.runtime.onStartup.addListener(refreshAll);

chrome.contextMenus.onClicked.addListener(async (info, tab) => {
  const link = info.menuItemId === MENU_LINK;
  const url = link ? info.linkUrl : info.pageUrl || (tab && tab.url);
  // Firefox gives the link's text; Chrome doesn't, and Anchor fetches the
  // title of a bookmark saved without one.
  const title = link ? info.linkText || "" : (tab && tab.title) || "";
  const tabId = tab && tab.id >= 0 ? tab.id : undefined;
  if (!anchor.savable(url)) {
    flash(tabId, "!", anchor.t("errNotSavable"));
    return;
  }
  const c = await anchor.config();
  if (!c.server || !c.token) {
    chrome.runtime.openOptionsPage();
    return;
  }
  try {
    await anchor.request("POST", "/bookmarks", { space: c.space, body: { url, title } });
    if (link) flash(tabId, "✓", anchor.t("savedLink"));
    else mark(tabId, true);
  } catch (e) {
    flash(tabId, "!", e.message);
  }
});

// The ✓: checked when a page has loaded, and for every open tab when the
// connection or the space changes. Only the address goes to Anchor, and
// only to the server the extension is connected to.
chrome.tabs.onUpdated.addListener((tabId, change, tab) => {
  // "complete" for a page load; a url change alone for pages that move on
  // without reloading (history.pushState).
  if (change.status === "complete" || (change.url && tab.status === "complete")) refresh(tabId, tab.url);
});

chrome.storage.onChanged.addListener((changes, area) => {
  if (area === "local" && (changes.server || changes.token || changes.space)) refreshAll();
});

async function refreshAll() {
  const tabs = await chrome.tabs.query({});
  for (const tab of tabs) refresh(tab.id, tab.url);
}

// refresh asks Anchor whether the tab's address is saved in the space last
// used, and sets the ✓ to match. An error leaves the button as it was.
async function refresh(tabId, url) {
  if (!anchor.savable(url)) return mark(tabId, false);
  const c = await anchor.config();
  if (!c.server || !c.token) return mark(tabId, false);
  try {
    const r = await anchor.request("GET", "/bookmarks/check", { space: c.space, query: { url } });
    mark(tabId, !!r.bookmark);
  } catch {}
}

// mark shows or clears the green ✓ on the tab's toolbar button.
function mark(tabId, saved) {
  if (tabId === undefined || tabId < 0) return;
  chrome.action.setBadgeBackgroundColor({ tabId, color: GREEN }).catch(() => {});
  chrome.action.setBadgeText({ tabId, text: saved ? "✓" : "" }).catch(() => {});
  chrome.action.setTitle({ tabId, title: anchor.t(saved ? "actionTitleSaved" : "actionTitle") }).catch(() => {});
}

// flash shows a mark for a few seconds, with the message as its tooltip:
// a green ✓ for a saved link, a red ! for an error. Then the button shows
// again whether the tab's own page is saved.
function flash(tabId, text, title) {
  if (tabId === undefined) return;
  const ok = text !== "!";
  chrome.action.setBadgeBackgroundColor({ tabId, color: ok ? GREEN : RED });
  chrome.action.setBadgeText({ tabId, text });
  chrome.action.setTitle({ tabId, title: `Anchor: ${title}` });
  setTimeout(() => {
    chrome.tabs.get(tabId).then((tab) => refresh(tabId, tab.url), () => {});
  }, ok ? 4000 : 8000);
}
