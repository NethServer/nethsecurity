//
// Copyright (C) 2026 Nethesis S.r.l.
// SPDX-License-Identifier: GPL-2.0-only
//

// Package store writes flow events to SQLite: the devices seen, one row per flow, one sample per
// stats or purge, and traffic per endpoint, device and application summed in 1 minute, 15 minutes and 1 hour buckets.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/NethServer/nethsecurity/packages/ns-monitoring/internal/flows"

	// Registers the "sqlite" driver.
	_ "modernc.org/sqlite"
)

// TODO: Fill hostname and static flag of devices in store.go from DHCP leases
// Times are unix milliseconds. A device is keyed by MAC when its IP is on an attached subnet,
// by IP otherwise. An endpoint is what a device talks to: flows from different ports share it.
const schema = `
CREATE TABLE IF NOT EXISTS devices (
	id INTEGER PRIMARY KEY,
	key TEXT NOT NULL UNIQUE, mac TEXT,
	first_seen INTEGER NOT NULL, last_seen INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS device_addresses (
	device_id INTEGER NOT NULL REFERENCES devices(id), ip TEXT NOT NULL,
	first_seen INTEGER NOT NULL, last_seen INTEGER NOT NULL,
	PRIMARY KEY (device_id, ip)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS device_addresses_ip ON device_addresses(ip);
CREATE TABLE IF NOT EXISTS endpoints (
	id INTEGER PRIMARY KEY,
	device_id INTEGER NOT NULL REFERENCES devices(id),
	application TEXT NOT NULL, protocol TEXT NOT NULL, remote TEXT NOT NULL,
	nfq_src_iface TEXT NOT NULL, nfq_dst_iface TEXT NOT NULL,
	first_seen INTEGER NOT NULL, last_seen INTEGER NOT NULL,
	UNIQUE (device_id, application, protocol, remote, nfq_src_iface, nfq_dst_iface)
);
CREATE INDEX IF NOT EXISTS endpoints_remote ON endpoints(remote);
CREATE TABLE IF NOT EXISTS flows (
	id INTEGER PRIMARY KEY,
	digest TEXT NOT NULL UNIQUE,
	endpoint_id INTEGER NOT NULL REFERENCES endpoints(id),
	internal INTEGER, ip_protocol INTEGER, local_origin INTEGER,
	local_ip TEXT, local_mac TEXT, local_port INTEGER, other_ip TEXT, other_port INTEGER,
	detection_guessed INTEGER, category_application INTEGER, category_protocol INTEGER, category_domain INTEGER,
	conntrack_id INTEGER,
	first_seen_at INTEGER, last_seen_at INTEGER, ended_at INTEGER, reason TEXT,
	local_bytes INTEGER NOT NULL DEFAULT 0, other_bytes INTEGER NOT NULL DEFAULT 0,
	total_bytes INTEGER, total_packets INTEGER
);
CREATE INDEX IF NOT EXISTS flows_last_seen ON flows(last_seen_at);
CREATE INDEX IF NOT EXISTS flows_first_seen ON flows(first_seen_at);
CREATE INDEX IF NOT EXISTS flows_endpoint ON flows(endpoint_id);
CREATE TABLE IF NOT EXISTS samples (
	flow_id INTEGER NOT NULL,
	ts INTEGER NOT NULL,
	local_bytes INTEGER, other_bytes INTEGER, local_packets INTEGER, other_packets INTEGER,
	tcp_resets INTEGER, tcp_retrans INTEGER, tcp_seq_errors INTEGER,
	PRIMARY KEY (flow_id, ts)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS samples_ts ON samples(ts);
CREATE TABLE IF NOT EXISTS traffic_1m (
	ts INTEGER NOT NULL, endpoint_id INTEGER NOT NULL,
	local_bytes INTEGER, other_bytes INTEGER, local_packets INTEGER, other_packets INTEGER,
	PRIMARY KEY (ts, endpoint_id)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS traffic_15m (
	ts INTEGER NOT NULL, endpoint_id INTEGER NOT NULL,
	local_bytes INTEGER, other_bytes INTEGER, local_packets INTEGER, other_packets INTEGER,
	PRIMARY KEY (ts, endpoint_id)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS traffic_1h (
	ts INTEGER NOT NULL, endpoint_id INTEGER NOT NULL,
	local_bytes INTEGER, other_bytes INTEGER, local_packets INTEGER, other_packets INTEGER,
	PRIMARY KEY (ts, endpoint_id)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS device_traffic_1m (
	ts INTEGER NOT NULL, device_id INTEGER NOT NULL,
	local_bytes INTEGER, other_bytes INTEGER, local_packets INTEGER, other_packets INTEGER, flows INTEGER,
	PRIMARY KEY (ts, device_id)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS device_traffic_15m (
	ts INTEGER NOT NULL, device_id INTEGER NOT NULL,
	local_bytes INTEGER, other_bytes INTEGER, local_packets INTEGER, other_packets INTEGER, flows INTEGER,
	PRIMARY KEY (ts, device_id)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS device_traffic_1h (
	ts INTEGER NOT NULL, device_id INTEGER NOT NULL,
	local_bytes INTEGER, other_bytes INTEGER, local_packets INTEGER, other_packets INTEGER, flows INTEGER,
	PRIMARY KEY (ts, device_id)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS application_traffic_1m (
	ts INTEGER NOT NULL, application TEXT NOT NULL,
	local_bytes INTEGER, other_bytes INTEGER, local_packets INTEGER, other_packets INTEGER,
	PRIMARY KEY (ts, application)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS application_traffic_15m (
	ts INTEGER NOT NULL, application TEXT NOT NULL,
	local_bytes INTEGER, other_bytes INTEGER, local_packets INTEGER, other_packets INTEGER,
	PRIMARY KEY (ts, application)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS application_traffic_1h (
	ts INTEGER NOT NULL, application TEXT NOT NULL,
	local_bytes INTEGER, other_bytes INTEGER, local_packets INTEGER, other_packets INTEGER,
	PRIMARY KEY (ts, application)
) WITHOUT ROWID;
`

