CREATE TABLE traffic_days (
    day INTEGER NOT NULL,
    log_path TEXT NOT NULL,
    requests INTEGER NOT NULL,
    bots INTEGER NOT NULL,
    errors_5xx INTEGER NOT NULL,
    PRIMARY KEY (day, log_path)
) WITHOUT ROWID;
