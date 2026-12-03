//
// Copyright (C) 2026 Nethesis S.r.l.
// SPDX-License-Identifier: GPL-2.0-only
//

package main

import (
	"slices"
	"testing"
)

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
