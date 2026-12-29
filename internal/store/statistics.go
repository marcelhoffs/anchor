package store

import (
	"context"
	"database/sql"
	"time"
)

// Statistics are about one person's own use: which bookmarks they opened
// from Anchor, and when. Every method here takes the user they're about, and
// only the spaces that user is in now count.

// Period is how far back statistics go.
type Period string

const (
	PeriodWeek  Period = "7d"
	PeriodMonth Period = "30d"
	PeriodYear  Period = "12m"
	PeriodAll   Period = "all"
)

const (
	topBookmarks   = 10
	topTags        = 6
	forgottenShown = 4

	// A bookmark counts as never opened once it's been saved, and opens have
	// been counted, for neverOpenedAfter; and as no longer opened when it
	// was opened at least stoppedMinOpens times, but not in stoppedAfter.
	neverOpenedAfter = 30 * 24 * time.Hour
	stoppedAfter     = 60 * 24 * time.Hour
	stoppedMinOpens  = 3
)

// maxUTCOffset is the furthest a clock is from UTC, in minutes.
const maxUTCOffset = 14 * 60

// RecordOpen notes that sc's user opened a bookmark in sc's space. Reading
// the space is enough: it changes nothing in it.
func (s *Store) RecordOpen(ctx context.Context, sc Scope, bookmarkID int64, utcOffset int) error {
	utcOffset = max(-maxUTCOffset, min(maxUTCOffset, utcOffset))
	return affected(s.w.ExecContext(ctx,
		`INSERT INTO bookmark_opens (user_id, bookmark_id, opened_at, utc_offset)
		 SELECT ?, id, ?, ? FROM bookmarks WHERE space_id = ? AND id = ?`,
		sc.userID, unix(s.now()), utcOffset, sc.spaceID, bookmarkID))
}

// ClearOpens forgets every bookmark the user opened.
func (s *Store) ClearOpens(ctx context.Context, userID int64) error {
	_, err := s.w.ExecContext(ctx, "DELETE FROM bookmark_opens WHERE user_id = ?", userID)
	return err
}

// FirstOpen is when the user first opened a bookmark, on their own clock;
// zero if nothing has been counted.
func (s *Store) FirstOpen(ctx context.Context, userID int64) (time.Time, error) {
	var at sql.NullInt64
	err := s.r.QueryRowContext(ctx, "SELECT min(opened_at + utc_offset * 60) FROM bookmark_opens WHERE user_id = ?", userID).Scan(&at)
	if err != nil || !at.Valid {
		return time.Time{}, err
	}
	return fromUnix(at.Int64), nil
}

// OpenedBookmark is a bookmark with how often the user opened it. Its times
// are on the user's clock.
type OpenedBookmark struct {
	Bookmark
	SpaceID int64
	Space   string // the shared space's name, or "" for the personal one
	Opens   int
	Last    time.Time // zero if never
}

// OpenedTag is a tag with how often the user opened a bookmark that has it.
type OpenedTag struct {
	Tag     // Count is the opens, or in a Collection the bookmarks
	SpaceID int64
	Space   string // as in OpenedBookmark
}

// OpenCount is the opens in one bar of the chart: a day, a month or a year,
// from Start.
type OpenCount struct {
	Start time.Time
	N     int
}

// Unit is what a bar of the chart stands for.
type Unit string

const (
	UnitDay   Unit = "day"
	UnitMonth Unit = "month"
	UnitYear  Unit = "year"
)

// SpaceCount is a number of bookmarks in one space.
type SpaceCount struct {
	SpaceID int64
	Space   string // as in OpenedBookmark
	N       int
}

