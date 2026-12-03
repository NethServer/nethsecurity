//
// Copyright (C) 2026 Nethesis S.r.l.
// SPDX-License-Identifier: GPL-2.0-only
//

// Package logging provides a slog handler writing "LEVEL - MSG key=value..." lines.
package logging

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
)

// Handler formats records as "LEVEL - MSG" followed by the attributes in slog text format.
type Handler struct {
	attrs slog.Handler
	buf   *bytes.Buffer
	mu    *sync.Mutex
	out   io.Writer
}

// NewHandler returns a Handler writing records at or above level to out.
func NewHandler(out io.Writer, level slog.Leveler) *Handler {
	buf := &bytes.Buffer{}
	return &Handler{
		attrs: slog.NewTextHandler(buf, &slog.HandlerOptions{
			Level:       level,
			ReplaceAttr: dropBuiltins,
		}),
		buf: buf,
		mu:  &sync.Mutex{},
		out: out,
	}
}

// Enabled reports whether the handler handles records at the given level.
func (h *Handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.attrs.Enabled(ctx, level)
}

// Handle writes the record as a single line.
func (h *Handler) Handle(ctx context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.buf.Reset()
	if err := h.attrs.Handle(ctx, r); err != nil {
		return err
	}

	line := r.Level.String() + " - " + r.Message
	if attrs := strings.TrimSuffix(h.buf.String(), "\n"); attrs != "" {
		line += " " + attrs
	}
	_, err := io.WriteString(h.out, line+"\n")
	return err
}

// WithAttrs returns a Handler that includes attrs in every record.
func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clone := *h
	clone.attrs = h.attrs.WithAttrs(attrs)
	return &clone
}

// WithGroup returns a Handler that nests subsequent attributes under name.
func (h *Handler) WithGroup(name string) slog.Handler {
	clone := *h
	clone.attrs = h.attrs.WithGroup(name)
	return &clone
}

func dropBuiltins(groups []string, a slog.Attr) slog.Attr {
	if len(groups) == 0 && (a.Key == slog.TimeKey || a.Key == slog.LevelKey || a.Key == slog.MessageKey) {
		return slog.Attr{}
	}
	return a
}
