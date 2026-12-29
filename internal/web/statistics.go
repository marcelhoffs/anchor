package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/marcelhoffs/anchor/internal/i18n"
	"github.com/marcelhoffs/anchor/internal/store"
)

// Statistics are private: every handler here answers for the signed-in user
// only, and there is no admin page for them.

// openBookmark notes that the user opened a bookmark (opens.js).
func (s *Server) openBookmark(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		s.notFound(w, r)
		return
	}
	// A page from before they were turned off may still send this.
	if currentUser(r).Settings.Statistics == "on" {
		sc, ok := s.bookmarkScope(w, r, id)
		if !ok {
			return
		}
		offset, _ := strconv.Atoi(r.PostFormValue("offset"))
		if !s.storeError(w, r, s.store.RecordOpen(r.Context(), sc, id, offset)) {
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// statBar is one bar of the chart. SVG attributes carry the sizes, as the
// Content-Security-Policy allows no inline styles.
type statBar struct {
	Tip string
	Y   string // where the bar starts, from the top
}

// statRow is a bookmark or tag in a list with bars.
type statRow struct {
	store.OpenedBookmark
	Tag  store.OpenedTag
	URL  string
	Last string
	N    int
	X    string // how far the full-width bar is moved left
}

type statCell struct {
	Tip   string
	Level int // 0 to 4
}

type statDay struct {
	Name  string
	Cells []statCell
}

// spaceLink is a space with the number of forgotten bookmarks in it.
type spaceLink struct {
	Name, URL string
	N         int
}

// tagsShown is how many tags show their bookmarks before "Show all".
const tagsShown = 8

func (s *Server) statistics(w http.ResponseWriter, r *http.Request) {
	u, l, q := currentUser(r), langOf(r), r.URL.Query()
	if u.Settings.Statistics != "on" {
		http.Redirect(w, r, "/settings/statistics", http.StatusSeeOther)
		return
	}
	periods := []choice{
		{string(store.PeriodWeek), l.T("Last 7 days")}, {string(store.PeriodMonth), l.T("Last 30 days")},
		{string(store.PeriodYear), l.T("Last 12 months")}, {string(store.PeriodAll), l.T("All time")},
	}
	period := string(store.PeriodMonth)
	for _, p := range periods {
		if p.Value == q.Get("period") {
			period = p.Value
		}
	}
	// "in", not "space": that one switches the space the session is in (loadScope).
	spaces, in, space := []choice{{"", l.T("All spaces")}}, "", int64(0)
	if shared := currentNav(r).Spaces; len(shared) > 0 {
		own, err := s.store.PersonalScope(r.Context(), u.ID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		spaces = append(spaces, choice{strconv.FormatInt(own.SpaceID(), 10), l.T("Personal")})
		for _, sp := range shared {
			spaces = append(spaces, choice{strconv.FormatInt(sp.ID, 10), sp.Name})
		}
		for _, c := range spaces[1:] {
			if c.Value == q.Get("in") {
				in = c.Value
				space, _ = strconv.ParseInt(in, 10, 64)
			}
		}
	}
	st, err := s.store.Statistics(r.Context(), u.ID, space, store.Period(period))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	saved, err := s.store.Collection(r.Context(), u.ID, space)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	perTag := statTags(saved.Tags)
	shown := min(len(perTag), tagsShown)
	if len(perTag) == shown+1 { // no fold for just one
		shown++
	}
	d := data{"Stats": st, "Saved": saved, "PerTag": perTag[:shown], "MoreTags": perTag[shown:], "Periods": periods, "Period": period, "StatSpaces": spaces, "In": in}
	if st.Total > 0 {
		statChart(l, st, d)
		statWeek(l, st, d)
		d["Top"], d["TopTags"] = statTop(l, st), statTags(st.Tags)
	}
	var links []spaceLink
	forgotten := 0
	for _, c := range st.ForgottenIn {
		name := c.Space
		if name == "" {
			name = l.T("Personal")
		}
		links = append(links, spaceLink{name, listURL(c.SpaceID, "!forgotten"), c.N})
		forgotten += c.N
	}
	d["ForgottenLinks"], d["ForgottenTotal"] = links, forgotten
	s.render(w, r, http.StatusOK, "statistics", d)
}

func percent(part, whole int) string {
	return fmt.Sprintf("%.1f%%", 100*float64(part)/float64(whole))
}

// axisTop is a round number at or above n, at least 5.
func axisTop(n int) int {
	step := 5
	for i := 0; n > 10*step; i++ {
		step *= []int{2, 5}[i%2]
	}
	return max(5, (n+step-1)/step*step)
}

func openedText(l i18n.Lang, when string, n int) string {
	return l.N(n, "%s: %d opened", "%s: %d opened", when, n)
}

func statChart(l i18n.Lang, st store.Statistics, d data) {
	name := func(t time.Time) string { return dateText(l, t, false) }
	switch st.Unit {
	case store.UnitMonth:
		name = func(t time.Time) string { return fmt.Sprintf("%s %d", months[l][t.Month()-1], t.Year()) }
	case store.UnitYear:
		name = func(t time.Time) string { return strconv.Itoa(t.Year()) }
	}
	best := 0
	for i, c := range st.Chart {
		if c.N > st.Chart[best].N {
			best = i
		}
	}
	peak := st.Chart[best]
	top := axisTop(peak.N)
	bars := make([]statBar, len(st.Chart))
	for i, c := range st.Chart {
		bars[i] = statBar{openedText(l, name(c.Start), c.N), percent(top-c.N, top)}
	}
	// Every bar gets its name while there are few; otherwise four do.
	n := len(bars)
	marks := []int{0, n / 3, 2 * n / 3, n - 1}
	if n <= 7 {
		marks = marks[:0]
		for i := range n {
			marks = append(marks, i)
		}
	}
	labels := make([]string, n) // one place under each bar, most of them empty
	for _, i := range marks {
		text := name(st.Chart[i].Start)
		if st.Unit == store.UnitDay && n <= 7 {
			text = shortWeekdays[l][(int(st.Chart[i].Start.Weekday())+6)%7]
		}
		if st.Unit == store.UnitMonth {
			text = months[l][st.Chart[i].Start.Month()-1]
		}
		labels[i] = text
	}
	d["Bars"], d["AxisTop"], d["AxisLabels"], d["AxisEach"] = bars, top, labels, n <= 7
	if st.Unit == store.UnitDay {
		day := weekdays[l][(int(peak.Start.Weekday())+6)%7]
		d["Busiest"] = i18n.M("Busiest on %s %s, with %d", day, name(peak.Start), peak.N)
	} else {
		d["Busiest"] = i18n.M("Busiest in %s, with %d", name(peak.Start), peak.N)
	}
	if st.HasBefore {
		switch diff := st.Total - st.Before; {
		case diff > 0:
			d["Compared"] = i18n.M("%d more than in the period before", diff)
		case diff < 0:
			d["Compared"] = i18n.M("%d fewer than in the period before", -diff)
		default:
			d["Compared"] = i18n.M("as many as in the period before")
		}
	}
}

func statWeek(l i18n.Lang, st store.Statistics, d data) {
	most, day, slot := 0, 0, 0
	for i, hours := range st.Week {
		for j, n := range hours {
			if n > most {
				most, day, slot = n, i, j
			}
		}
	}
	hours := func(j int) (string, string) { return fmt.Sprintf("%02d:00", 2*j), fmt.Sprintf("%02d:00", 2*j+2) }
	week := make([]statDay, 7)
	for i, counts := range st.Week {
		week[i].Name = shortWeekdays[l][i]
		for j, n := range counts {
			from, to := hours(j)
			c := statCell{Tip: openedText(l, weekdays[l][i]+" "+from+"–"+to, n)}
			if n > 0 {
				c.Level = (4*n + most - 1) / most // 1 to 4
			}
			week[i].Cells = append(week[i].Cells, c)
		}
	}
	from, to := hours(slot)
	d["Week"], d["WeekPeak"] = week, i18n.M("Most often on %s between %s and %s.", weekdays[l][day], from, to)
}

func statTop(l i18n.Lang, st store.Statistics) []statRow {
	out := make([]statRow, len(st.Top))
	for i, b := range st.Top {
		out[i] = statRow{OpenedBookmark: b, Last: lastOpened(l, b.Last, st.Now), N: b.Opens, X: "-" + percent(st.Top[0].Opens-b.Opens, st.Top[0].Opens)}
	}
	return out
}

func statTags(tags []store.OpenedTag) []statRow {
	out := make([]statRow, len(tags))
	for i, t := range tags {
		out[i] = statRow{Tag: t, URL: tagURL(t.SpaceID, t.Name), N: t.Count, X: "-" + percent(tags[0].Count-t.Count, tags[0].Count)}
	}
	return out
}

// lastOpened is how many days ago t was, both on the user's clock.
func lastOpened(l i18n.Lang, t, now time.Time) string {
	switch days := int(now.Truncate(24*time.Hour).Sub(t.Truncate(24*time.Hour)).Hours() / 24); {
	case days <= 0:
		return l.T("opened today")
	case days == 1:
		return l.T("opened yesterday")
	case days < 30:
		return l.N(days, "opened %d day ago", "opened %d days ago")
	}
	return l.T("opened on %s", dateText(l, t, t.Year() != now.Year()))
}

func (s *Server) statisticsSettings(w http.ResponseWriter, r *http.Request) {
	since, err := s.store.FirstOpen(r.Context(), currentUser(r).ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "settings_statistics", data{
		"Tab": "statistics", "Since": since, "Notice": settingsNotices[r.URL.Query().Get("done")],
	})
}

func (s *Server) saveStatistics(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	st := u.Settings
	st.Statistics = "off"
	if r.PostFormValue("statistics") != "" { // an unticked checkbox isn't sent at all
		st.Statistics = "on"
		if u.Settings.Statistics == "off" {
			st.StatisticsSince = time.Now().Unix()
		}
	}
	if err := s.store.SaveSettings(r.Context(), u.ID, st); err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/settings/statistics?"+url.Values{"done": {"statistics-" + st.Statistics}}.Encode(), http.StatusSeeOther)
}

func (s *Server) clearStatistics(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ClearOpens(r.Context(), currentUser(r).ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/settings/statistics?done=statistics-clear", http.StatusSeeOther)
}
