//
// Copyright (C) 2026 Nethesis S.r.l.
// SPDX-License-Identifier: GPL-2.0-only
//

// Package flows keeps the metadata of open flows and turns netifyd records into events.
package flows

import (
	"strings"
	"sync"

	"github.com/NethServer/nethsecurity/packages/ns-monitoring/internal/netify"
)

// Event types.
const (
	TypeFlow  = "flow"
	TypeStats = "stats"
	TypePurge = "purge"
)

// Meta is what we know about a flow from its DPI records.
type Meta struct {
	Interface           string `json:"interface"`
	Internal            bool   `json:"internal"`
	NFQSrcIface         string `json:"nfq_src_iface"`
	NFQDstIface         string `json:"nfq_dst_iface"`
	FirstSeenAt         int64  `json:"first_seen_at"`
	IPProtocol          int    `json:"ip_protocol"`
	LocalOrigin         bool   `json:"local_origin"`
	LocalIP             string `json:"local_ip"`
	LocalMAC            string `json:"local_mac"`
	LocalPort           int    `json:"local_port"`
	OtherIP             string `json:"other_ip"`
	OtherPort           int    `json:"other_port"`
	Application         string `json:"application"`
	Protocol            string `json:"protocol"`
	DetectionGuessed    bool   `json:"detection_guessed"`
	CategoryApplication int    `json:"category_application"`
	CategoryProtocol    int    `json:"category_protocol"`
	CategoryDomain      int    `json:"category_domain"`
	Host                string `json:"host"`
	ConntrackID         int64  `json:"conntrack_id"`
}

// Counters are the traffic fields of flow_stats and flow_purge records.
type Counters struct {
	LocalBytes   int64   `json:"local_bytes"`
	OtherBytes   int64   `json:"other_bytes"`
	LocalPackets int64   `json:"local_packets"`
	OtherPackets int64   `json:"other_packets"`
	LocalRate    float64 `json:"local_rate"`
	OtherRate    float64 `json:"other_rate"`
	TotalBytes   int64   `json:"total_bytes"`
	TotalPackets int64   `json:"total_packets"`
	// TCP is nil for non-TCP flows.
	TCP *netify.TCP `json:"tcp,omitempty"`
}

// Event is one flow, stats or purge record to store. Counters is nil for flow events.
type Event struct {
	Time   int64  `json:"time"`
	Type   string `json:"type"`
	Digest string `json:"digest"`
	Reason string `json:"reason,omitempty"`
	*Meta
	*Counters
}

type entry struct {
	meta     *Meta
	lastSeen int64
}

// Tracker maps open flow digests to their metadata, safe for concurrent use.
type Tracker struct {
	mu    sync.Mutex
	flows map[string]*entry
}

// NewTracker returns an empty Tracker.
func NewTracker() *Tracker {
	return &Tracker{flows: make(map[string]*entry)}
}

// Handle updates the tracker with records and returns the events to send.
func (t *Tracker) Handle(records []netify.Record) []Event {
	t.mu.Lock()
	defer t.mu.Unlock()

	events := make([]Event, 0, len(records))
	for i := range records {
		rec := &records[i]
		f := &rec.Flow
		switch rec.Type {
		// flow_dpi_update can carry a digest that changes once the application is detected.
		case netify.TypeFlowDPIComplete:
			meta := newMeta(rec)
			t.flows[f.Digest] = &entry{meta: meta, lastSeen: f.LastSeenAt}
			events = append(events, Event{Time: f.LastSeenAt, Type: TypeFlow, Digest: f.Digest, Meta: meta})
		case netify.TypeFlowStats, netify.TypeFlowPurge:
			// Flows we never saw a DPI record for (started before us, or lost) are skipped.
			// TODO: Recover flows still open in the DB after a restart, their stats are dropped until the next DPI update
			e, ok := t.flows[f.Digest]
			if !ok {
				continue
			}
			e.lastSeen = f.LastSeenAt
			ev := Event{Time: f.LastSeenAt, Type: TypeStats, Digest: f.Digest, Meta: e.meta, Counters: newCounters(f)}
			if rec.Type == netify.TypeFlowPurge {
				ev.Type = TypePurge
				ev.Reason = rec.Reason
				delete(t.flows, f.Digest)
			}
			events = append(events, ev)
		}
	}
	return events
}

// Sweep drops flows last seen before cutoff (unix ms), for purges netifyd never sent.
func (t *Tracker) Sweep(cutoff int64) int {
	t.mu.Lock()
	defer t.mu.Unlock()

	dropped := 0
	for digest, e := range t.flows {
		if e.lastSeen < cutoff {
			delete(t.flows, digest)
			dropped++
		}
	}
	return dropped
}

// MovedFrom returns the tracked digest f was known by, when its digest changed after we started tracking it.
func (t *Tracker) MovedFrom(f *netify.Flow) string {
	t.mu.Lock()
	defer t.mu.Unlock()

	if _, ok := t.flows[f.Digest]; ok {
		return ""
	}
	for _, prev := range f.DigestPrev {
		if _, ok := t.flows[prev]; ok {
			return prev
		}
	}
	return ""
}

// Len returns the number of tracked flows.
func (t *Tracker) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.flows)
}

func newMeta(rec *netify.Record) *Meta {
	f := &rec.Flow
	host := f.HostServerName
	if host == "" {
		host = f.DNSHostName
	}
	return &Meta{
		Interface:           rec.Interface,
		Internal:            rec.Internal,
		NFQSrcIface:         f.NFQ.SrcIface,
		NFQDstIface:         f.NFQ.DstIface,
		FirstSeenAt:         f.FirstSeenAt,
		IPProtocol:          f.IPProtocol,
		LocalOrigin:         f.LocalOrigin,
		LocalIP:             f.LocalIP,
		LocalMAC:            f.LocalMAC,
		LocalPort:           f.LocalPort,
		OtherIP:             f.OtherIP,
		OtherPort:           f.OtherPort,
		Application:         stripAppID(f.DetectedApplicationName),
		Protocol:            f.DetectedProtocolName,
		DetectionGuessed:    f.DetectionGuessed,
		CategoryApplication: f.Category.Application,
		CategoryProtocol:    f.Category.Protocol,
		CategoryDomain:      f.Category.Domain,
		Host:                host,
		ConntrackID:         f.Conntrack.ID,
	}
}

func newCounters(f *netify.Flow) *Counters {
	return &Counters{
		LocalBytes:   f.LocalBytes,
		OtherBytes:   f.OtherBytes,
		LocalPackets: f.LocalPackets,
		OtherPackets: f.OtherPackets,
		LocalRate:    f.LocalRate,
		OtherRate:    f.OtherRate,
		TotalBytes:   f.TotalBytes,
		TotalPackets: f.TotalPackets,
		TCP:          f.TCP,
	}
}

// stripAppID turns "10910.netify.google-chat" into "netify.google-chat", older agents prefix the ID.
func stripAppID(name string) string {
	id, rest, ok := strings.Cut(name, ".")
	if !ok || id == "" || strings.Trim(id, "0123456789") != "" {
		return name
	}
	return rest
}
