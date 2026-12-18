package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/marcelhoffs/anchor/internal/i18n"
	"github.com/marcelhoffs/anchor/internal/store"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const (
	defaultBrandName = "Anchor"
	maxBrandName     = 40        // bytes
	maxLogo          = 256 << 10 // 256 KiB
	logoPath         = "/brand/logo"
)

// brand is how an admin dressed this Anchor up: the name and logo in the
// top left, and optionally an accent colour and theme for everyone.
type brand struct {
	Name     string // never empty: defaultBrandName unless changed
	HideName bool   // the logo alone in the top left; the tab title keeps the name
	LogoURL  string // "" without a logo of its own; versioned by content
	Accent   string // "" lets each user choose
	Theme    string // "" lets each user choose
	logo     []byte
	logoType string // image/png or image/svg+xml
}

// brand is the instance's branding, read from the database once and kept
// until an admin changes it.
func (s *Server) brand(ctx context.Context) *brand {
	if b := s.branding.Load(); b != nil {
		return b
	}
	b, err := s.loadBrand(ctx)
	if err != nil {
		s.log.Error("read branding", "err", err)
		return &brand{Name: defaultBrandName}
	}
	s.branding.Store(b)
	return b
}

func (s *Server) loadBrand(ctx context.Context) (*brand, error) {
	b := &brand{}
	for key, dst := range map[string]*string{
		store.SettingBrandName: &b.Name, store.SettingBrandAccent: &b.Accent, store.SettingBrandTheme: &b.Theme,
	} {
		v, err := s.store.InstanceSetting(ctx, key, "")
		if err != nil {
			return nil, err
		}
		*dst = v
	}
	if b.Name == "" {
		b.Name = defaultBrandName
	}
	hide, err := s.store.InstanceSetting(ctx, store.SettingBrandHide, "")
	if err != nil {
		return nil, err
	}
	b.HideName = hide == "true"
	if !slices.Contains(store.Accents, b.Accent) {
		b.Accent = ""
	}
	if !slices.Contains(store.Themes, b.Theme) {
		b.Theme = ""
	}
	// The logo is kept as a data URL: data:<type>;base64,<bytes>.
	v, err := s.store.InstanceSetting(ctx, store.SettingBrandLogo, "")
	if err != nil {
		return nil, err
	}
	if typ, enc, ok := strings.Cut(strings.TrimPrefix(v, "data:"), ";base64,"); ok {
		if raw, err := base64.StdEncoding.DecodeString(enc); err == nil {
			b.logo, b.logoType = raw, typ
			sum := sha256.Sum256(raw)
			b.LogoURL = logoPath + "?v=" + hex.EncodeToString(sum[:6])
		}
	}
	return b, nil
}

// prefs applies the admin's accent colour and theme, if any, over a user's.
func (b *brand) prefs(p store.Settings) store.Settings {
	if b.Accent != "" {
		p.Accent = b.Accent
	}
	if b.Theme != "" {
		p.Theme = b.Theme
	}
	return p
}

// brandLogo serves the uploaded logo, to everyone: the sign-in page shows it.
func (s *Server) brandLogo(w http.ResponseWriter, r *http.Request) {
	b := s.brand(r.Context())
	if b.logo == nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", b.logoType)
	// Opened on its own, an SVG is a document: it may run nothing.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	if r.URL.Query().Get("v") != "" {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	w.Write(b.logo)
}

var brandingNotices = map[string]i18n.Msg{
	"saved":       i18n.M("Branding saved."),
	"logo-remove": i18n.M("Logo removed."),
}

func (s *Server) adminBranding(w http.ResponseWriter, r *http.Request) {
	s.renderAdminBranding(w, r, http.StatusOK, data{"Notice": brandingNotices[r.URL.Query().Get("done")]})
}

func (s *Server) renderAdminBranding(w http.ResponseWriter, r *http.Request, status int, d data) {
	l := langOf(r)
	d["AdminTab"] = "branding"
	anyone := choice{"", l.T("User choice")}
	// User choice first, then the colours by name in the reader's language.
	accents := choices(l, store.Accents, accentLabels)
	c := collate.New(language.Make(string(l)))
	slices.SortFunc(accents, func(a, b choice) int { return c.CompareString(a.Label, b.Label) })
	d["Accents"] = append([]choice{anyone}, accents...)
	d["Themes"] = []choice{anyone, {"system", l.T("System")}, {"light", l.T("Light")}, {"dark", l.T("Dark")}}
	d["MaxLogoKB"] = maxLogo >> 10
	s.render(w, r, status, "admin_branding", d)
}

var errLogoType = errors.New("not a PNG or SVG")

// checkLogo returns the logo's content type: PNG or SVG. Any size will do:
// the page scales it to the height of Anchor's own logo.
func checkLogo(b []byte) (string, error) {
	if bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
		if _, err := png.DecodeConfig(bytes.NewReader(b)); err != nil {
			return "", errLogoType
		}
		return "image/png", nil
	}
	// An SVG is XML whose first element is <svg>.
	dec := xml.NewDecoder(bytes.NewReader(b))
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", errLogoType
		}
		if el, ok := tok.(xml.StartElement); ok {
			if el.Name.Local == "svg" {
				return "image/svg+xml", nil
			}
			return "", errLogoType
		}
	}
}

func (s *Server) adminSaveBranding(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fail := func(msg i18n.Msg) {
		s.renderAdminBranding(w, r, http.StatusUnprocessableEntity, data{"Error": msg})
	}
	// The form is multipart; reading it can fail when it's too large.
	if err := r.ParseMultipartForm(maxFormBody); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(i18n.M("The logo is larger than %d KB.", maxLogo>>10))
			return
		}
		fail(i18n.M("Couldn't read that file. Try uploading it again."))
		return
	}
	settings := map[string]string{}
	name := truncate(strings.Join(strings.Fields(r.PostFormValue("name")), " "), maxBrandName)
	settings[store.SettingBrandName] = name
	settings[store.SettingBrandHide] = strconv.FormatBool(r.PostFormValue("show_name") == "")
	accent := r.PostFormValue("accent")
	if accent != "" && !slices.Contains(store.Accents, accent) {
		fail(i18n.M("Unknown accent colour."))
		return
	}
	settings[store.SettingBrandAccent] = accent
	theme := r.PostFormValue("theme")
	if theme != "" && !slices.Contains(store.Themes, theme) {
		fail(i18n.M("Unknown theme."))
		return
	}
	settings[store.SettingBrandTheme] = theme

	if f, _, err := r.FormFile("logo"); err == nil {
		defer f.Close()
		raw, err := io.ReadAll(io.LimitReader(f, maxLogo+1))
		if err != nil {
			fail(i18n.M("Couldn't read that file. Try uploading it again."))
			return
		}
		if len(raw) > maxLogo {
			fail(i18n.M("The logo is larger than %d KB.", maxLogo>>10))
			return
		}
		typ, err := checkLogo(raw)
		if err != nil {
			fail(i18n.M("The logo must be a PNG or SVG file."))
			return
		}
		settings[store.SettingBrandLogo] = "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(raw)
	}
	for k, v := range settings {
		if err := s.store.SetInstanceSetting(ctx, k, v); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	s.branding.Store(nil)
	http.Redirect(w, r, "/admin/branding?done=saved", http.StatusSeeOther)
}

func (s *Server) adminRemoveLogo(w http.ResponseWriter, r *http.Request) {
	if err := s.store.SetInstanceSetting(r.Context(), store.SettingBrandLogo, ""); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.branding.Store(nil)
	http.Redirect(w, r, "/admin/branding?done=logo-remove", http.StatusSeeOther)
}
