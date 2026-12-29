package store

import (
	"context"
	"time"
)

// Collection is what the user has saved, whether or not they open it.
// Archived bookmarks only count in Archived.
type Collection struct {
	Total, Recent, Favourites, Untagged, Archived int // Recent was added in recentlyAdded

	Tags   []OpenedTag // Count is the bookmarks; most first
	Latest []OpenedBookmark
}

const (
	latestShown   = 6
	recentlyAdded = 30 * 24 * time.Hour
)

// collectionFrom selects the bookmarks in the spaces the user is in: all of
// them, or one.
const collectionFrom = ` FROM bookmarks b
	JOIN space_members m ON m.space_id = b.space_id AND m.user_id = ?1
	JOIN spaces sp ON sp.id = b.space_id`

const inCollection = " WHERE (?2 = 0 OR b.space_id = ?2)"

// Collection counts the bookmarks in one of the user's spaces or (spaceID 0) in all of theirs.
func (s *Store) Collection(ctx context.Context, userID, spaceID int64) (Collection, error) {
	var c Collection
	err := s.r.QueryRowContext(ctx,
		`SELECT count(*) FILTER (WHERE b.is_archived = 0),
		        count(*) FILTER (WHERE b.is_archived = 0 AND b.created_at >= ?3),
		        count(*) FILTER (WHERE b.is_archived = 0 AND b.is_favourite = 1),
		        count(*) FILTER (WHERE b.is_archived = 0 AND NOT EXISTS (SELECT 1 FROM bookmark_tags bt WHERE bt.bookmark_id = b.id)),
		        count(*) FILTER (WHERE b.is_archived = 1)`+collectionFrom+inCollection,
		userID, spaceID, unix(s.now().Add(-recentlyAdded))).
		Scan(&c.Total, &c.Recent, &c.Favourites, &c.Untagged, &c.Archived)
	if err != nil || c.Total == 0 {
		return c, err
	}
	c.Latest, err = s.openedBookmarks(ctx,
		"SELECT "+bookmarkCols+", sp.id, sp.name, 0, 0"+collectionFrom+inCollection+
			" AND b.is_archived = 0 ORDER BY b.created_at DESC, b.id DESC LIMIT ?3",
		userID, spaceID, latestShown)
	if err != nil {
		return c, err
	}
	c.Tags, err = s.countedTags(ctx,
		"SELECT t.id, t.name, t.color, sp.id, sp.name, count(*) AS n"+collectionFrom+`
		 JOIN bookmark_tags bt ON bt.bookmark_id = b.id
		 JOIN tags t ON t.id = bt.tag_id`+inCollection+
			" AND b.is_archived = 0 GROUP BY t.id ORDER BY n DESC, t.name COLLATE NOCASE, t.id",
		userID, spaceID)
	return c, err
}
