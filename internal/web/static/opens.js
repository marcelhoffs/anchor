// Counts the bookmarks you open, for your own Statistics page. Links to a
// bookmark carry its id in data-open; a click, Enter or a middle click on one
// tells Anchor, which notes it with the time on your clock. The link itself
// goes straight to the site as always. The page only loads this script while
// your statistics are on (Settings › Statistics).
(function () {
  "use strict";

  if (!navigator.sendBeacon) return;

  function opened(e) {
    var link = e.target.closest("a[data-open]");
    if (!link || (e.type === "auxclick" && e.button !== 1)) return;
    navigator.sendBeacon("/bookmarks/" + link.dataset.open + "/open", new URLSearchParams({
      csrf: document.querySelector('meta[name="csrf-token"]').content,
      offset: -new Date().getTimezoneOffset()
    }));
  }

  document.addEventListener("click", opened);
  document.addEventListener("auxclick", opened);
})();
