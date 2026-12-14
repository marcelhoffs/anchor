package web

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// postBranding sends the branding form, with a logo file if one is given.
func (c *client) postBranding(fields url.Values, logoName string, logo []byte) (int, string) {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("csrf", c.csrf())
	for k, vs := range fields {
		for _, v := range vs {
			mw.WriteField(k, v)
		}
	}
	if logo != nil {
		fw, _ := mw.CreateFormFile("logo", logoName)
		fw.Write(logo)
	}
	mw.Close()
	req, _ := http.NewRequest(http.MethodPost, c.e.srv.URL+"/admin/branding", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func pngOf(w, h int) []byte {
	var buf bytes.Buffer
	png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h)))
	return buf.Bytes()
}

func TestBranding(t *testing.T) {
	e := newEnv(t)
	e.user("alice")
	alice := e.login("alice")
	root := e.admin()

	if code, _, _ := alice.get("/admin/branding"); code != http.StatusNotFound {
		t.Fatalf("non-admin reached branding: %d", code)
	}
	if code, _, _ := e.client().get(logoPath); code != http.StatusNotFound {
		t.Fatalf("logo before any upload: %d", code)
	}

	// Wrong logos are refused, and change nothing.
	for _, tc := range []struct {
		name string
		file []byte
		want string
	}{
		{"broken.png", pngOf(10, 10)[:20], "PNG or SVG"},
		{"logo.gif", []byte("GIF89a..."), "PNG or SVG"},
		{"page.svg", []byte(`<html><svg/></html>`), "PNG or SVG"},
		{"big.svg", []byte(`<svg>` + strings.Repeat(" ", maxLogo) + `</svg>`), "larger than 256 KB"},
	} {
		code, body := root.postBranding(url.Values{"name": {"Acme"}}, tc.name, tc.file)
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, tc.want) {
			t.Errorf("%s: %d, want 422 with %q", tc.name, code, tc.want)
		}
	}
	if _, body, _ := alice.get("/"); strings.Contains(body, "Acme") {
		t.Fatal("a refused form still saved the name")
	}

	// A good PNG, a name, and an accent and theme for everyone.
	code, _ := root.postBranding(url.Values{"name": {"  Acme   Links "}, "show_name": {"1"}, "accent": {"rose"}, "theme": {"dark"}}, "logo.png", pngOf(300, 80))
	if code != http.StatusSeeOther {
		t.Fatalf("save branding: %d", code)
	}
	_, body, _ := alice.get("/")
	if !strings.Contains(body, `<span class="brand-name">Acme Links</span>`) || !strings.Contains(body, `· Acme Links</title>`) {
		t.Fatal("name not in the top left or the tab title")
	}
	if !strings.Contains(body, `data-accent="rose" data-theme="dark"`) {
		t.Fatal("admin's accent and theme not applied")
	}
	i := strings.Index(body, `src="/brand/logo?v=`)
	if i < 0 {
		t.Fatal("logo not in the top left")
	}
	src := body[i+5 : i+5+strings.IndexByte(body[i+5:], '"')]
	anon := e.client()
	res, err := anon.http.Get(e.srv.URL + src)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/png" ||
		!strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("logo: %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if _, body, _ := anon.get("/login"); !strings.Contains(body, src) || !strings.Contains(body, "Acme Links") {
		t.Fatal("sign-in page lacks the branding")
	}
	if _, body, _ := alice.get("/settings"); !strings.Contains(body, "Your admin set the accent colour") || strings.Contains(body, `name="accent"`) {
		t.Fatal("settings still offer the accent the admin set")
	}

	// Without the name, the logo stands alone; the tab title keeps the name.
	root.postBranding(url.Values{"name": {"Acme Links"}}, "", nil)
	_, body, _ = alice.get("/")
	if strings.Contains(body, `class="brand-name"`) || !strings.Contains(body, `aria-label="Acme Links"`) || !strings.Contains(body, `· Acme Links</title>`) {
		t.Fatal("hidden name still in the top left, or gone from the link's label or the tab")
	}

	// Saving without a file keeps the logo; an empty name and choices undo the rest.
	root.postBranding(url.Values{"name": {""}, "show_name": {"1"}, "accent": {""}, "theme": {""}}, "", nil)
	_, body, _ = alice.get("/")
	if !strings.Contains(body, src) || !strings.Contains(body, `<span class="brand-name">Anchor</span>`) || strings.Contains(body, `data-accent="rose"`) {
		t.Fatal("saving without a file lost the logo, or the name and accent stayed")
	}
	if code, body := root.postBranding(url.Values{"accent": {"neon"}}, "", nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Unknown accent") {
		t.Fatalf("unknown accent: %d", code)
	}

	// An SVG replaces it; removing it brings Anchor's back.
	root.postBranding(nil, "logo.svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"/>`))
	res, err = anon.http.Get(e.srv.URL + logoPath)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.Header.Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("SVG logo served as %q", res.Header.Get("Content-Type"))
	}
	if code, _, _ := root.post("/admin/branding/logo/delete", nil); code != http.StatusSeeOther {
		t.Fatalf("remove logo: %d", code)
	}
	if _, body, _ := alice.get("/"); strings.Contains(body, "/brand/logo") || !strings.Contains(body, `class="brand-mark"`) {
		t.Fatal("Anchor's logo isn't back")
	}
}
