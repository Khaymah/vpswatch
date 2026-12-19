package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const day = 24 * time.Hour

func dayOf(t time.Time) int64 { return t.UTC().Truncate(day).Unix() }

func (s *Store) SavePathSizes(ctx context.Context, at time.Time, paths []model.PathUsage) error {
	d := dayOf(at)
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, p := range paths {
			if p.Truncated {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO path_sizes (day, path, group_key, bytes, files) VALUES (?, ?, ?, ?, ?)`, d, p.Path, p.GroupKey, int64(p.Bytes), p.Files); err != nil {
				return fmt.Errorf("store: save path size: %w", err)
			}
		}
		return nil
	})
}

func (s *Store) PathSizesBetween(ctx context.Context, from, to time.Time) (map[string]uint64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.path, p.bytes FROM path_sizes p
JOIN (SELECT path, MIN(day) AS day FROM path_sizes WHERE day >= ? AND day <= ? GROUP BY path) first ON first.path = p.path AND first.day = p.day`, dayOf(from), dayOf(to))
	if err != nil {
		return nil, fmt.Errorf("store: query path sizes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]uint64{}
	for rows.Next() {
		var p string
		var b int64
		if err := rows.Scan(&p, &b); err != nil {
			return nil, err
		}
		out[p] = uint64(b)
	}
	return out, rows.Err()
}

func (s *Store) InsertEvents(ctx context.Context, events []model.Event) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for i := range events {
			e := &events[i]
			res, err := tx.ExecContext(ctx, `INSERT INTO events (at, kind, severity, group_key, path, detail, text_ar, text_en) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, e.At.Unix(), e.Kind, e.Severity, e.GroupKey, e.Path, e.Detail, e.Text.AR, e.Text.EN)
			if err != nil {
				return fmt.Errorf("store: insert event: %w", err)
			}
			if e.ID, err = res.LastInsertId(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) Events(ctx context.Context, since time.Time, limit int) ([]model.Event, error) {
	return s.EventsBetween(ctx, since, time.Unix(1<<62, 0), limit)
}

func (s *Store) EventsBetween(ctx context.Context, from, to time.Time, limit int) ([]model.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, at, kind, severity, group_key, path, detail, text_ar, text_en FROM events WHERE at >= ? AND at <= ? ORDER BY at DESC, id DESC LIMIT ?`, from.Unix(), to.Unix(), limit)
	if err != nil {
		return nil, fmt.Errorf("store: query events: %w", err)
	}
	return scanEvents(rows)
}

func (s *Store) EventsOfKind(ctx context.Context, kind string, since time.Time, limit int) ([]model.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, at, kind, severity, group_key, path, detail, text_ar, text_en FROM events WHERE kind = ? AND at >= ? ORDER BY at DESC, id DESC LIMIT ?`, kind, since.Unix(), limit)
	if err != nil {
		return nil, fmt.Errorf("store: query events: %w", err)
	}
	return scanEvents(rows)
}

func scanEvents(rows *sql.Rows) ([]model.Event, error) {
	defer func() { _ = rows.Close() }()
	var out []model.Event
	for rows.Next() {
		var e model.Event
		var at int64
		if err := rows.Scan(&e.ID, &at, &e.Kind, &e.Severity, &e.GroupKey, &e.Path, &e.Detail, &e.Text.AR, &e.Text.EN); err != nil {
			return nil, fmt.Errorf("store: scan event: %w", err)
		}
		e.At = time.Unix(at, 0)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) LastEvent(ctx context.Context, kind string) (model.Event, bool, error) {
	var e model.Event
	var at int64
	err := s.db.QueryRowContext(ctx, `SELECT id, at, kind, severity, group_key, path, detail, text_ar, text_en FROM events WHERE kind = ? ORDER BY id DESC LIMIT 1`, kind).
		Scan(&e.ID, &at, &e.Kind, &e.Severity, &e.GroupKey, &e.Path, &e.Detail, &e.Text.AR, &e.Text.EN)
	if errors.Is(err, sql.ErrNoRows) {
		return e, false, nil
	}
	if err != nil {
		return e, false, fmt.Errorf("store: last event: %w", err)
	}
	e.At = time.Unix(at, 0)
	return e, true, nil
}
