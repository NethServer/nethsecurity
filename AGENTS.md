# AGENTS.md

## Project Overview

**NethSecurity** is an OpenWrt-based Linux firewall, built inside a rootless Podman container. Read `build.conf.defaults` for the current versions — `OWRT_VERSION` (OpenWrt) and `NETHSECURITY_VERSION` (NethSecurity). Never assume either from memory or from versions quoted elsewhere; check upstream sources against the tag `OWRT_VERSION` names.

---

## Skills Activation

This project has domain-specific skills available. You MUST activate the relevant skill whenever you work in that domain—don't wait until you're stuck.

- `netifyd` — **ACTIVATE** when working with the netifyd DPI daemon. Triggers: `/etc/netifyd` config, `plugins.d` loaders, `netify-proc-*`/`netify-sink-*` plugins, flow-actions rules, criteria/flow expressions, address groups, nfqueue capture, DPI conntrack labels, netify telemetry, or when user mentions netifyd, netify, DPI or flow actions. Fetches the live Netify v5 docs index; covers the config graph, plugin wiring, and which files are generated.
- `ns-background-work` — **ACTIVATE** when something must run on its own on the device. Triggers: periodic jobs, cron entries, procd init scripts (daemon or one-shot), running at boot or on UCI change, hotplug iface handlers, uci-defaults that register cron or enable services, or when user mentions service, cron, schedule, "every N minutes", startup. Covers picking the mechanism, templates, apk install/upgrade/remove behavior and which existing examples not to copy.
- `ns-state-and-persistence` — **ACTIVATE** when deciding where a package keeps config, secrets, runtime state or growing data. Triggers: new UCI config or option, `conffiles`, `/lib/upgrade/keep.d`, `/etc/sysupgrade.conf`, writing under `/var`, `/tmp` or `/mnt/data`, `ns-storage`, `sync-data`, or questions about surviving upgrade, backup/restore or HA sync. Covers the filesystem layout, the shared sysupgrade/backup/HA keep list, UCI migrations, secrets handling and storage fallback.
- `ns-firewall-integration` — **ACTIVATE** when a change touches the firewall. Triggers: opening ports, allow/deny rules, zones, forwardings, NAT/redirect/netmap, packet marking/labels/logging, `/etc/config/firewall`, `/usr/share/nftables.d`, `fw4`, `nft`, `ns_tag`, `ns_link`, `system_rule`, templates database. Covers fw4 UCI via `nethsec.firewall` vs nft snippets, include positions, generated snippets with validation, and which existing patterns not to copy.
- `ns-code-placement` — **ACTIVATE** when deciding where logic goes or reacting to a UCI change on Apply. Triggers: new Python logic or API method, `packages/python3-nethsec`, library tests, `ns.commit`, pre/post-commit hooks, keeping two configs consistent, "do X when the user saves". Covers library vs API vs hook vs procd trigger, how `ns.commit` exec's hooks and its gotchas, library tests and release, and which existing hooks/APIs not to copy.
- `ns-platform-integration` — **ACTIVATE** when adding or changing a daemon, cron job or feature on the device. Triggers: HA/keepalived master-backup behavior, `/etc/hotplug.d/keepalived`, `ns-ha`, telegraf inputs, vmalert rules, `MONITORED_SERVICES`, service-down alerts, logging (`logger`, rsyslog, `/var/log/messages`), controller or my.nethesis.it visibility, `ns-plug`, inventory `fact_*`, `ns.controller` dumps. Covers which platform services a package must plug into, package-owned hotplug/metric/alert files, and which existing layouts not to copy.
- `ns-api` — **ACTIVATE** when writing, modifying, or reviewing Python RPCD API scripts. Triggers: creating or updating `ns.*` RPCD API endpoints, handling UCI configuration changes, managing pre/post-commit hooks, defining ACL permissions, documenting methods in OpenAPI 3.1.0, or when user mentions ns-api, API endpoints, hooks, or references `/usr/libexec/rpcd/ns.` files. Covers stdin/stdout JSON protocol, error handling, naming conventions, code style, and spec file updates.
- `openwrt-package` — **ACTIVATE** when creating or modifying OpenWrt `ns-*` packages. Triggers: building new packages for NethSecurity, managing package dependencies, patching upstream feeds, modifying Makefiles, or when user mentions Makefile, package structure, config fragments, or upstream patches. Covers naming conventions, required Makefile fields, architecture selection, external version management, and patch workflows.
- `openwrt-package-update` — **ACTIVATE** when updating forked OpenWrt packages from the upstream feed (adblock, mwan3, banip, etc.). Triggers: updating non-ns- packages, comparing local forks against openwrt/packages, merging upstream improvements, or when user mentions upstream package updates. Auto-discovers packages; extracts old/new snapshots for side-by-side comparison; guides cross-package impact detection.
- `python-nethsecurity` — **ACTIVATE** when writing or modifying Python scripts for NethSecurity packages. Triggers: creating new Python scripts, configuring package build systems, writing utilities, or when user mentions Python code in packages/ns-* or references Python scripts in the NethSecurity package tree. Covers shebang, license headers, extension handling, ruff compliance, available modules, and UCI commit conventions.

