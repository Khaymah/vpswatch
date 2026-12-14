CREATE TABLE path_sizes (
    day INTEGER NOT NULL,
    path TEXT NOT NULL,
    group_key TEXT NOT NULL,
    bytes INTEGER NOT NULL,
    files INTEGER NOT NULL,
    PRIMARY KEY (day, path)
) WITHOUT ROWID;

CREATE TABLE events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    at INTEGER NOT NULL,
    kind TEXT NOT NULL,
    severity TEXT NOT NULL,
    group_key TEXT NOT NULL,
    path TEXT NOT NULL,
    detail TEXT NOT NULL
);

CREATE INDEX idx_events_at ON events (at);
