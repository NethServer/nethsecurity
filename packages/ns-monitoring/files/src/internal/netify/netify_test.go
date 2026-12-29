//
// Copyright (C) 2026 Nethesis S.r.l.
// SPDX-License-Identifier: GPL-2.0-only
//

package netify

import (
	"strings"
	"testing"
)

// Examples from the netifyd v5 flow, flow-stats and flow-purge schemas.
const (
	flowExample  = `{"flow":{"app_ip_override":false,"category":{"application":28,"domain":0,"local_network":0,"other_network":0,"overlay":0,"protocol":22},"conntrack":{"id":3603527535,"mark":0,"reply_dst_ip":"192.168.4.44","reply_dst_port":35636,"reply_src_ip":"192.200.0.102","reply_src_port":443},"detected_application":11354,"detected_application_name":"netify.tailscale","detected_protocol":196,"detected_protocol_name":"HTTP/S","detection_guessed":false,"detection_updated":false,"dhc_hit":false,"digest":"c4c07ca55baa19a7fe3652bcd356765a7...","digest_prev":["463c53093403fcce8eeb01df5b5125df66a0f53b"],"dns_host_name":"login.tailscale.com","fhc_hit":false,"first_seen_at":1772738467573,"host_server_name":"login.tailscale.com","ip_dscp":0,"ip_nat":false,"ip_protocol":6,"ip_version":4,"last_seen_at":1772738467684,"local_ip":"192.168.4.44","local_mac":"f8:e9:03:01:69:13","local_origin":true,"local_port":35636,"other_ip":"192.200.0.102","other_mac":"3c:7c:3f:a1:ed:58","other_port":443,"other_type":"remote","risks":{"ndpi_risk_score":0,"ndpi_risk_score_client":0,"ndpi_risk_score_server":0,"risks":[]},"soft_dissector":false,"ssl":{"alpn":["h2","http/1.1"],"cipher_suite":"0x0000","client_ja4":"t13d1817h2_e8a523a41297_...","client_sni":"login.tailscale.com","encrypted_ch_version":"0xfe0d","version":"0x0303"},"vlan_id":0},"interface":"wlp3s0","internal":true,"type":"flow"}`
	statsExample = `{"flow":{"detection_packets":2,"digest":"c3086c57745b...","digest_prev":["fcd1061d4c2ba844..."],"last_seen_at":1772665318561,"local_bytes":5559,"local_packets":6,"local_rate":5559,"other_bytes":913,"other_packets":6,"other_rate":913,"tcp":{"resets":0,"retrans":0,"seq_errors":0},"total_bytes":613175,"total_packets":1064},"interface":"wlp3s0","internal":true,"type":"flow_stats"}`
	purgeExample = `{"flow":{"detection_packets":12,"digest":"fb69e87ed3b...","digest_prev":["d7fddd35cc27..."],"last_seen_at":1772665905392,"local_bytes":0,"local_packets":0,"local_rate":387,"other_bytes":0,"other_packets":0,"other_rate":300,"tcp":{"resets":0,"retrans":0,"seq_errors":0},"total_bytes":13968,"total_packets":51},"interface":"wlp3s0","internal":true,"reason":"closed","type":"flow_purge"}`
)

func TestDecode(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantTypes []string
		wantErr   bool
	}{
		{name: "empty", body: ""},
		{name: "single flow", body: flowExample, wantTypes: []string{TypeFlow}},
		{name: "newline-delimited", body: flowExample + "\n" + statsExample + "\n" + purgeExample + "\n", wantTypes: []string{TypeFlow, TypeFlowStats, TypeFlowPurge}},
		{name: "concatenated", body: statsExample + purgeExample, wantTypes: []string{TypeFlowStats, TypeFlowPurge}},
		{name: "array", body: "[" + statsExample + "]", wantErr: true},
		{name: "truncated", body: statsExample[:20], wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			records, err := Decode(strings.NewReader(tt.body))
			if (err != nil) != tt.wantErr {
				t.Fatalf("Decode() error = %v, wantErr %v", err, tt.wantErr)
			}
			if len(records) != len(tt.wantTypes) {
				t.Fatalf("Decode() returned %d records, want %d", len(records), len(tt.wantTypes))
			}
			for i, rec := range records {
				if rec.Type != tt.wantTypes[i] {
					t.Errorf("record %d type = %q, want %q", i, rec.Type, tt.wantTypes[i])
				}
			}
		})
	}
}

func TestDecodeFields(t *testing.T) {
	records, err := Decode(strings.NewReader(flowExample + statsExample + purgeExample))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}

	flow := records[0].Flow
	if flow.DetectedApplicationName != "netify.tailscale" || flow.LocalIP != "192.168.4.44" || flow.OtherPort != 443 ||
		flow.Category.Application != 28 || flow.Conntrack.ID != 3603527535 || flow.FirstSeenAt != 1772738467573 {
		t.Errorf("flow fields not decoded: %+v", flow)
	}
	if stats := records[1].Flow; stats.LocalBytes != 5559 || stats.TotalBytes != 613175 || stats.LocalRate != 5559 {
		t.Errorf("flow_stats fields not decoded: %+v", stats)
	}
	if purge := records[2]; purge.Reason != "closed" || purge.Flow.TotalPackets != 51 {
		t.Errorf("flow_purge fields not decoded: %+v", purge)
	}
}
