//
// Copyright (C) 2026 Nethesis S.r.l.
// SPDX-License-Identifier: GPL-2.0-only
//

// Package netify decodes netifyd v5 flow telemetry records.
//
// Schemas: https://www.netify.ai/developer/agent/v5/schemas/netify-telemetry-flow.json,
// netify-telemetry-flow-stats.json and netify-telemetry-flow-purge.json.
package netify

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Record types sent on the flow stream.
const (
	TypeFlow            = "flow"
	TypeFlowDPIUpdate   = "flow_dpi_update"
	TypeFlowDPIComplete = "flow_dpi_complete"
	TypeFlowStats       = "flow_stats"
	TypeFlowPurge       = "flow_purge"
)

// Record is a single flow telemetry record.
type Record struct {
	Type      string `json:"type"`
	Interface string `json:"interface"`
	Internal  bool   `json:"internal"`
	// Reason is set on flow_purge only: "closed" or "expired".
	Reason string `json:"reason"`
	Flow   Flow   `json:"flow"`
}

// Flow holds the flow fields we keep. flow_stats and flow_purge carry only the
// digest, last_seen_at and counter fields.
type Flow struct {
	Digest     string   `json:"digest"`
	DigestPrev []string `json:"digest_prev"`

	FirstSeenAt int64 `json:"first_seen_at"`
	LastSeenAt  int64 `json:"last_seen_at"`

	IPProtocol int `json:"ip_protocol"`

	LocalIP     string `json:"local_ip"`
	LocalMAC    string `json:"local_mac"`
	LocalPort   int    `json:"local_port"`
	LocalOrigin bool   `json:"local_origin"`
	OtherIP     string `json:"other_ip"`
	OtherPort   int    `json:"other_port"`

	DetectedApplicationName string    `json:"detected_application_name"`
	DetectedProtocolName    string    `json:"detected_protocol_name"`
	DetectionGuessed        bool      `json:"detection_guessed"`
	Category                Category  `json:"category"`
	HostServerName          string    `json:"host_server_name"`
	DNSHostName             string    `json:"dns_host_name"`
	Conntrack               Conntrack `json:"conntrack"`
	NFQ                     NFQ       `json:"nfq"`
	// TCP is nil for non-TCP flows.
	TCP *TCP `json:"tcp"`

	LocalBytes   int64 `json:"local_bytes"`
	LocalPackets int64 `json:"local_packets"`
	OtherBytes   int64 `json:"other_bytes"`
	OtherPackets int64 `json:"other_packets"`
	// Rates are "number" in the flow schema and "integer" in the stats and purge schemas.
	LocalRate    float64 `json:"local_rate"`
	OtherRate    float64 `json:"other_rate"`
	TotalBytes   int64   `json:"total_bytes"`
	TotalPackets int64   `json:"total_packets"`
}

// Category holds the category IDs of a flow.
type Category struct {
	Application int `json:"application"`
	Protocol    int `json:"protocol"`
	Domain      int `json:"domain"`
}

// NFQ holds the interfaces of the packet queued by nfqueue.
type NFQ struct {
	SrcIface string `json:"src_iface"`
	DstIface string `json:"dst_iface"`
}

// TCP holds the TCP counters of flow_stats and flow_purge records.
type TCP struct {
	Resets    int64 `json:"resets"`
	Retrans   int64 `json:"retrans"`
	SeqErrors int64 `json:"seq_errors"`
}

// Conntrack holds the conntrack entry of a flow.
type Conntrack struct {
	ID int64 `json:"id"`
}

// Decode reads a stream of JSON records, either concatenated or newline-delimited.
func Decode(r io.Reader) ([]Record, error) {
	var records []Record
	dec := json.NewDecoder(r)
	for {
		var rec Record
		err := dec.Decode(&rec)
		if errors.Is(err, io.EOF) {
			return records, nil
		}
		if err != nil {
			return nil, fmt.Errorf("decode record %d: %w", len(records), err)
		}
		records = append(records, rec)
	}
}
