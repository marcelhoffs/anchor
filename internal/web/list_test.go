package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/marcelhoffs/anchor/internal/i18n"
)

// A row shows its star, the day it was saved and its site without "www.".
func TestListRow(t *testing.T) {
	c := newEnv(t).admin()
	c.post("/bookmarks", url.Values{"url": {"https://www.sqlite.org/"}, "title": {"SQLite"}})
	_, body, _ := c.get("/")
	if !strings.Contains(body, `<span class="domain">sqlite.org</span>`) {
		t.Error("the site still has its www.")
	}
	if !strings.Contains(body, "<time datetime=") {
		t.Error("no saved date")
	}
	if strings.Contains(body, `class="bm-fav"`) {
		t.Error("a star on a bookmark that isn't a favourite")
	}
	c.post("/bookmarks", url.Values{"url": {"https://go.dev/"}, "title": {"Go"}, "favourite": {"1"}})
	if _, body, _ = c.get("/"); strings.Count(body, `class="bm-fav"`) != 1 {
		t.Error("the favourite has no star")
	}
}

func TestSavedDay(t *testing.T) {
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		lang i18n.Lang
		t    time.Time
		want string
	}{
		{"en", now.Add(-time.Hour), "Today"},
		{"en", now.Add(-10 * time.Hour), "Yesterday"}, // another year, still yesterday
		{"nl", now.Add(-10 * time.Hour), "Gisteren"},
		{"en", now.AddDate(0, 0, -2), "30 Dec 2025"},
		{"fr", now.AddDate(0, 0, 1), "2 janv."},
	} {
		if got := savedDay(c.lang, c.t, now); got != c.want {
			t.Errorf("savedDay(%s, %s) = %q, want %q", c.lang, c.t, got, c.want)
		}
	}
}

// The list's sort menu saves the setting and comes back to the same view. A
// search for words has none, as it's sorted by how well a bookmark matches.
func TestListSort(t *testing.T) {
	c := newEnv(t).admin()
	c.post("/bookmarks", url.Values{"url": {"https://a.example/"}, "title": {"Alpha"}})
	c.post("/bookmarks", url.Values{"url": {"https://b.example/"}, "title": {"Beta"}})
	alphaFirst := func(body string) bool { return strings.Index(body, ">Alpha<") < strings.Index(body, ">Beta<") }

	_, body, _ := c.get("/")
	if !strings.Contains(body, `id="sort-menu"`) || alphaFirst(body) {
		t.Fatal("want a sort menu and the newest first")
	}
	if code, _, loc := c.post("/settings/sort", url.Values{"sort": {"title"}, "next": {"/?space=1&q=%21untagged"}}); code != http.StatusSeeOther || loc != "/?space=1&q=%21untagged" {
		t.Fatalf("sort: %d %q", code, loc)
	}
	if _, body, _ = c.get("/"); !alphaFirst(body) {
		t.Error("not sorted by title")
	}
	c.post("/settings/sort", url.Values{"sort": {"title-desc"}})
	if _, body, _ = c.get("/"); alphaFirst(body) || !strings.Contains(body, `value="title-desc" aria-current="true"`) {
		t.Error("not sorted by title, Z–A")
	}
	if _, settings, _ := c.get("/settings"); !strings.Contains(settings, `value="title-desc" checked`) || !strings.Contains(settings, `value="oldest"`) {
		t.Error("the settings don't have the same order")
	}
	if _, body, _ = c.get("/?q=example"); !strings.Contains(body, ">Alpha<") || strings.Contains(body, `id="sort-menu"`) {
		t.Error("a sort menu on a search for words")
	}
	if code, _, _ := c.post("/settings/sort", url.Values{"sort": {"random"}}); code != http.StatusUnprocessableEntity {
		t.Errorf("unknown order: %d", code)
	}
	if _, _, loc := c.post("/settings/sort", url.Values{"sort": {"newest"}, "next": {"https://evil.example/"}}); loc != "/" {
		t.Errorf("sent off-site: %q", loc)
	}
}
