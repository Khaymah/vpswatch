CREATE TABLE apps (
    id TEXT PRIMARY KEY,
    first_seen INTEGER NOT NULL,
    last_seen INTEGER NOT NULL,
    state TEXT NOT NULL,
    state_since INTEGER NOT NULL,
    since_exact INTEGER NOT NULL,
    last_request_at INTEGER NOT NULL,
    last_active_at INTEGER NOT NULL
) WITHOUT ROWID;