// DO UPDATE instead of DO NOTHING, so RETURNING gives the id of an existing row too.
const upsertDevice = `INSERT INTO devices (key, mac, first_seen, last_seen) VALUES (?, ?, ?, ?)
ON CONFLICT(key) DO UPDATE SET last_seen = max(last_seen, excluded.last_seen)
RETURNING id`

const upsertAddress = `INSERT INTO device_addresses (device_id, ip, first_seen, last_seen) VALUES (?, ?, ?, ?)
ON CONFLICT DO UPDATE SET last_seen = max(last_seen, excluded.last_seen)`

const upsertEndpoint = `INSERT INTO endpoints (
	device_id, application, protocol, remote, nfq_src_iface, nfq_dst_iface, first_seen, last_seen
) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT DO UPDATE SET last_seen = max(last_seen, excluded.last_seen)
RETURNING id`

const upsertFlow = `INSERT INTO flows (
	digest, endpoint_id, internal, ip_protocol, local_origin, local_ip, local_mac, local_port, other_ip, other_port,
	detection_guessed, category_application, category_protocol, category_domain, conntrack_id,
	first_seen_at, last_seen_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(digest) DO UPDATE SET
	endpoint_id = excluded.endpoint_id, last_seen_at = excluded.last_seen_at,
	detection_guessed = excluded.detection_guessed, category_application = excluded.category_application,
	category_protocol = excluded.category_protocol, category_domain = excluded.category_domain,
	conntrack_id = excluded.conntrack_id`

// A purge can land on the same ts as the last stats.
const upsertSample = `INSERT INTO samples (
	flow_id, ts, local_bytes, other_bytes, local_packets, other_packets, tcp_resets, tcp_retrans, tcp_seq_errors
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT DO UPDATE SET
	local_bytes = local_bytes + excluded.local_bytes, other_bytes = other_bytes + excluded.other_bytes,
	local_packets = local_packets + excluded.local_packets, other_packets = other_packets + excluded.other_packets,
	tcp_resets = coalesce(excluded.tcp_resets, tcp_resets), tcp_retrans = coalesce(excluded.tcp_retrans, tcp_retrans),
	tcp_seq_errors = coalesce(excluded.tcp_seq_errors, tcp_seq_errors)`

const upsertTraffic = `INSERT INTO %s (ts, endpoint_id, local_bytes, other_bytes, local_packets, other_packets)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT DO UPDATE SET
	local_bytes = local_bytes + excluded.local_bytes, other_bytes = other_bytes + excluded.other_bytes,
	local_packets = local_packets + excluded.local_packets, other_packets = other_packets + excluded.other_packets`

// flows counts the flows started in the bucket.
const upsertDeviceTraffic = `INSERT INTO device_%s (ts, device_id, local_bytes, other_bytes, local_packets, other_packets, flows)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT DO UPDATE SET
	local_bytes = local_bytes + excluded.local_bytes, other_bytes = other_bytes + excluded.other_bytes,
	local_packets = local_packets + excluded.local_packets, other_packets = other_packets + excluded.other_packets,
	flows = flows + excluded.flows`

const upsertApplicationTraffic = `INSERT INTO application_%s (ts, application, local_bytes, other_bytes, local_packets, other_packets)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT DO UPDATE SET
	local_bytes = local_bytes + excluded.local_bytes, other_bytes = other_bytes + excluded.other_bytes,
	local_packets = local_packets + excluded.local_packets, other_packets = other_packets + excluded.other_packets`

