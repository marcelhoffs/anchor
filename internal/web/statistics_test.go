package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/marcelhoffs/anchor/internal/store"
)

func TestStatisticsPage(t *testing.T) {
	e := newEnv(t)
	admin := e.admin()
	e.user("alice")
	c := e.login("alice")
	c.post("/bookmarks", url.Values{"url": {"https://go.dev/"}, "title": {"Go site"}})
	opens := func() (n int) {
		e.db.R.QueryRow("SELECT count(*) FROM bookmark_opens").Scan(&n)
		return n
	}

	_, body, _ := c.get("/")
	for _, want := range []string{`data-open="1"`, `/static/opens.js`, `href="/statistics"`} {
		if !strings.Contains(body, want) {
			t.Errorf("list lacks %s", want)
		}
	}
	if _, body, _ := c.get("/statistics"); !strings.Contains(body, "Nothing counted yet") || !strings.Contains(body, "Latest added") || !strings.Contains(body, "Go site") {
		t.Error("no empty state, or no collection next to it")
	}
	if code, _, _ := c.post("/bookmarks/1/open", url.Values{"offset": {"60"}}); code != http.StatusNoContent || opens() != 1 {
		t.Fatalf("open: %d, %d counted", code, opens())
	}
	if _, body, _ := c.get("/statistics"); !strings.Contains(body, "Go site") || !strings.Contains(body, "opened today") || strings.Contains(body, "style=") {
		t.Error("the opened bookmark isn't on the page, or it has inline styles")
	}

	// Private: not even for an admin, who can't open her bookmark either.
	if _, body, _ := admin.get("/statistics"); strings.Contains(body, "Go site") || !strings.Contains(body, "Nothing counted yet") {
		t.Error("the admin sees alice's statistics")
	}
	own, _ := e.store.PersonalScope(context.Background(), e.userID("alice"))
	if _, body, _ := admin.get("/statistics?in=" + itoa(own.SpaceID())); strings.Contains(body, "Go site") {
		t.Error("the admin sees alice's statistics by naming her space")
	}
	if code, _, _ := admin.post("/bookmarks/1/open", nil); code != http.StatusNotFound || opens() != 1 {
		t.Errorf("opened someone else's bookmark: %d", code)
	}

	// Off: nothing in the menu, no script, nothing counted.
	if _, _, loc := c.post("/settings/statistics", nil); loc != "/settings/statistics?done=statistics-off" {
		t.Fatalf("off: %s", loc)
	}
	_, body, _ = c.get("/")
	if strings.Contains(body, "/static/opens.js") || strings.Contains(body, `href="/statistics"`) {
		t.Error("statistics are off but still in the page")
	}
	if code, _, _ := c.post("/bookmarks/1/open", nil); code != http.StatusNoContent || opens() != 1 {
		t.Errorf("counted while off: %d, %d", code, opens())
	}
	if code, _, loc := c.get("/statistics"); code != http.StatusSeeOther || loc != "/settings/statistics" {
		t.Errorf("page while off: %d %s", code, loc)
	}

	// Other settings leave it alone, and back on it notes since when.
	c.post("/settings/appearance", url.Values{"theme": {"dark"}})
	u, _ := e.store.UserByUsername(context.Background(), "alice")
	if u.Settings.Statistics != "off" {
		t.Error("saving the appearance turned statistics on")
	}
	c.post("/settings/statistics", url.Values{"statistics": {"1"}})
	u, _ = e.store.UserByUsername(context.Background(), "alice")
	if u.Settings.Statistics != "on" || u.Settings.StatisticsSince == 0 {
		t.Errorf("back on: %+v", u.Settings)
	}

	if _, _, loc := c.post("/settings/statistics/clear", nil); loc != "/settings/statistics?done=statistics-clear" || opens() != 0 {
		t.Errorf("clear: %s, %d left", loc, opens())
	}
	if (store.Settings{}).Normalized().Statistics != "on" {
		t.Error("statistics aren't on by default")
	}
}

// The page opens on the space the user is in, and shows another or all on request.
func TestStatisticsSpace(t *testing.T) {
	e := newEnv(t)
	e.user("alice")
	alice := e.userID("alice")
	team, err := e.store.CreateSpace(context.Background(), alice, "Team")
	if err != nil {
		t.Fatal(err)
	}
	own, _ := e.store.PersonalScope(context.Background(), alice)
	c := e.login("alice")
	c.post("/bookmarks", url.Values{"url": {"https://own.example/"}, "title": {"Own site"}})
	c.post("/bookmarks?space="+itoa(team.SpaceID()), url.Values{"url": {"https://team.example/"}, "title": {"Team site"}})
	check := func(path string, wantOwn, wantTeam bool) {
		t.Helper()
		_, body, _ := c.get(path)
		if strings.Contains(body, "Own site") != wantOwn || strings.Contains(body, "Team site") != wantTeam {
			t.Errorf("%s: wrong bookmarks", path)
		}
	}
	check("/statistics", true, false)
	check("/statistics?in="+itoa(team.SpaceID()), false, true)
	check("/statistics?in=", true, true)
	c.get("/?space=" + itoa(team.SpaceID()))
	check("/statistics", false, true)
	check("/statistics?in="+itoa(own.SpaceID()), true, false)
}

func TestAxisTop(t *testing.T) {
	for n, want := range map[int]int{0: 5, 3: 5, 13: 15, 50: 50, 51: 60, 120: 150, 1234: 1500} {
		if got := axisTop(n); got != want {
			t.Errorf("axisTop(%d) = %d, want %d", n, got, want)
		}
	}
}
