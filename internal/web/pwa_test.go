package web

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestManifest(t *testing.T) {
	e := newEnv(t)
	anon := e.client()
	for accent := range iconColours {
		for _, lang := range []string{"en", "nl", "xx"} {
			code, body, _ := anon.get("/app.webmanifest?accent=" + accent + "&lang=" + lang + "&theme=light")
			if code != http.StatusOK {
				t.Fatalf("%s %s: %d", accent, lang, code)
			}
			var m struct {
				ID          string         `json:"id"`
				StartURL    string         `json:"start_url"`
				Scope       string         `json:"scope"`
				Display     string         `json:"display"`
				Name        string         `json:"name"`
				ShortName   string         `json:"short_name"`
				Description string         `json:"description"`
				ThemeColor  string         `json:"theme_color"`
				Icons       []manifestIcon `json:"icons"`
				ShareTarget struct {
					Action string `json:"action"`
					Method string `json:"method"`
				} `json:"share_target"`
			}
			if err := json.Unmarshal([]byte(body), &m); err != nil {
				t.Fatalf("%s %s: %v\n%s", accent, lang, err, body)
			}
			if m.ID != "/" || m.StartURL != "/" || m.Scope != "/" || m.Display != "standalone" || m.Name != "Anchor" ||
				m.ShortName == "" || m.Description == "" || m.ThemeColor != pageBackgrounds[accent][0] {
				t.Fatalf("%s %s: %+v", accent, lang, m)
			}
			if m.ShareTarget.Action != "/bookmarks/new" || m.ShareTarget.Method != "GET" {
				t.Fatalf("share target: %+v", m.ShareTarget)
			}
			var maskable, png512 bool
			for _, ic := range m.Icons {
				maskable = maskable || ic.Purpose == "maskable"
				png512 = png512 || ic.Sizes == "512x512" && ic.Type == "image/png"
				if code, _, _ := anon.get(ic.Src); code != http.StatusOK {
					t.Fatalf("icon %s: %d", ic.Src, code)
				}
			}
			if !maskable || !png512 {
				t.Fatalf("%s: icons %+v", accent, m.Icons)
			}
			if lang == "nl" && !strings.Contains(m.Description, "bladwijzers") {
				t.Fatalf("description not translated: %q", m.Description)
			}
		}
	}
	// The dark theme gets the dark background for Android's system bars.
	if _, body, _ := anon.get("/app.webmanifest?accent=terracotta&theme=dark"); !strings.Contains(body, `"theme_color":"#140b08"`) ||
		!strings.Contains(body, `"background_color":"#140b08"`) {
		t.Fatalf("dark manifest:\n%s", body)
	}
	// System gets the dark background too: the bar can't follow the phone.
	if _, body, _ := anon.get("/app.webmanifest?accent=ocean&theme=system"); !strings.Contains(body, `"theme_color":"#040f16"`) {
		t.Fatalf("system manifest isn't dark:\n%s", body)
	}
	// It's built in Go, so a deploy can change it without a new asset version.
	if res, err := http.Get(e.srv.URL + "/app.webmanifest?accent=ocean"); err != nil || res.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("manifest should be revalidated: %v %v", err, res.Header)
	}
	if code, _, _ := anon.get("/app.webmanifest?accent=pink"); code != http.StatusNotFound {
		t.Fatalf("unknown accent: %d", code)
	}
}

// Adding an accent can't forget its PNG icons: run static/icons/generate.sh.
func TestEveryAccentHasItsIcons(t *testing.T) {
	for accent := range iconColours {
		for _, f := range []string{"icon-" + accent + "-192", "icon-" + accent + "-512",
			"maskable-" + accent + "-192", "maskable-" + accent + "-512", "apple-touch-" + accent} {
			if _, err := fs.Stat(assets, "static/icons/"+f+".png"); err != nil {
				t.Errorf("missing static/icons/%s.png", f)
			}
		}
	}
}