---

## Build System

**Do not commit `build.conf`** — it is git-ignored. `build-nethsec.sh` loads `build.conf.defaults` (tracked), then `build.conf` as local overrides: copy it from `build.conf.defaults` and edit locally.

**For build verification, prefer GitHub Actions** — inspect CI status and logs via the GitHub MCP server (`github-mcp-server-actions_list`, `github-mcp-server-actions_get`, `github-mcp-server-get_job_logs`). Only run a local build if explicitly required.

```bash
# Full image build
./build-nethsec.sh

# Interactive shell inside the build container
./build-nethsec.sh bash

# Run single package compilation
# (Inside container shell:)
make package/feeds/nethsecurity/ns-<name>/{download,compile} V=sc

# Interactive menuconfig
./build-nethsec.sh make menuconfig
```

Output: `bin/` (image + packages) and `build-logs/`.

**Build system is pure OpenWrt `make`** — no npm, pip, go build, or other language-specific tooling. All derivation runs inside the container.

**Docs preview** (only when a local docs build is explicitly needed): see
[`docs/README.md`](docs/README.md). The `github-pages` gems do not build on
recent host Ruby (4.x), so the site is built in a `ruby:3.3` container and the
`python3-nethsec` API docs are generated on top with pydoctor; the built
`_site` is then served statically.

---

## High-level Architecture

- `build-nethsec.sh` builds a Podman-based builder image from `builder/Containerfile`, clones OpenWrt, injects the local `packages/` tree as the `nethsecurity` feed, copies `config/`, `files/`, and `patches/`, then runs the OpenWrt build.
- `builder/configure-build.sh` assembles the final `.config` by concatenating every `config/*.conf` fragment, appending `config/targets/<target>.conf`, writing version metadata, and running `make defconfig`.
- `builder/apply-patches.sh` strips the `patches/` prefix and applies each patch into the matching upstream source directory.
- `files/` is the rootfs overlay for the final image. `files/etc/uci-defaults` holds first-boot defaults.
- Runtime web stack: **nginx** serves `ns-ui` from `/www-ns` and proxies `/api/` → **ns-api-server** on `127.0.0.1:8090`; `ns-api-server` handles auth/JWT and forwards calls to ubus/rpcd handlers.
- System monitoring alerts, including HA alerts, follow the Telegraf → Victoria Metrics/vmalert -> Mimir.
- Every syslog line is cleaned up once by `/etc/rsyslog.d/rules.conf` (rsyslog package) before any output: app without version, trimmed message, and the hostname fixed to UCI `system.hostname` by `rsyslog.init`, never the DNS-resolved FQDN. Packages ship their own rules in `/etc/rsyslog.d/rules.d/<pkg>.conf` to change `$.app`, `$.msg`, `$.sev` or set `$.drop`, and every output (log files, forwarders, controller, Victoria Logs) uses the `ns-file`, `ns-rfc3164` or `ns-rfc5424` template built from those fields. The cleanup runs before `/etc/rsyslog.conf` too, and file and forward actions without a template default to `ns-file` and `ns-rfc3164`, so custom rules get clean logs as well. Selectors still filter on the original severity.
- Many local packages are thin wrappers around upstream code. When changing behavior in one of those areas, inspect the matching upstream repo first and treat the local package as integration glue.

---

## Repository Structure

| Directory | Content |
|---|---|
| `packages/` | Custom OpenWrt feed; 37 `ns-*` packages |
| `config/` | Diffconfig fragments per feature; `config/targets/<arch>.conf` for arch-specific config |
| `files/` | Filesystem overlay copied verbatim into image |
| `patches/` | Patches applied to upstream OpenWrt feeds |
| `.github/workflows/` | CI/CD (build-image, cleanup, docs, etc.) |
| `.agents/skills/` | Agent skills (`<name>/SKILL.md`) |
| `tools/` | Maintenance helpers, e.g. `netifyd-update/netifyd-update.py` |

---

## Package Conventions

