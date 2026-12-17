//
// Copyright (C) 2026 Nethesis S.r.l.
// SPDX-License-Identifier: GPL-2.0-only
//

package store

import (
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"github.com/NethServer/nethsecurity/packages/ns-monitoring/internal/flows"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.Context(), filepath.Join(t.TempDir(), "flows.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	s.SetSubnets([]netip.Prefix{netip.MustParsePrefix("192.168.1.1/24"), netip.MustParsePrefix("203.0.113.5/29")})
	return s
}

func flow(digest, mac, ip string, at int64) flows.Event {
	return flows.Event{Type: flows.TypeFlow, Digest: digest, Time: at, Meta: &flows.Meta{
		LocalMAC: mac, LocalIP: ip, Application: "netify.youtube", OtherIP: "1.2.3.4", FirstSeenAt: at,
	}}
}

func stats(digest string, at, up, down int64) flows.Event {
	return flows.Event{Type: flows.TypeStats, Digest: digest, Time: at, Counters: &flows.Counters{LocalBytes: up, OtherBytes: down}}
}

func count(t *testing.T, s *Store, query string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRowContext(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDevices(t *testing.T) {
	s := open(t)
	err := s.Write(t.Context(), []flows.Event{
		// Same MAC on an attached subnet, two IPs: one device with two addresses.
		flow("a", "aa:aa:aa:aa:aa:aa", "192.168.1.10", 1000),
		flow("b", "aa:aa:aa:aa:aa:aa", "192.168.1.11", 2000),
		// Routed subnet behind one router MAC: one device per IP.
		flow("c", "bb:bb:bb:bb:bb:bb", "10.0.0.1", 1000),
		flow("d", "bb:bb:bb:bb:bb:bb", "10.0.0.2", 1000),
		// The firewall's own addresses, LAN and WAN: one device.
		flow("e", "cc:cc:cc:cc:cc:cc", "192.168.1.1", 1000),
		flow("f", "", "203.0.113.5", 1000),
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT count(*) FROM devices`); n != 4 {
		t.Errorf("devices = %d, want 4", n)
	}
	if n := count(t, s, `SELECT count(*) FROM device_addresses a JOIN devices d ON d.id = a.device_id WHERE d.key = 'unit'`); n != 2 {
		t.Errorf("addresses of the unit = %d, want 2", n)
	}
	if n := count(t, s, `SELECT count(*) FROM device_addresses a JOIN devices d ON d.id = a.device_id WHERE d.mac = 'aa:aa:aa:aa:aa:aa'`); n != 2 {
		t.Errorf("addresses of the MAC device = %d, want 2", n)
	}
	if n := count(t, s, `SELECT count(*) FROM devices WHERE mac IS NULL AND key != 'unit'`); n != 2 {
		t.Errorf("devices keyed by IP = %d, want 2", n)
	}
	if n := count(t, s, `SELECT last_seen FROM devices WHERE mac = 'aa:aa:aa:aa:aa:aa'`); n != 2000 {
		t.Errorf("last_seen = %d, want 2000", n)
	}
}

func TestCounters(t *testing.T) {
	s := open(t)
	err := s.Write(t.Context(), []flows.Event{
		flow("a", "aa:aa:aa:aa:aa:aa", "192.168.1.10", 1000),
		stats("a", 15_000, 10, 100),
		// A DPI update of the same flow doesn't count it again.
		flow("a", "aa:aa:aa:aa:aa:aa", "192.168.1.10", 1000),
		stats("a", 30_000, 5, 50),
		{Type: flows.TypePurge, Digest: "a", Time: 31_000, Reason: "closed", Counters: &flows.Counters{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT local_bytes * 1000 + other_bytes FROM flows WHERE ended_at = 31000 AND reason = 'closed'`); n != 15_150 {
		t.Errorf("flow totals = %d, want 15150", n)
	}
	if n := count(t, s, `SELECT count(*) FROM samples`); n != 2 {
		t.Errorf("samples = %d, want 2", n)
	}
	if n := count(t, s, `SELECT sum(other_bytes) FROM traffic_1h`); n != 150 {
		t.Errorf("traffic_1h down = %d, want 150", n)
	}
	if n := count(t, s, `SELECT sum(local_bytes) * 1000 + sum(other_bytes) FROM device_traffic_1h`); n != 15_150 {
		t.Errorf("device_traffic_1h totals = %d, want 15150", n)
	}
	if n := count(t, s, `SELECT sum(flows) FROM device_traffic_1m WHERE ts = 0`); n != 1 {
		t.Errorf("device_traffic_1m flows = %d, want 1", n)
	}
	if n := count(t, s, `SELECT sum(other_bytes) FROM application_traffic_15m WHERE application = 'netify.youtube'`); n != 150 {
		t.Errorf("application_traffic_15m down = %d, want 150", n)
	}
}

func TestRollupBatch(t *testing.T) {
	s := open(t)
	// Two flows of one device to the same endpoint, then a second batch in the same buckets.
	batches := [][]flows.Event{
		{
			flow("a", "aa:aa:aa:aa:aa:aa", "192.168.1.10", 1000),
			flow("b", "aa:aa:aa:aa:aa:aa", "192.168.1.10", 1000),
			stats("a", 15_000, 10, 100),
			stats("b", 15_000, 20, 200),
		},
		{stats("a", 30_000, 1, 1)},
	}
	for _, b := range batches {
		if err := s.Write(t.Context(), b); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"traffic_1m", "device_traffic_1m", "application_traffic_1h"} {
		if n := count(t, s, `SELECT count(*) FROM `+table); n != 1 {
			t.Errorf("%s rows = %d, want 1", table, n)
		}
		if n := count(t, s, `SELECT sum(local_bytes) * 1000 + sum(other_bytes) FROM `+table); n != 31_301 {
			t.Errorf("%s totals = %d, want 31301", table, n)
		}
	}
}

func TestPrune(t *testing.T) {
	s := open(t)
	now := time.UnixMilli(400 * 24 * 3600_000)
	old := now.Add(-40 * day).UnixMilli()
	recent := now.Add(-time.Hour).UnixMilli()
	err := s.Write(t.Context(), []flows.Event{
		flow("old", "aa:aa:aa:aa:aa:aa", "192.168.1.10", old), stats("old", old, 1, 1),
		flow("new", "aa:aa:aa:aa:aa:aa", "192.168.1.10", recent), stats("new", recent, 1, 1),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Prune(t.Context(), now, 0); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]int{
		`SELECT count(*) FROM flows`:                   1,
		`SELECT count(*) FROM samples`:                 1,
		`SELECT count(*) FROM traffic_1m`:              1,
		`SELECT count(*) FROM traffic_15m`:             1,
		`SELECT count(*) FROM traffic_1h`:              2,
		`SELECT count(*) FROM device_traffic_1m`:       1,
		`SELECT count(*) FROM device_traffic_15m`:      1,
		`SELECT count(*) FROM device_traffic_1h`:       2,
		`SELECT count(*) FROM application_traffic_1m`:  1,
		`SELECT count(*) FROM application_traffic_15m`: 1,
		`SELECT count(*) FROM application_traffic_1h`:  2,
		`SELECT count(*) FROM devices`:                 1,
	} {
		if n := count(t, s, query); n != want {
			t.Errorf("%s = %d, want %d", query, n, want)
		}
	}

	// A cap below the empty schema size drops everything that can go.
	if err := s.Prune(t.Context(), now, 1); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT (SELECT count(*) FROM flows) + (SELECT count(*) FROM traffic_1h) + (SELECT count(*) FROM device_traffic_1h) + (SELECT count(*) FROM application_traffic_1h)
		+ (SELECT count(*) FROM endpoints) + (SELECT count(*) FROM devices)`); n != 0 {
		t.Errorf("rows left over the cap = %d, want 0", n)
	}
	if n := count(t, s, `PRAGMA auto_vacuum`); n != 2 {
		t.Errorf("auto_vacuum = %d, want 2 (incremental)", n)
	}
}
