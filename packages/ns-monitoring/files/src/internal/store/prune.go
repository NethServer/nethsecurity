//
// Copyright (C) 2026 Nethesis S.r.l.
// SPDX-License-Identifier: GPL-2.0-only
//

package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Prune deletes what is past its retention, then the oldest data until the database fits in maxSize
// bytes (0 for no cap): flows and samples first, then the traffic tables from the finest.
// shortcut: each DELETE runs in one statement, chunk it if a prune ever stalls the writes.
func (s *Store) Prune(ctx context.Context, now time.Time, maxSize int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ms := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	queries := []string{
		fmt.Sprintf(`DELETE FROM samples WHERE ts < %d`, ms(FlowRetention)),
		fmt.Sprintf(`DELETE FROM flows WHERE last_seen_at < %d`, ms(FlowRetention)),
	}
	for _, t := range trafficTables {
		queries = append(queries,
			fmt.Sprintf(`DELETE FROM %s WHERE ts < %d`, t.name, ms(t.retention)),
			fmt.Sprintf(`DELETE FROM device_%s WHERE ts < %d`, t.name, ms(t.retention)),
			fmt.Sprintf(`DELETE FROM application_%s WHERE ts < %d`, t.name, ms(t.retention)))
	}
	// Endpoints and devices live as long as the longest table that references them.
	maxRetention := ms(trafficTables[len(trafficTables)-1].retention)
	queries = append(queries,
		fmt.Sprintf(`DELETE FROM endpoints WHERE last_seen < %d`, maxRetention),
		fmt.Sprintf(`DELETE FROM device_addresses WHERE last_seen < %d`, maxRetention),
		fmt.Sprintf(`DELETE FROM devices WHERE last_seen < %d`, maxRetention),
	)
	for _, q := range queries {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("prune: %w", err)
		}
	}
	clear(s.devices)

	if err := s.vacuum(ctx); err != nil {
		return err
	}
	if maxSize <= 0 {
		return nil
	}
	return s.capSize(ctx, maxSize)
}

// capSize deletes an hour at a time from the oldest end of each table, in order, until the database fits.
func (s *Store) capSize(ctx context.Context, maxSize int64) error {
	type table struct{ name, column string }
	tables := []table{{"flows", "last_seen_at"}}
	for _, t := range trafficTables {
		tables = append(tables, table{t.name, "ts"}, table{"device_" + t.name, "ts"}, table{"application_" + t.name, "ts"})
	}
	const hour = int64(time.Hour / time.Millisecond)

	for _, t := range tables {
		for {
			size, err := s.size(ctx)
			if err != nil {
				return err
			}
			if size <= maxSize {
				return nil
			}
			var oldest sql.NullInt64
			if err := s.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT min(%s) FROM %s`, t.column, t.name)).Scan(&oldest); err != nil {
				return fmt.Errorf("oldest %s: %w", t.name, err)
			}
			if !oldest.Valid {
				break
			}
			cutoff := oldest.Int64 + hour
			if t.name == "flows" {
				if _, err := s.db.ExecContext(ctx, `DELETE FROM samples WHERE ts < ?`, cutoff); err != nil {
					return fmt.Errorf("cap samples: %w", err)
				}
			}
			if _, err := s.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s < ?`, t.name, t.column), cutoff); err != nil {
				return fmt.Errorf("cap %s: %w", t.name, err)
			}
			if err := s.vacuum(ctx); err != nil {
				return err
			}
		}
	}
	// Still over with no traffic left: drop what nothing references any more.
	// shortcut: full scans, fine on a capped database, too slow for the 1 year one on disk.
	for _, q := range []string{
		`DELETE FROM endpoints WHERE NOT EXISTS (SELECT 1 FROM flows WHERE endpoint_id = endpoints.id)
			AND NOT EXISTS (SELECT 1 FROM traffic_1h WHERE endpoint_id = endpoints.id)`,
		`DELETE FROM device_addresses WHERE device_id NOT IN (SELECT device_id FROM endpoints)`,
		`DELETE FROM devices WHERE id NOT IN (SELECT device_id FROM endpoints)`,
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("cap orphans: %w", err)
		}
	}
	clear(s.devices)
	return s.vacuum(ctx)
}

// vacuum gives the freed pages back to the filesystem and empties the WAL.
func (s *Store) vacuum(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `PRAGMA incremental_vacuum`); err != nil {
		return fmt.Errorf("incremental vacuum: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return fmt.Errorf("checkpoint: %w", err)
	}
	return nil
}

func (s *Store) size(ctx context.Context) (int64, error) {
	var pages, pageSize int64
	if err := s.db.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&pages); err != nil {
		return 0, fmt.Errorf("page count: %w", err)
	}
	if err := s.db.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&pageSize); err != nil {
		return 0, fmt.Errorf("page size: %w", err)
	}
	return pages * pageSize, nil
}