- **All custom packages use `ns-` prefix** (e.g., `ns-firewall`, `ns-api`).
- Set `CATEGORY:=NethSecurity` and `SECTION:=base` in Makefile.
- Use `PKGARCH:=all` for architecture-independent packages (pure Python, shell scripts, etc.).
- **Do not set `PKG_SOURCE_URL`** when package code lives in this repo. Set it only when fetching from external GitHub releases.
- Install wrappers and hooks that are not meant to be run by hand in `/usr/libexec`, not in `/usr/sbin` or `/usr/bin`.
- To add a package to the image, create a corresponding `config/<feature>.conf` fragment that enables it at build time.
- Renovate manages external package versions via magic comments in Makefiles: `# renovate: datasource=github-tags depName=Org/Repo`
- `packages/netifyd` is download-only: prebuilt per-arch binaries, filenames and hashes in `netify-dist.mk`, regenerated by `tools/netifyd-update/netifyd-update.py`. No compile step.
- Subscription status (`ns.subscription info`) is read from the `/etc/ns-plug/subscription.json` cache kept by `subscription-info` in `ns-plug`; everything else only checks `ns-plug.config.system_id`.
- `packages/python3-nethsec/` (the `nethsec` Python library used by all `ns.*` API scripts) is vendored in this repo, not fetched from an external project — read `packages/python3-nethsec/src/nethsec/` directly rather than looking it up on GitHub.
- fail2ban comes from upstream `net/fail2ban` in the pinned packages feed, patched to skip the fw3-era firewall include that restarts it on every firewall reload (`patches/feeds/packages/100-fail2ban-no-firewall-include.patch`) and to keep its DB on the data storage when mounted, else in `/var/run/fail2ban` (`patches/feeds/packages/101-fail2ban-data-storage.patch`); its jails, filters, `ns-insights` action, `ts-fail2ban` generator and `30-fail2ban` hotplug restart live in `ns-threat_shield`.
- TLS clients and servers are built on OpenSSL for the post-quantum `X25519MLKEM768` key exchange: `apk-openssl` and `libustream-openssl` replace the mbedTLS defaults (`config/tls-backend.conf`), and dropbear enables `mlkem768x25519-sha256` in `config/dropbear.conf`. msmtp still uses GnuTLS. Don't add packages built on mbedTLS or GnuTLS. See `docs/design/pqc.md`.
- New VPNs get post-quantum defaults from the API (OpenVPN `tls_groups` and RSA 4096); never change the crypto of an existing tunnel on update or on an edit that doesn't ask for it, both ends must change together. See `docs/design/pqc.md`.

---

## ns-api (Python3 RPCD Scripts)

APIs are Python 3 scripts placed at `/usr/libexec/rpcd/ns.<name>` on the device.

**Protocol:**
- Called with `list` argument → print JSON listing all methods and parameter schemas.
- Called with `call <method>` → read JSON from stdin, write JSON to stdout.
- **APIs must not commit UCI changes** — callers invoke `ns.commit` separately.

**Error format:**
```json
{ "error": "snake_case_error_code" }
```

**Validation error format:**
```json
{ "validation": { "errors": [{ "parameter": "field", "message": "code", "value": "..." }] } }
```

**Hooks:**
- Pre-commit hooks: `/usr/libexec/ns-api/pre-commit/`
- Post-commit hooks: `/usr/libexec/ns-api/post-commit/`
- Hooks run as part of `ns.commit commit` but do not abort on failure; errors returned in response JSON.

**ACL files:**
- Paired with each handler: `ns.NAME.json` installed to `/usr/share/rpcd/acl.d/`.
- Consistently leave `"write": {}` empty and declare ubus permissions under `"read": { "ubus": ... }`.
- `ns-api-server` runs `ns.*` scripts directly, so rpcd ACLs don't restrict what a logged user can call.

**Authorization:**
- `ns-api-server` only authenticates, it passes the caller's username to `ns.*` scripts in `NS_API_USER`.
- Restrict a method to superusers (`root`, the controller and remote support accounts) with `nethsec.users.caller_is_superuser()` and return `{"error": "forbidden"}` otherwise. See `docs/design/admin_users.md`.

**UCI conventions:**
- Zones: `ns_<zonename>` (e.g., `ns_lan`, `ns_guest`).
- Firewall rule IDs: prefix `ns_` (e.g., `ns_206325d3`); system rules flagged `system_rule: true`.

---

## Testing

**No automated test suite.** Testing is manual on a live device:

```bash
# Via api-cli (default creds: root / Nethesis,1234):
api-cli ns.dashboard system-info
api-cli ns.dashboard counter --data '{"service":"hosts"}'
api-cli ns.firewall list-forward-rules

# Via ubus:
ubus call ns.firewall list-zones
```

For UI development against a live device, enable CORS by changing `/etc/init.d/ns-api-server`:
```
GIN_MODE=debug  # (instead of release)
# Then restart: /etc/init.d/ns-api-server restart
```

---

## Release & CI

