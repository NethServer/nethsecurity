//
// Copyright (C) 2026 Nethesis S.r.l.
// SPDX-License-Identifier: GPL-2.0-only
//

package main

import (
	"database/sql"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"

	"github.com/NethServer/nethsecurity/packages/ns-monitoring/internal/flows"
	"github.com/NethServer/nethsecurity/packages/ns-monitoring/internal/store"
)

func TestWriterFlushesOnClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flows.db")
	st, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan []flows.Event, 2)
	meta := &flows.Meta{LocalMAC: "aa:aa:aa:aa:aa:aa", LocalIP: "192.168.1.10", OtherIP: "1.2.3.4", FirstSeenAt: 1000}
	queue <- []flows.Event{{Type: flows.TypeFlow, Digest: "a", Time: 1000, Meta: meta}}
	queue <- []flows.Event{{Type: flows.TypeStats, Digest: "a", Time: 15_000, Counters: &flows.Counters{OtherBytes: 100}}}
	close(queue)
	writer(queue, st, slog.New(slog.DiscardHandler))
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var down int
	if err := db.QueryRowContext(t.Context(), `SELECT other_bytes FROM flows WHERE digest = 'a'`).Scan(&down); err != nil {
		t.Fatal(err)
	}
	if down != 100 {
		t.Errorf("flow down = %d, want 100", down)
	}
}

func TestParseSubnets(t *testing.T) {
	dump := `{"interface": [
		{"interface": "lan", "ipv4-address": [{"address": "192.168.1.1", "mask": 24}],
			"ipv6-prefix-assignment": [{"address": "fd00:1::", "mask": 64}]},
		{"interface": "wan", "ipv4-address": [{"address": "203.0.113.5", "mask": 29}], "ipv6-address": []},
		{"interface": "broken", "ipv4-address": [{"address": "nope", "mask": 24}]}
	]}`
	subnets, err := parseSubnets([]byte(dump))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range subnets {
		got = append(got, p.String())
	}
	if want := []string{"192.168.1.1/24", "fd00:1::/64", "203.0.113.5/29"}; !slices.Equal(got, want) {
		t.Errorf("parseSubnets() = %v, want %v", got, want)
	}
}