// UnitKey is the device key of the firewall itself, for flows on any of its own addresses.
const UnitKey = "unit"

const day = 24 * time.Hour

// FlowRetention is how long single flows and their samples are kept.
const FlowRetention = 30 * day

// Each tier is summed per endpoint in its table, per device in device_<name> and per application in application_<name>.
var trafficTables = []struct {
	name      string
	bucket    int64
	retention time.Duration
}{
	{"traffic_1m", 60_000, 2 * day},
	{"traffic_15m", 15 * 60_000, 30 * day},
	{"traffic_1h", 60 * 60_000, 365 * day},
}

// Store is a SQLite flow database.
type Store struct {
	db *sql.DB

	mu      sync.Mutex
	subnets []netip.Prefix
	// devices caches device ids by key, cleared when a write fails or devices are pruned.
	devices map[string]int64
}

// Open opens the database at path, creating the directory and schema if missing.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	// auto_vacuum has to come before WAL, it only applies to a database with no tables yet.
	db, err := sql.Open("sqlite", path+"?_pragma=auto_vacuum(INCREMENTAL)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	return &Store{db: db, devices: make(map[string]int64)}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// SetSubnets sets the firewall's addresses with their subnet's length: a local MAC identifies the
// device only inside those subnets.
func (s *Store) SetSubnets(subnets []netip.Prefix) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subnets = subnets
}

// Write applies events in a single transaction.
func (s *Store) Write(ctx context.Context, events []flows.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	err := s.write(ctx, events)
	if err != nil {
		// The cache may hold ids of devices the rollback removed.
		clear(s.devices)
	}
	return err
}

func (s *Store) write(ctx context.Context, events []flows.Event) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	sums := map[rollupKey]traffic{}
	for i := range events {
		ev := &events[i]
		switch ev.Type {
		case flows.TypeFlow:
			err = s.writeFlow(ctx, tx, ev)
		case flows.TypeStats, flows.TypePurge:
			err = writeCounters(ctx, tx, ev, sums)
		}
		if err != nil {
			return fmt.Errorf("write %s %s: %w", ev.Type, ev.Digest, err)
		}
	}
	if err := writeRollups(ctx, tx, sums); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// deviceKey returns UnitKey for the firewall's own addresses, the MAC when ip is on an attached subnet,
// since behind a router the MAC is the router's, and the IP otherwise.
func (s *Store) deviceKey(mac, ip string) (key, keyMAC string) {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip, ""
	}
	addr = addr.Unmap()
	for _, p := range s.subnets {
		if p.Addr() == addr {
			return UnitKey, ""
		}
	}
	if mac == "" || mac == "00:00:00:00:00:00" {
		return ip, ""
	}
	for _, p := range s.subnets {
		if p.Contains(addr) {
			return mac, mac
		}
	}
	return ip, ""
}

func (s *Store) writeDevice(ctx context.Context, tx *sql.Tx, mac, ip string, t int64) (int64, error) {
	key, keyMAC := s.deviceKey(mac, ip)
	id, ok := s.devices[key]
	if !ok {
		var macArg any
		if keyMAC != "" {
			macArg = keyMAC
		}
		if err := tx.QueryRowContext(ctx, upsertDevice, key, macArg, t, t).Scan(&id); err != nil {
			return 0, fmt.Errorf("device: %w", err)
		}
		s.devices[key] = id
	} else if _, err := tx.ExecContext(ctx, `UPDATE devices SET last_seen = max(last_seen, ?) WHERE id = ?`, t, id); err != nil {
		return 0, fmt.Errorf("device: %w", err)
	}
	if _, err := tx.ExecContext(ctx, upsertAddress, id, ip, t, t); err != nil {
		return 0, fmt.Errorf("device address: %w", err)
	}
	return id, nil
}

