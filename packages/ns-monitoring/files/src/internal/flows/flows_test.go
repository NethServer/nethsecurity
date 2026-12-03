//
// Copyright (C) 2026 Nethesis S.r.l.
// SPDX-License-Identifier: GPL-2.0-only
//

package flows

import (
	"testing"

	"github.com/NethServer/nethsecurity/packages/ns-monitoring/internal/netify"
)

func dpi(digest string) netify.Record {
	return netify.Record{Type: netify.TypeFlowDPIComplete, Interface: "eth0", Flow: netify.Flow{
		Digest: digest, LastSeenAt: 1000, LocalIP: "192.168.1.10",
		DetectedApplicationName: "10910.netify.google-chat", DNSHostName: "chat.google.com",
	}}
}

func stats(recType, digest string, lastSeen int64) netify.Record {
	return netify.Record{Type: recType, Reason: "closed", Flow: netify.Flow{Digest: digest, LastSeenAt: lastSeen, LocalBytes: 10}}
}

func TestHandle(t *testing.T) {
	tr := NewTracker()

	ev := tr.Handle([]netify.Record{dpi("a")})
	if len(ev) != 1 || ev[0].Type != TypeFlow || ev[0].Application != "netify.google-chat" || ev[0].Host != "chat.google.com" {
		t.Fatalf("dpi event = %+v", ev)
	}

	ev = tr.Handle([]netify.Record{stats(netify.TypeFlowStats, "a", 2000), stats(netify.TypeFlowStats, "unknown", 2000)})
	if ev[0].Meta == nil || ev[0].LocalIP != "192.168.1.10" || ev[0].LocalBytes != 10 || ev[0].Time != 2000 {
		t.Errorf("stats of known flow = %+v", ev[0])
	}
	if len(ev) != 1 {
		t.Errorf("stats of unknown flow not skipped: %+v", ev)
	}

	ev = tr.Handle([]netify.Record{stats(netify.TypeFlowPurge, "a", 3000), {Type: netify.TypeFlow}, {Type: netify.TypeFlowDPIUpdate}})
	if len(ev) != 1 || ev[0].Type != TypePurge || ev[0].Reason != "closed" || ev[0].Meta == nil || tr.Len() != 0 {
		t.Errorf("purge = %+v, tracked = %d", ev, tr.Len())
	}
}

func TestSweep(t *testing.T) {
	tr := NewTracker()
	tr.Handle([]netify.Record{dpi("old"), dpi("new")})
	tr.Handle([]netify.Record{stats(netify.TypeFlowStats, "new", 5000)})
	if dropped := tr.Sweep(2000); dropped != 1 || tr.Len() != 1 {
		t.Errorf("Sweep() dropped %d, tracked %d", dropped, tr.Len())
	}
}

func TestMovedFrom(t *testing.T) {
	tr := NewTracker()
	tr.Handle([]netify.Record{dpi("b")})
	for _, c := range []struct {
		digest string
		prev   []string
		want   string
	}{
		{"b", []string{"a", "b"}, ""},
		{"c", []string{"a", "b", "c"}, "b"},
		{"z", []string{"y", "z"}, ""},
	} {
		if got := tr.MovedFrom(&netify.Flow{Digest: c.digest, DigestPrev: c.prev}); got != c.want {
			t.Errorf("MovedFrom(%q, %v) = %q, want %q", c.digest, c.prev, got, c.want)
		}
	}
}

func TestStripAppID(t *testing.T) {
	for in, want := range map[string]string{
		"10910.netify.google-chat": "netify.google-chat",
		"netify.google-chat":       "netify.google-chat",
		"unknown":                  "unknown",
		".netify":                  ".netify",
	} {
		if got := stripAppID(in); got != want {
			t.Errorf("stripAppID(%q) = %q, want %q", in, got, want)
		}
	}
}
