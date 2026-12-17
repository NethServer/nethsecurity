//
// Copyright (C) 2026 Nethesis S.r.l.
// SPDX-License-Identifier: GPL-2.0-only
//

// Command ns-monitoring receives netifyd flow telemetry and saves it to SQLite.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/NethServer/nethsecurity/packages/ns-monitoring/internal/flows"
	"github.com/NethServer/nethsecurity/packages/ns-monitoring/internal/logging"
	"github.com/NethServer/nethsecurity/packages/ns-monitoring/internal/netify"
	"github.com/NethServer/nethsecurity/packages/ns-monitoring/internal/store"
)

const (
	maxBodySize     = 64 << 20
	sweepInterval   = time.Minute
	flowIdleTimeout = 5 * time.Minute
	subnetsInterval = time.Minute
	pruneInterval   = 5 * time.Minute
	shutdownTimeout = 5 * time.Second
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "address and port to listen on")
	dbPath := flag.String("db", "/mnt/data/ns-monitoring/flows.db", "path to the SQLite database")
	maxSize := flag.Int64("max-size", 0, "database size cap in bytes, 0 for none")
	var level slog.Level
	flag.TextVar(&level, "log-level", slog.LevelInfo, "minimum log level: debug, info, warn, error")
	flag.Parse()

	logger := slog.New(logging.NewHandler(os.Stderr, level))
	if err := run(*listen, *dbPath, *maxSize, logger); err != nil {
		logger.Error("server failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(addr, dbPath string, maxSize int64, logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	tracker := flows.NewTracker()

	var wg sync.WaitGroup
	wg.Go(func() { sweep(ctx, tracker, logger) })
	wg.Go(func() { every(ctx, subnetsInterval, func() { updateSubnets(ctx, st, logger) }) })
	wg.Go(func() {
		every(ctx, pruneInterval, func() {
			if err := st.Prune(ctx, time.Now(), maxSize); err != nil {
				logger.ErrorContext(ctx, "failed to prune", slog.Any("error", err))
			}
		})
	})

	mux := http.NewServeMux()
	mux.HandleFunc("POST /flows", handleFlows(logger, tracker, st))
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	// Before serving, or the first flows of LAN hosts would make IP-keyed devices.
	updateSubnets(ctx, st, logger)

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("listening", slog.String("addr", addr), slog.String("db", dbPath))
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err = <-serveErr:
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		err = server.Shutdown(shutdownCtx)
		cancel()
	}
	stop()
	wg.Wait()
	return err
}

func handleFlows(logger *slog.Logger, tracker *flows.Tracker, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodySize))
		if err != nil {
			logger.WarnContext(r.Context(), "failed to read body", slog.Any("error", err))
			http.Error(w, "failed to read body", http.StatusBadRequest)
			return
		}

		records, err := netify.Decode(bytes.NewReader(body))
		if err != nil {
			logger.WarnContext(r.Context(), "invalid flow records", slog.Any("error", err), slog.Int("bytes", len(body)))
			http.Error(w, "invalid flow records", http.StatusBadRequest)
			return
		}

		for i := range records {
			if prev := tracker.MovedFrom(&records[i].Flow); prev != "" {
				logger.WarnContext(r.Context(), "flow digest changed",
					slog.String("type", records[i].Type), slog.String("digest", records[i].Flow.Digest), slog.String("tracked", prev))
			}
		}

		events := tracker.Handle(records)
		// shortcut: written while netifyd waits, move to a queue if POSTs slow down.
		if err := st.Write(r.Context(), events); err != nil {
			logger.ErrorContext(r.Context(), "failed to write to sqlite", slog.Any("error", err))
		}
		logger.DebugContext(r.Context(), "received",
			slog.Int("bytes", len(body)),
			slog.Int("records", len(records)),
			slog.Int("events", len(events)),
			slog.String("head", string(body[:min(len(body), 300)])))
		w.WriteHeader(http.StatusOK)
	}
}

func sweep(ctx context.Context, tracker *flows.Tracker, logger *slog.Logger) {
	ticker := time.NewTicker(sweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			dropped := tracker.Sweep(time.Now().Add(-flowIdleTimeout).UnixMilli())
			logger.DebugContext(ctx, "swept", slog.Int("dropped", dropped), slog.Int("tracked", tracker.Len()))
		case <-ctx.Done():
			return
		}
	}
}

// every runs f now and then at each interval, until ctx is done.
func every(ctx context.Context, interval time.Duration, f func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		f()
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

func updateSubnets(ctx context.Context, st *store.Store, logger *slog.Logger) {
	out, err := exec.CommandContext(ctx, "ubus", "call", "network.interface", "dump").Output()
	if err != nil {
		logger.WarnContext(ctx, "failed to read interfaces", slog.Any("error", err))
		return
	}
	subnets, err := parseSubnets(out)
	if err != nil {
		logger.WarnContext(ctx, "failed to parse interfaces", slog.Any("error", err))
		return
	}
	st.SetSubnets(subnets)
}

type ubusAddress struct {
	Address string `json:"address"`
	Mask    int    `json:"mask"`
}

// parseSubnets returns the addresses of the interfaces in a "ubus call network.interface dump" output,
// each with its subnet's length.
func parseSubnets(dump []byte) ([]netip.Prefix, error) {
	var d struct {
		Interface []struct {
			IPv4     []ubusAddress `json:"ipv4-address"`
			IPv6     []ubusAddress `json:"ipv6-address"`
			IPv6Pref []ubusAddress `json:"ipv6-prefix-assignment"`
		} `json:"interface"`
	}
	if err := json.Unmarshal(dump, &d); err != nil {
		return nil, fmt.Errorf("decode interfaces: %w", err)
	}
	var subnets []netip.Prefix
	for _, iface := range d.Interface {
		for _, list := range [][]ubusAddress{iface.IPv4, iface.IPv6, iface.IPv6Pref} {
			for _, a := range list {
				addr, err := netip.ParseAddr(a.Address)
				if err != nil {
					continue
				}
				if p := netip.PrefixFrom(addr, a.Mask); p.IsValid() {
					subnets = append(subnets, p)
				}
			}
		}
	}
	return subnets, nil
}