// Statistics is what the Statistics page shows. Days and hours are on the
// user's clock.
type Statistics struct {
	Now   time.Time // on the user's clock
	Since time.Time // the first open counted, in any space; zero if none
	Total int
	// Before is the opens in the equally long period before this one;
	// HasBefore is false when those weren't all counted.
	Before    int
	HasBefore bool
	Unit      Unit
	Chart     []OpenCount // oldest first, without gaps
	Top       []OpenedBookmark
	Tags      []OpenedTag
	Week      [7][12]int // opens by weekday (Monday first) and two hours of the day
	// Forgotten are a few bookmarks never opened or no longer opened, and
	// ForgottenIn how many there are in each space, whatever the period.
	Forgotten      []OpenedBookmark
	ForgottenIn    []SpaceCount
	ForgottenReady bool // opens have been counted long enough to tell
}

// opensFrom selects the user's opens in the spaces they're in: all of them,
// or one. It takes opensArgs.
const opensFrom = ` FROM bookmark_opens o
	JOIN bookmarks b ON b.id = o.bookmark_id
	JOIN space_members m ON m.space_id = b.space_id AND m.user_id = o.user_id
	JOIN spaces sp ON sp.id = b.space_id
	WHERE o.user_id = ?1 AND (?2 = 0 OR b.space_id = ?2) AND o.opened_at + o.utc_offset * 60 >= ?3`

// Statistics are the user's own, in one space or (spaceID 0) in all of theirs.
func (s *Store) Statistics(ctx context.Context, userID, spaceID int64, p Period) (Statistics, error) {
	var st Statistics
	var offset int64
	// The clock of the latest open is the user's clock now.
	err := s.r.QueryRowContext(ctx, "SELECT utc_offset FROM bookmark_opens WHERE user_id = ? ORDER BY id DESC LIMIT 1", userID).Scan(&offset)
	if err != nil && err != sql.ErrNoRows {
		return st, err
	}
	st.Now = fromUnix(unix(s.now()) + offset*60)
	if st.Since, err = s.FirstOpen(ctx, userID); err != nil || st.Since.IsZero() {
		return st, err
	}
	start, before := st.span(p)
	if err := s.countOpens(ctx, &st, userID, spaceID, start, before); err != nil {
		return st, err
	}
	if st.Top, err = s.topBookmarks(ctx, userID, spaceID, start); err != nil {
		return st, err
	}
	if st.Tags, err = s.topTags(ctx, userID, spaceID, start); err != nil {
		return st, err
	}
	return st, s.forgottenBookmarks(ctx, &st, userID, spaceID)
}

// span lays out the chart for p, and returns where the period starts and
// where the one before it did.
func (st *Statistics) span(p Period) (start, before time.Time) {
	y, m, d := st.Now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	month := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	st.Unit = UnitDay
	switch p {
	case PeriodWeek:
		start, before = today.AddDate(0, 0, -6), today.AddDate(0, 0, -13)
	case PeriodYear:
		st.Unit = UnitMonth
		start, before = month.AddDate(0, -11, 0), month.AddDate(0, -23, 0)
	case PeriodAll:
		start, st.Unit = time.Date(st.Since.Year(), st.Since.Month(), 1, 0, 0, 0, 0, time.UTC), UnitMonth
		if start.Before(month.AddDate(0, -23, 0)) {
			start, st.Unit = time.Date(st.Since.Year(), 1, 1, 0, 0, 0, 0, time.UTC), UnitYear
		}
		before = start
	default:
		start, before = today.AddDate(0, 0, -29), today.AddDate(0, 0, -59)
	}
	st.HasBefore = before.Before(start) && !st.Since.After(before)
	for at := start; !at.After(st.Now) || len(st.Chart) == 0; at = st.Unit.next(at) {
		st.Chart = append(st.Chart, OpenCount{Start: at})
	}
	return start, before
}

func (u Unit) next(t time.Time) time.Time {
	switch u {
	case UnitYear:
		return t.AddDate(1, 0, 0)
	case UnitMonth:
		return t.AddDate(0, 1, 0)
	}
	return t.AddDate(0, 0, 1)
}