func TestServiceWorker(t *testing.T) {
	e := newEnv(t)
	res, err := http.Get(e.srv.URL + "/sw.js")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	body := string(b)
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/javascript") ||
		res.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("sw.js: %d %v", res.StatusCode, res.Header)
	}
	if !strings.Contains(body, `"`+assetVersion+`"`) || strings.Contains(body, "__") {
		t.Fatalf("sw.js not filled in:\n%s", body)
	}
	if !strings.Contains(body, `"/offline"`) || !strings.Contains(body, assetURL("style.css")) || !strings.Contains(body, `"/static/halftone.svg"`) {
		t.Fatal("sw.js doesn't cache the offline page, the stylesheet and the halftone")
	}
	// Every file it caches exists, or installing the worker fails.
	c := e.client()
	for _, u := range precache {
		if code, _, _ := c.get(u); code != http.StatusOK {
			t.Errorf("precached %s: %d", u, code)
		}
	}
}

func TestOfflinePageHasNoUserData(t *testing.T) {
	e := newEnv(t)
	c := e.admin()
	code, body, _ := c.get("/offline")
	if code != http.StatusOK || !strings.Contains(body, "Anchor needs a connection") {
		t.Fatalf("offline page: %d", code)
	}
	if strings.Contains(body, "root") || strings.Contains(body, `class="top"`) {
		t.Fatal("offline page shows the signed-in user")
	}
}

func TestHeadTags(t *testing.T) {
	e := newEnv(t)
	c := e.admin()
	_, body, _ := c.get("/")
	for _, want := range []string{
		`<link rel="manifest" href="/app.webmanifest?accent=ocean&amp;lang=en&amp;theme=system">`,
		`<link rel="apple-touch-icon" href="/static/icons/apple-touch-ocean.png?v=`,
		`<meta name="theme-color" content="#0369a1" media="(prefers-color-scheme: light)">`,
		`<meta name="theme-color" content="#38bdf8" media="(prefers-color-scheme: dark)">`,
		`viewport-fit=cover`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
	c.post("/settings/appearance", url.Values{"accent": {"rose"}, "theme": {"dark"}})
	if _, body, _ := c.get("/"); !strings.Contains(body, `<meta name="theme-color" content="#fb7185">`) {
		t.Error("dark theme should have one dark theme colour")
	}
}

// Computers get the accent for the browser's window, phones and tablets the
// page background for their system bars.
func TestThemeColorByDevice(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct{ name, ua, light, dark string }{
		{"Windows", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36", "#1d4ed8", "#60a5fa"},
		{"Android phone", "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36", "#f1f3fa", "#080d16"},
		{"Android tablet", "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36", "#f1f3fa", "#080d16"},
		{"iPhone", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Mobile/15E148 Safari/604.1", "#f1f3fa", "#080d16"},
	} {
		req, _ := http.NewRequest("GET", e.srv.URL+"/login", nil)
		req.Header.Set("User-Agent", tc.ua)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		for _, want := range []string{
			`<meta name="theme-color" content="` + tc.light + `" media="(prefers-color-scheme: light)">`,
			`<meta name="theme-color" content="` + tc.dark + `" media="(prefers-color-scheme: dark)">`,
		} {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s: missing %s", tc.name, want)
			}
		}
	}
}

func TestShareTarget(t *testing.T) {
	e := newEnv(t)
	c := e.admin()
	for _, tc := range []struct{ query, url, desc string }{
		{"text=" + url.QueryEscape("Look at this https://example.com/a?b=1"), "https://example.com/a?b=1", "Look at this"},
		{"url=" + url.QueryEscape("https://example.com/b") + "&title=Bee&text=Bee", "https://example.com/b", ""},
		{"text=" + url.QueryEscape("just some words"), "", "just some words"},
	} {
		code, body, _ := c.get("/bookmarks/new?" + tc.query)
		if code != http.StatusOK {
			t.Fatalf("%s: %d", tc.query, code)
		}
		if !strings.Contains(body, `name="url" value="`+strings.ReplaceAll(tc.url, "&", "&amp;")+`"`) {
			t.Errorf("%s: url isn't %q", tc.query, tc.url)
		}
		if !strings.Contains(body, `maxlength="10000">`+tc.desc+`</textarea>`) {
			t.Errorf("%s: description isn't %q", tc.query, tc.desc)
		}
	}
	// A link that's already saved goes to its edit page.
	c.post("/bookmarks", url.Values{"url": {"https://example.com/saved"}})
	if code, _, loc := c.get("/bookmarks/new?text=" + url.QueryEscape("see https://example.com/saved")); code != http.StatusSeeOther || !strings.HasSuffix(loc, "?dup=1") {
		t.Fatalf("shared saved link: %d %q", code, loc)
	}
}