| Trigger | Channel | Version |
|---|---|---|
| Push to `main` | `dev` | `<base>-dev.<run>.<timestamp>.<hash>` |
| Push to `staging` | `staging` | `<base>` |
| Push to `release` | `stable` | `<base>` |
| PR branch | branch-named | `<base>-PR<pr_number>.<run>.<timestamp>.<hash>` |

**Don't touch `PKG_VERSION` or `PKG_RELEASE` unless asked.** Feature and fix changes leave package versions as they are, bumps go in a dedicated release commit.

**Package/Image release:**

Don't bump `PKG_VERSION` or `PKG_RELEASE` as part of a change unless explicitly told to. Versions are bumped at the end, when preparing the release.

1. Bump `PKG_VERSION` or `PKG_RELEASE` in `packages/<name>/Makefile`.
2. Merge the tested change to `release`.
3. The `release` branch push publishes the stable channel automatically.

**Build volumes** (persistent, deleted weekly): `nethsecurity_builder_${OWRT_VERSION}_{build,staging,cache,downloads,dl}`.

---

## License Header

Every Nethesis-authored source file must include:

```
#
# Copyright (C) <YEAR> Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#
```

This applies to all source files: Python scripts, shell scripts, Makefiles, Go code, and any other authored source.

---

## Code Quality

**Python linting and formatting:** New Python files must pass `ruff check` and `ruff format --check`. See `ruff.toml` for configuration.

```bash
ruff check packages/ns-api/files/my_script.py
ruff format --check packages/ns-api/files/my_script.py
```

Existing Python files (listed in `ruff.toml` under `extend-exclude`) are grandfathered in and exempt from checking. Fix them incrementally as desired.

---

## API Documentation

**After any API change, update `packages/ns-api/README.md`** to reflect new or modified methods and schemas. The README is the canonical API reference for all `ns.*` methods.

---

## Key External Repositories

| Repo | Purpose |
|---|---|
| [NethServer/nethsecurity-ui](https://github.com/NethServer/nethsecurity-ui) | Vue 3 + Tailwind CSS management UI (standalone + controller modes); built as `ns-ui` package |
| [NethServer/nethsecurity-monitoring](https://github.com/NethServer/nethsecurity-monitoring) | Go monitoring tools (ns-flows); reads netifyd flows, exposes REST API on localhost:8080 |
| [openwrt/openwrt](https://github.com/openwrt/openwrt) | OpenWrt base |
| [openwrt/packages](https://github.com/openwrt/packages) | OpenWrt package repository |
| [NethServer/nethsecurity-controller](https://github.com/NethServer/nethsecurity-controller) | Firewall registration, VPN/proxy routing, and how the firewall connects to and calls the controller. |
| [NethServer/ns8-nethsecurity-controller](https://github.com/NethServer/ns8-nethsecurity-controller) | NS8 deployment details, extra Loki/Grafana/Prometheus/WebSSH components, and controller packaging. |
| [Netify Agent v5 docs index](https://www.netify.ai/developer/agent/v5/llms.txt) | Machine-readable link map for netifyd: plugins, telemetry, expression engine, JSON schemas. Prefer over `netify.ai/documentation/…` HTML |

**NethServer shared handbook** (follow for all contributions):

| Document | When to consult |
|---|---|
| [Commit messages](https://github.com/NethServer/dev/blob/master/handbook/commit_messages.md) | Before writing commits; follow Conventional Commits and issue-reference guidance. |
| [Pull requests](https://github.com/NethServer/dev/blob/master/handbook/pull_requests.md) | Before opening or updating PRs. |
| [Best practices](https://github.com/NethServer/dev/blob/master/handbook/best_practices.md) | Before larger implementation decisions or security-sensitive changes. |
| [Issues](https://github.com/NethServer/dev/blob/master/handbook/issues.md) | Before opening, classifying, or triaging new work. |

---

## Key Conventions

- Before changing behavior in UI/API/monitoring/controller code, inspect the matching upstream repo; the local package usually just wires that code into the OpenWrt image.
- When changing behavior, update the developer documentation under `docs/` in the same change.
- When changing user-facing behavior or adding a new feature, check whether the frontend needs updates so the UI/API contract stays aligned, and update the administrator manual in `nethsecurity-docs` as part of the change.
- When changing current behavior or configuration, verify the change against both the firewall system and the controller so upgrades stay seamless and regressions are avoided on both sides.
- When implementing new things, check [`system_requirements.rst`](https://github.com/NethServer/nethsecurity-docs/blob/main/system_requirements.rst) to keep the result suitable for older x86 hardware.
- Avoid growing the built image unnecessarily; if size increases are unavoidable, evaluate alternatives before committing to the change.
- Use live repository files as the source of truth when docs disagree with the code.
- Keep `AGENTS.md` updated alongside code changes.
