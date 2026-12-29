-- +goose Up

-- Each time someone opened a bookmark from Anchor, for their own Statistics
-- page. Never shown to anyone else. utc_offset is their clock's distance
-- from UTC in minutes, so days and hours are the ones they lived.
CREATE TABLE bookmark_opens (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  bookmark_id INTEGER NOT NULL REFERENCES bookmarks(id) ON DELETE CASCADE,
  opened_at   INTEGER NOT NULL,
  utc_offset  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX bookmark_opens_user ON bookmark_opens(user_id, bookmark_id, opened_at);
CREATE INDEX bookmark_opens_bookmark ON bookmark_opens(bookmark_id);

-- +goose Down
DROP TABLE bookmark_opens;