// countOpens fills in the totals, the chart and the week, from the opens per hour.
func (s *Store) countOpens(ctx context.Context, st *Statistics, userID, spaceID int64, start, before time.Time) error {
	rows, err := s.r.QueryContext(ctx,
		"SELECT (o.opened_at + o.utc_offset * 60) / 3600 AS hour, count(*)"+opensFrom+" GROUP BY hour ORDER BY hour",
		userID, spaceID, unix(before))
	if err != nil {
		return err
	}
	defer rows.Close()
	bar := 0
	for rows.Next() {
		var hour int64
		var n int
		if err := rows.Scan(&hour, &n); err != nil {
			return err
		}
		at := fromUnix(hour * 3600)
		if at.Before(start) {
			st.Before += n
			continue
		}
		// An open can be past the last bar after flying west: it stays in it.
		for bar < len(st.Chart)-1 && !at.Before(st.Chart[bar+1].Start) {
			bar++
		}
		st.Total += n
		st.Chart[bar].N += n
		st.Week[(int(at.Weekday())+6)%7][at.Hour()/2] += n
	}
	return rows.Err()
}

// extraScan scans a bookmark's columns, and those after them into more.
type extraScan struct {
	row  interface{ Scan(...any) error }
	more []any
}

func (e extraScan) Scan(dest ...any) error { return e.row.Scan(append(dest, e.more...)...) }

// openedBookmarks runs a query for bookmarkCols, then the space's id and
// name, the number of opens and the last one (0 if never).
func (s *Store) openedBookmarks(ctx context.Context, query string, args ...any) ([]OpenedBookmark, error) {
	rows, err := s.r.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OpenedBookmark
	for rows.Next() {
		var ob OpenedBookmark
		var last int64
		if ob.Bookmark, err = scanBookmark(extraScan{rows, []any{&ob.SpaceID, &ob.Space, &ob.Opens, &last}}); err != nil {
			return nil, err
		}
		if last > 0 {
			ob.Last = fromUnix(last)
		}
		out = append(out, ob)
	}
	return out, rows.Err()
}

func (s *Store) topBookmarks(ctx context.Context, userID, spaceID int64, start time.Time) ([]OpenedBookmark, error) {
	return s.openedBookmarks(ctx,
		"SELECT "+bookmarkCols+", sp.id, sp.name, count(*) AS opens, max(o.opened_at + o.utc_offset * 60) AS last"+opensFrom+
			" GROUP BY b.id ORDER BY opens DESC, last DESC, b.id LIMIT ?4",
		userID, spaceID, unix(start), topBookmarks)
}

func (s *Store) topTags(ctx context.Context, userID, spaceID int64, start time.Time) ([]OpenedTag, error) {
	return s.countedTags(ctx,
		`SELECT t.id, t.name, t.color, sp.id, sp.name, count(*) AS opens
		 FROM bookmark_opens o
		 JOIN bookmarks b ON b.id = o.bookmark_id
		 JOIN space_members m ON m.space_id = b.space_id AND m.user_id = o.user_id
		 JOIN spaces sp ON sp.id = b.space_id
		 JOIN bookmark_tags bt ON bt.bookmark_id = b.id
		 JOIN tags t ON t.id = bt.tag_id
		 WHERE o.user_id = ?1 AND (?2 = 0 OR b.space_id = ?2) AND o.opened_at + o.utc_offset * 60 >= ?3
		 GROUP BY t.id ORDER BY opens DESC, t.name COLLATE NOCASE, t.id LIMIT ?4`,
		userID, spaceID, unix(start), topTags)
}

// countedTags runs a query for a tag's id, name and colour, its space's id
// and name, and a count.
func (s *Store) countedTags(ctx context.Context, query string, args ...any) ([]OpenedTag, error) {
	rows, err := s.r.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OpenedTag
	for rows.Next() {
		var t OpenedTag
		if err := rows.Scan(&t.ID, &t.Name, &t.Color, &t.SpaceID, &t.Space, &t.Count); err != nil {
			return nil, err
		}
		t.Color = TagColor(t.Name, t.Color)
		out = append(out, t)
	}
	return out, rows.Err()
}