func (s *Store) writeFlow(ctx context.Context, tx *sql.Tx, ev *flows.Event) error {
	m := ev.Meta
	// shortcut: device and endpoint last_seen move on DPI events only, not on every stats of long flows.
	deviceID, err := s.writeDevice(ctx, tx, m.LocalMAC, m.LocalIP, ev.Time)
	if err != nil {
		return err
	}

	remote := m.Host
	if remote == "" {
		remote = m.OtherIP
	}
	var endpointID int64
	err = tx.QueryRowContext(ctx, upsertEndpoint,
		deviceID, m.Application, m.Protocol, remote, m.NFQSrcIface, m.NFQDstIface, ev.Time, ev.Time,
	).Scan(&endpointID)
	if err != nil {
		return fmt.Errorf("endpoint: %w", err)
	}

	var known bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM flows WHERE digest = ?)`, ev.Digest).Scan(&known); err != nil {
		return fmt.Errorf("flow exists: %w", err)
	}

	_, err = tx.ExecContext(ctx, upsertFlow,
		ev.Digest, endpointID, m.Internal, m.IPProtocol, m.LocalOrigin, m.LocalIP, m.LocalMAC, m.LocalPort,
		m.OtherIP, m.OtherPort, m.DetectionGuessed, m.CategoryApplication, m.CategoryProtocol, m.CategoryDomain,
		m.ConntrackID, m.FirstSeenAt, ev.Time)
	if err != nil || known {
		return err
	}

	for _, t := range trafficTables {
		_, err = tx.ExecContext(ctx, fmt.Sprintf(upsertDeviceTraffic, t.name),
			m.FirstSeenAt-m.FirstSeenAt%t.bucket, deviceID, 0, 0, 0, 0, 1)
		if err != nil {
			return fmt.Errorf("device_%s: %w", t.name, err)
		}
	}
	return nil
}

// rollupKey is one row of a traffic table: prefix is "", "device_" or "application_", tier indexes trafficTables,
// id is the endpoint or device id and application is set for application tables only.
type rollupKey struct {
	prefix      string
	tier        int
	ts          int64
	id          int64
	application string
}

type traffic struct {
	localBytes, otherBytes, localPackets, otherPackets int64
}

func writeCounters(ctx context.Context, tx *sql.Tx, ev *flows.Event, sums map[rollupKey]traffic) error {
	var flowID, endpointID, deviceID int64
	var application string
	err := tx.QueryRowContext(ctx, `SELECT f.id, f.endpoint_id, e.device_id, e.application FROM flows f
		JOIN endpoints e ON e.id = f.endpoint_id WHERE f.digest = ?`, ev.Digest).Scan(&flowID, &endpointID, &deviceID, &application)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	c := ev.Counters
	var ended, reason any
	if ev.Type == flows.TypePurge {
		ended, reason = ev.Time, ev.Reason
	}
	_, err = tx.ExecContext(ctx, `UPDATE flows SET last_seen_at = ?, ended_at = coalesce(?, ended_at), reason = coalesce(?, reason),
		local_bytes = local_bytes + ?, other_bytes = other_bytes + ?, total_bytes = ?, total_packets = ? WHERE id = ?`,
		ev.Time, ended, reason, c.LocalBytes, c.OtherBytes, c.TotalBytes, c.TotalPackets, flowID)
	if err != nil {
		return err
	}

	// Counters are deltas since the previous record, most purges carry nothing.
	if c.LocalBytes+c.OtherBytes+c.LocalPackets+c.OtherPackets == 0 {
		return nil
	}

	var resets, retrans, seqErrors any
	if c.TCP != nil {
		resets, retrans, seqErrors = c.TCP.Resets, c.TCP.Retrans, c.TCP.SeqErrors
	}
	_, err = tx.ExecContext(ctx, upsertSample,
		flowID, ev.Time, c.LocalBytes, c.OtherBytes, c.LocalPackets, c.OtherPackets, resets, retrans, seqErrors)
	if err != nil {
		return fmt.Errorf("sample: %w", err)
	}

	for tier, t := range trafficTables {
		ts := ev.Time - ev.Time%t.bucket
		for _, k := range []rollupKey{
			{prefix: "", tier: tier, ts: ts, id: endpointID},
			{prefix: "device_", tier: tier, ts: ts, id: deviceID},
			{prefix: "application_", tier: tier, ts: ts, application: application},
		} {
			sum := sums[k]
			sum.localBytes += c.LocalBytes
			sum.otherBytes += c.OtherBytes
			sum.localPackets += c.LocalPackets
			sum.otherPackets += c.OtherPackets
			sums[k] = sum
		}
	}
	return nil
}

// writeRollups upserts the batch's sums, once per traffic table row.
func writeRollups(ctx context.Context, tx *sql.Tx, sums map[rollupKey]traffic) error {
	for k, v := range sums {
		table := k.prefix + trafficTables[k.tier].name
		var err error
		switch k.prefix {
		case "":
			_, err = tx.ExecContext(ctx, fmt.Sprintf(upsertTraffic, trafficTables[k.tier].name),
				k.ts, k.id, v.localBytes, v.otherBytes, v.localPackets, v.otherPackets)
		case "device_":
			_, err = tx.ExecContext(ctx, fmt.Sprintf(upsertDeviceTraffic, trafficTables[k.tier].name),
				k.ts, k.id, v.localBytes, v.otherBytes, v.localPackets, v.otherPackets, 0)
		case "application_":
			_, err = tx.ExecContext(ctx, fmt.Sprintf(upsertApplicationTraffic, trafficTables[k.tier].name),
				k.ts, k.application, v.localBytes, v.otherBytes, v.localPackets, v.otherPackets)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
	}
	return nil
}
