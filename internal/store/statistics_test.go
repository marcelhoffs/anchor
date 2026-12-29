package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/marcelhoffs/anchor/internal/search"
)

func TestStatistics(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	alice, bob := newUser(t, s, "alice"), newUser(t, s, "bob")
	own := personal(s, alice.ID)
	team, err := s.CreateSpace(ctx, alice.ID, "Team")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddMember(ctx, team, "bob", RoleRead); err != nil {
		t.Fatal(err)
	}
	bobTeam, _ := s.Access(ctx, bob.ID, team.SpaceID())

	now := time.Date(2026, 6, 30, 23, 30, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	at := func(ago time.Duration, f func()) {
		was := now
		now = now.Add(-ago)
		f()
		now = was
	}
	const day = 24 * time.Hour
	s.CreateTag(ctx, own, "work")
	add := func(sc Scope, url string, tags ...string) (id int64) {
		at(200*day, func() {
			b, _, err := s.CreateBookmark(ctx, sc, BookmarkInput{URL: url, Tags: tags})
			if err != nil {
				t.Fatal(err)
			}
			id = b.ID
		})
		return id
	}
	daily, shared, stopped, never := add(own, "https://daily.example", "work"), add(team, "https://team.example"),
		add(own, "https://stopped.example"), add(own, "https://never.example")
	open := func(sc Scope, id int64, ago time.Duration) {
		t.Helper()
		at(ago, func() {
			if err := s.RecordOpen(ctx, sc, id, 120); err != nil { // two hours ahead of UTC
				t.Fatal(err)
			}
		})
	}
	stats := func(user, space int64, p Period) Statistics {
		t.Helper()
		st, err := s.Statistics(ctx, user, space, p)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}

	if st := stats(alice.ID, 0, PeriodMonth); !st.Since.IsZero() || st.Total != 0 {
		t.Fatalf("before anything is opened: %+v", st)
	}
	for _, ago := range []time.Duration{100 * day, 99 * day, 98 * day} {
		open(own, stopped, ago)
	}
	open(own, daily, 40*day)
	open(team, shared, day)
	open(own, daily, 2*day)
	open(own, daily, 0)
	open(bobTeam, shared, 0)

	st := stats(alice.ID, 0, PeriodMonth)
	if st.Total != 3 || st.Before != 1 || !st.HasBefore || len(st.Chart) != 30 {
		t.Fatalf("month: total %d, before %d %v, %d bars", st.Total, st.Before, st.HasBefore, len(st.Chart))
	}
	// 23:30 UTC on Tuesday is 01:30 on Wednesday for alice.
	last := st.Chart[29]
	if last.N != 1 || last.Start.Format(time.DateOnly) != "2026-07-01" || st.Week[2][0] != 1 {
		t.Fatalf("not on alice's clock: %+v, %v", last, st.Week)
	}
	if len(st.Top) != 2 || st.Top[0].ID != daily || st.Top[0].Opens != 2 || st.Top[1].Space != "Team" || st.Top[1].Opens != 1 {
		t.Fatalf("top: %+v", st.Top)
	}
	if len(st.Tags) != 1 || st.Tags[0].Name != "work" || st.Tags[0].Count != 2 {
		t.Fatalf("tags: %+v", st.Tags)
	}
	if !st.ForgottenReady || len(st.Forgotten) != 2 || st.Forgotten[0].ID != stopped && st.Forgotten[1].ID != stopped ||
		st.Forgotten[0].ID != never && st.Forgotten[1].ID != never || len(st.ForgottenIn) != 1 || st.ForgottenIn[0].N != 2 {
		t.Fatalf("forgotten: %+v, %+v", st.Forgotten, st.ForgottenIn)
	}
	// The list finds the same ones.
	if _, total, err := s.Search(ctx, own, search.Parse("!forgotten"), SortNewest, 10, 0); err != nil || total != 2 {
		t.Fatalf("!forgotten: %d, %v", total, err)
	}
	if _, total, err := s.Search(ctx, Scope{}, search.Parse("!forgotten"), SortNewest, 10, 0); err != nil || total != 0 {
		t.Fatalf("!forgotten without a space: %d, %v", total, err)
	}

	if st := stats(alice.ID, team.SpaceID(), PeriodAll); st.Total != 1 || st.Unit != UnitMonth || st.HasBefore {
		t.Fatalf("one space: %+v", st)
	}
	if st := stats(alice.ID, 0, PeriodAll); st.Total != 7 || len(st.Chart) != 5 {
		t.Fatalf("all time: total %d, %d bars", st.Total, len(st.Chart))
	}
	if st := stats(alice.ID, 0, PeriodYear); len(st.Chart) != 12 || st.HasBefore {
		t.Fatalf("year: %d bars", len(st.Chart))
	}

	// What's saved counts without being opened, archived bookmarks apart.
	at(3*day, func() {
		if _, _, err := s.CreateBookmark(ctx, own, BookmarkInput{URL: "https://new.example", Tags: []string{"work"}}); err != nil {
			t.Fatal(err)
		}
	})
	if err := s.SetFlag(ctx, own, never, FlagArchived, true); err != nil {
		t.Fatal(err)
	}
	saved := func(user, space int64) Collection {
		t.Helper()
		c, err := s.Collection(ctx, user, space)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := saved(alice.ID, 0)
	if c.Total != 4 || c.Recent != 1 || c.Untagged != 2 || c.Archived != 1 || c.Favourites != 0 {
		t.Fatalf("collection: %+v", c)
	}
	if len(c.Latest) != 4 || c.Latest[0].URL != "https://new.example/" || len(c.Tags) != 1 || c.Tags[0].Count != 2 {
		t.Fatalf("latest and tags: %+v, %+v", c.Latest, c.Tags)
	}
	if c := saved(bob.ID, 0); c.Total != 1 || c.Latest[0].Space != "Team" {
		t.Fatalf("bob's collection: %+v", c)
	}
	if c := saved(bob.ID, own.SpaceID()); c.Total != 0 || c.Archived != 0 || len(c.Latest) != 0 {
		t.Fatalf("bob sees alice's collection: %+v", c)
	}
	if err := s.SetFlag(ctx, own, never, FlagArchived, false); err != nil {
		t.Fatal(err)
	}

	// Everyone has their own, and only of spaces they're still in.
	if st := stats(bob.ID, 0, PeriodMonth); st.Total != 1 || st.ForgottenReady {
		t.Fatalf("bob: %+v", st)
	}
	if st := stats(bob.ID, own.SpaceID(), PeriodAll); st.Total != 0 || len(st.Top) != 0 {
		t.Fatalf("bob sees alice's space: %+v", st)
	}
	if err := s.RecordOpen(ctx, bobTeam, daily, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("opened a bookmark through another space: %v", err)
	}
	if err := s.RemoveMember(ctx, team, bob.ID); err != nil {
		t.Fatal(err)
	}
	if st := stats(bob.ID, 0, PeriodAll); st.Total != 0 || len(st.Top) != 0 {
		t.Fatalf("bob left the space: %+v", st)
	}

	// While they were off, nothing was counted, so nothing is forgotten yet.
	set := alice.Settings
	set.StatisticsSince = now.Add(-10 * day).Unix()
	if err := s.SaveSettings(ctx, alice.ID, set); err != nil {
		t.Fatal(err)
	}
	if st := stats(alice.ID, 0, PeriodMonth); st.ForgottenReady || len(st.Forgotten) != 0 {
		t.Fatalf("forgotten right after turning statistics on: %+v", st.Forgotten)
	}

	if err := s.DeleteBookmark(ctx, own, daily); err != nil {
		t.Fatal(err)
	}
	if st := stats(alice.ID, 0, PeriodMonth); st.Total != 1 {
		t.Fatalf("a deleted bookmark still counts: %d", st.Total)
	}
	if err := s.ClearOpens(ctx, alice.ID); err != nil {
		t.Fatal(err)
	}
	if st := stats(alice.ID, 0, PeriodAll); !st.Since.IsZero() {
		t.Fatalf("not cleared: %+v", st)
	}
}
