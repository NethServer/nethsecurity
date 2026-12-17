#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

.PHONY: build static test lint fmt

build:
	go build -o ns-monitoring ./cmd/ns-monitoring

# static x86_64 binary to copy on a test firewall
static:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o ns-monitoring ./cmd/ns-monitoring

test:
	go test ./...

lint:
	golangci-lint run

fmt:
	golangci-lint fmt
