// The toolbar popup: save the current tab to Anchor, or, when its address
// is already saved in the chosen space, edit, archive or delete it.
const { t } = anchor;
const $ = (id) => document.getElementById(id);

let cfg; // anchor.config()
let tab; // the active tab: url and title (activeTab grants them)
let spaces = []; // GET /spaces results
let tags = []; // the chosen space's tags, GET /tags results
let chosen = []; // the tag names on the form
let bookmark = null; // the saved bookmark for tab.url in the space, or null

anchor.localize(document);
$("settings").addEventListener("click", () => chrome.runtime.openOptionsPage());
$("connect").addEventListener("click", () => chrome.runtime.openOptionsPage());
start();

async function start() {
  [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  cfg = await anchor.config();
  if (!cfg.server || !cfg.token) return welcome();
  if (!(await anchor.hasPermission(cfg.server))) return off(t("errPermission", [new URL(cfg.server).host]));
  if (!tab || !anchor.savable(tab.url)) return show(t("errNotSavable"));
  try {
    spaces = (await anchor.request("GET", "/spaces")).results;
  } catch (e) {
    return e.status === 401 ? off(e.message) : show(e.message, true);
  }
  // The last space used, if it's still there and can be written to.
  const writable = spaces.filter((s) => s.role !== "read");
  const last = writable.find((s) => s.id === cfg.space) || writable[0];
  if (!last) return show(t("errNoWritableSpace"), true);
  const select = $("space");
  for (const s of spaces) {
    const o = new Option(s.personal ? t("personal") : s.name, s.id);
    if (s.role === "read") {
      o.disabled = true;
      o.textContent += ` (${t("readOnly")})`;
    }
    select.add(o);
  }
  select.value = last.id;
  // Remember the fallback, so the right-click menu and the ✓ use it too.
  if (spaceParam() !== cfg.space) await chrome.storage.local.set({ space: spaceParam() });
  $("space-field").hidden = spaces.length < 2;
  select.addEventListener("change", async () => {
    await chrome.storage.local.set({ space: spaceParam() });
    load(!bookmark);
  });
  $("url").textContent = tab.url;
  $("url").title = tab.url;
  $("form").hidden = false;
  await load();
}

// spaceParam is the chosen space for ?space=: 0 for the personal one.
function spaceParam() {
  const s = spaces.find((s) => String(s.id) === $("space").value);
  return !s || s.personal ? 0 : s.id;
}

// load reads the space's tags and whether tab.url is saved there, and fills
// in the form. keep leaves what was typed for a new page in place, unless the
// page turns out to be saved in this space.
async function load(keep) {
  busy(true);
  hideMessage();
  try {
    const space = spaceParam();
    const [tagList, check] = await Promise.all([
      anchor.request("GET", "/tags", { space }),
      anchor.request("GET", "/bookmarks/check", { space, query: { url: tab.url } }),
    ]);
    tags = tagList.results;
    if (keep && !check.bookmark) renderTags(); // the tags' colours differ per space
    else fill(check.bookmark);
  } catch (e) {
    show(e.message, true);
  } finally {
    busy(false);
  }
}

function fill(b) {
  bookmark = b;
  $("title").value = b ? b.title : tab.title || "";
  $("notes").value = b ? b.notes : "";
  setFavourite(b ? b.is_favourite : false);
  chosen = b ? [...b.tags] : [];
  renderTags();
  for (const id of ["archive", "delete"]) $(id).hidden = !b;
  showState();
  resetDelete();
  $("title").focus();
  $("title").select();
}

// showState says beside the name whether the page is saved or archived, and
// sets the archive button to match.
function showState() {
  clearTimeout(doneTimer);
  const b = bookmark;
  $("state").classList.remove("ok");
  $("state").hidden = !b;
  $("state").textContent = b ? t(b.is_archived ? "archived" : "alreadySaved") : "";
  if (!b) return;
  $("archive").classList.toggle("is-archived", b.is_archived);
  label($("archive"), t(b.is_archived ? "unarchive" : "archive"));
}

// Tags: typed into the input, Enter or a comma adds one; a tag the space
// doesn't have yet is created when saving.
function renderTags() {
  const box = $("tags");
  box.querySelectorAll(".chip").forEach((c) => c.remove());
  for (const name of chosen) {
    const chip = document.createElement("span");
    chip.className = "chip";
    const known = tags.find((tg) => tg.name.toLowerCase() === name.toLowerCase());
    if (known && known.color) chip.dataset.color = known.color;
    chip.textContent = name;
    if (!known) chip.title = t("newTag");
    const x = document.createElement("button");
    x.type = "button";
    x.textContent = "×";
    x.setAttribute("aria-label", t("removeTag", [name]));
    x.addEventListener("click", () => {
      chosen = chosen.filter((n) => n !== name);
      renderTags();
      $("tag-input").focus();
    });
    chip.append(x);
    box.insertBefore(chip, $("tag-input"));
  }
}

function addTag(raw) {
  const name = raw.replace(/,/g, " ").trim().replace(/\s+/g, " ");
  if (!name) return;
  const known = tags.find((tg) => tg.name.toLowerCase() === name.toLowerCase());
  const final = known ? known.name : name;
  if (!chosen.some((n) => n.toLowerCase() === final.toLowerCase())) chosen.push(final);
  renderTags();
}

// Suggestions: the space's tags that match what's typed and aren't on the
// bookmark yet, in a list of our own (a <datalist> doesn't open in
// Chromium's extension popups). Up and Down move, Enter or a click picks.
const tagInput = $("tag-input");
const suggest = $("tag-suggest");
let active = -1;

function suggestions() {
  const q = tagInput.value.trim().toLowerCase();
  const on = new Set(chosen.map((n) => n.toLowerCase()));
  const all = tags.filter((tg) => !on.has(tg.name.toLowerCase()));
  // Starting with what's typed first, then containing it.
  const starts = all.filter((tg) => tg.name.toLowerCase().startsWith(q));
  const contains = q ? all.filter((tg) => !tg.name.toLowerCase().startsWith(q) && tg.name.toLowerCase().includes(q)) : [];
  return [...starts, ...contains].slice(0, 8);
}

function openSuggest() {
  const list = suggestions();
  active = -1;
  suggest.replaceChildren(...list.map((tg, i) => {
    const li = document.createElement("li");
    li.id = `tag-opt-${i}`;
    li.setAttribute("role", "option");
    li.textContent = tg.name;
    if (tg.color) li.dataset.color = tg.color;
    // mousedown, not click: picking mustn't blur the input first.
    li.addEventListener("mousedown", (e) => {
      e.preventDefault();
      pick(tg.name);
    });
    return li;
  }));
  suggest.hidden = !list.length;
  tagInput.setAttribute("aria-expanded", String(!suggest.hidden));
  tagInput.removeAttribute("aria-activedescendant");
}

function closeSuggest() {
  suggest.hidden = true;
  active = -1;
  tagInput.setAttribute("aria-expanded", "false");
  tagInput.removeAttribute("aria-activedescendant");
}

function move(step) {
  const items = suggest.children;
  if (suggest.hidden || !items.length) return openSuggest();
  if (active >= 0) items[active].removeAttribute("aria-selected");
  active = (active + step + items.length) % items.length;
  items[active].setAttribute("aria-selected", "true");
  items[active].scrollIntoView({ block: "nearest" });
  tagInput.setAttribute("aria-activedescendant", items[active].id);
}

function pick(name) {
  addTag(name);
  tagInput.value = "";
  openSuggest();
  tagInput.focus();
}

tagInput.addEventListener("focus", openSuggest);
tagInput.addEventListener("input", openSuggest);
tagInput.addEventListener("blur", closeSuggest);
tagInput.addEventListener("keydown", (e) => {
  if (e.key === "ArrowDown" || e.key === "ArrowUp") {
    e.preventDefault();
    move(e.key === "ArrowDown" ? 1 : -1);
  } else if (e.key === "Escape" && !suggest.hidden) {
    e.preventDefault(); // close the list, not the popup
    closeSuggest();
  } else if (e.key === "Enter" && active >= 0 && !suggest.hidden) {
    e.preventDefault();
    pick(suggest.children[active].textContent);
  } else if ((e.key === "Enter" || e.key === ",") && tagInput.value.trim()) {
    e.preventDefault();
    pick(tagInput.value);
  } else if (e.key === "Backspace" && !tagInput.value && chosen.length) {
    chosen.pop();
    renderTags();
    openSuggest();
  }
});

$("form").addEventListener("submit", async (e) => {
  e.preventDefault();
  if (tagInput.value.trim()) {
    addTag(tagInput.value);
    tagInput.value = "";
  }
  busy(true);
  hideMessage();
  const space = spaceParam();
  try {
    // Bookmarks can only use tags that exist (docs/api.md).
    for (const name of chosen) {
      if (tags.some((tg) => tg.name.toLowerCase() === name.toLowerCase())) continue;
      try {
        tags.push(await anchor.request("POST", "/tags", { space, body: { name } }));
      } catch (err) {
        if (err.status !== 409) throw err;
      }
    }
    const body = {
      title: $("title").value.trim(),
      notes: $("notes").value,
      tags: chosen,
      is_favourite: favourite(),
    };
    if (bookmark) {
      fill(await anchor.request("PATCH", `/bookmarks/${bookmark.id}`, { space, body }));
    } else {
      const meta = {};
      let b = await anchor.request("POST", "/bookmarks", { space, body: { url: tab.url, ...body }, meta });
      // 200: saved meanwhile (from the menu, or by someone in the space).
      // Keep what was typed here rather than drop it.
      if (meta.status === 200) {
        if (!body.title) delete body.title;
        b = await anchor.request("PATCH", `/bookmarks/${b.id}`, { space, body });
      }
      fill(b);
    }
    await chrome.storage.local.set({ space });
    mark("✓");
    done(t("saved"));
    setTimeout(() => window.close(), 700);
  } catch (err) {
    show(err.message, true);
  } finally {
    busy(false);
  }
});

// Archiving leaves the rest of the form as it is, so edits that aren't saved
// yet stay.
$("archive").addEventListener("click", async () => {
  busy(true);
  hideMessage();
  try {
    bookmark = await anchor.request("POST", `/bookmarks/${bookmark.id}/archive`, {
      space: spaceParam(), body: { archived: !bookmark.is_archived },
    });
    showState();
    done(t(bookmark.is_archived ? "archivedDone" : "unarchivedDone"));
  } catch (err) {
    show(err.message, true);
  } finally {
    busy(false);
  }
});

// The star: hollow, or filled in the accent for a favourite. On a saved bookmark
// a click saves it straight away, like archive and delete, and leaves the
// rest of the form as it is; on a new page it's saved with the bookmark.
const favourite = () => $("favourite").getAttribute("aria-pressed") === "true";
function setFavourite(on) {
  $("favourite").setAttribute("aria-pressed", String(on));
}
$("favourite").addEventListener("click", async () => {
  const on = !favourite();
  setFavourite(on);
  if (!bookmark) return;
  busy(true);
  hideMessage();
  try {
    bookmark = await anchor.request("PATCH", `/bookmarks/${bookmark.id}`, { space: spaceParam(), body: { is_favourite: on } });
    setFavourite(bookmark.is_favourite);
    done(t(bookmark.is_favourite ? "favouriteDone" : "unfavouriteDone"));
  } catch (err) {
    setFavourite(!on);
    show(err.message, true);
  } finally {
    busy(false);
  }
});

// label names an icon button, for its tooltip and screen readers.
function label(btn, text) {
  btn.title = text;
  btn.setAttribute("aria-label", text);
}

// Delete asks for a second click instead of a confirm dialog, which
// popups can't show everywhere: the first turns the button red and has it ask
// "Delete?" for a few seconds.
let armed = false;
let disarm;
function resetDelete() {
  armed = false;
  clearTimeout(disarm);
  $("delete").classList.remove("armed");
  $("save").textContent = t(bookmark ? "saveChanges" : "save");
  label($("delete"), t("delete"));
}
$("delete").addEventListener("click", async () => {
  if (!armed) {
    armed = true;
    $("delete").classList.add("armed");
    $("save").textContent = t("save"); // the short form: makes room for the question
    label($("delete"), t("deleteConfirm"));
    disarm = setTimeout(resetDelete, 4000);
    return;
  }
  clearTimeout(disarm);
  busy(true);
  try {
    await anchor.request("DELETE", `/bookmarks/${bookmark.id}`, { space: spaceParam() });
    fill(null);
    mark("");
    done(t("deleted"));
  } catch (err) {
    show(err.message, true);
  } finally {
    busy(false);
  }
});

// mark sets the toolbar badge on this tab: ✓ once saved, in green so it
// stands out from the blue icon.
function mark(text) {
  if (!tab || tab.id < 0) return;
  chrome.action.setBadgeBackgroundColor({ tabId: tab.id, color: "#16a34a" });
  chrome.action.setBadgeText({ tabId: tab.id, text });
}

function busy(on) {
  for (const el of $("form").elements) el.disabled = on;
  document.body.toggleAttribute("aria-busy", on);
}

// show puts a message above the form: blue for information, red for an error.
function show(text, error) {
  const m = $("message");
  m.textContent = text;
  m.classList.toggle("error", !!error);
  m.hidden = false;
}

// done says in green, beside the name, that something was saved, archived or
// deleted, for a few seconds. There it doesn't push the form down, which would
// move the buttons from under the pointer.
let doneTimer;
function done(text) {
  clearTimeout(doneTimer);
  $("state").textContent = text;
  $("state").classList.add("ok");
  $("state").hidden = false;
  doneTimer = setTimeout(showState, 3000);
}

function hideMessage() {
  $("message").hidden = true;
}

// welcome: not connected yet, which is no error.
function welcome() {
  $("welcome").hidden = false;
  $("connect").hidden = false;
}

// off: the connection doesn't work; point to settings.
function off(text) {
  show(text, true);
  $("connect").hidden = false;
}