// forgotten is the SQL condition for a bookmark b that the user never opened,
// or no longer opens, and its arguments. ready is false, and nothing
// matches, until opens have been counted long enough to tell.
func (s *Store) forgotten(ctx context.Context, userID int64) (cond string, args []any, ready bool, err error) {
	u, err := s.UserByID(ctx, userID)
	if err == ErrNotFound { // the zero Scope's user
		return "0", nil, false, nil
	}
	if err != nil {
		return "", nil, false, err
	}
	var first sql.NullInt64
	if err := s.r.QueryRowContext(ctx, "SELECT min(opened_at) FROM bookmark_opens WHERE user_id = ?", userID).Scan(&first); err != nil {
		return "", nil, false, err
	}
	// Opens weren't counted while statistics were off.
	since := max(first.Int64, u.Settings.StatisticsSince)
	now := s.now()
	if !first.Valid || since > unix(now.Add(-neverOpenedAfter)) {
		return "0", nil, false, nil
	}
	cond = "b.created_at < ? AND NOT EXISTS (SELECT 1 FROM bookmark_opens fo WHERE fo.user_id = ? AND fo.bookmark_id = b.id)"
	args = []any{unix(now.Add(-neverOpenedAfter)), userID}
	if since <= unix(now.Add(-stoppedAfter)) {
		cond += ` OR b.id IN (SELECT bookmark_id FROM bookmark_opens WHERE user_id = ?
			GROUP BY bookmark_id HAVING count(*) >= ? AND max(opened_at) < ?)`
		args = append(args, userID, stoppedMinOpens, unix(now.Add(-stoppedAfter)))
	}
	return "(" + cond + ")", args, true, nil
}

// forgottenBookmarks fills in st's Forgotten fields: by turns the never
// opened (saved longest ago first) and the no longer opened (used most first).
func (s *Store) forgottenBookmarks(ctx context.Context, st *Statistics, userID, spaceID int64) error {
	cond, args, ready, err := s.forgotten(ctx, userID)
	if err != nil || !ready {
		return err
	}
	st.ForgottenReady = true
	from := ` FROM bookmarks b
		JOIN space_members m ON m.space_id = b.space_id AND m.user_id = ?
		JOIN spaces sp ON sp.id = b.space_id
		LEFT JOIN (SELECT bookmark_id, count(*) AS n, max(opened_at + utc_offset * 60) AS last
		           FROM bookmark_opens WHERE user_id = ? GROUP BY bookmark_id) o ON o.bookmark_id = b.id
		WHERE (? = 0 OR b.space_id = ?) AND b.is_archived = 0 AND ` + cond
	args = append([]any{userID, userID, spaceID, spaceID}, args...)
	st.Forgotten, err = s.openedBookmarks(ctx,
		"SELECT "+bookmarkCols+", sp.id, sp.name, coalesce(o.n, 0), coalesce(o.last, 0)"+from+
			" ORDER BY row_number() OVER (PARTITION BY o.n IS NULL ORDER BY o.n DESC, b.created_at, b.id), o.n IS NOT NULL LIMIT ?",
		append(args, forgottenShown)...)
	if err != nil {
		return err
	}
	rows, err := s.r.QueryContext(ctx,
		"SELECT sp.id, sp.name, count(*)"+from+" GROUP BY sp.id ORDER BY sp.personal_of IS NULL, sp.name COLLATE NOCASE, sp.id", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c SpaceCount
		if err := rows.Scan(&c.SpaceID, &c.Space, &c.N); err != nil {
			return err
		}
		st.ForgottenIn = append(st.ForgottenIn, c)
	}
	return rows.Err()
}
