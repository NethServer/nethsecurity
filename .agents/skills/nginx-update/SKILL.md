---
name: nginx-update
description: >
  Bump nginx to the latest upstream stable release and work out which of the
  fixed CVEs actually affect NethSecurity. Use when the user asks to update or
  bump nginx, check whether nginx is up to date, or whether an nginx CVE or
  security advisory affects the firewall.
compatibility: Requires python3 with requests, and gpg. Run from the repository root.
---

# nginx update

nginx comes from the upstream `net/nginx` package in the pinned packages feed, with its version and hash overridden by `patches/feeds/packages/100-nginx-update.patch`. A bump touches only `PKG_VERSION` and `PKG_HASH` in that patch, `PKG_RELEASE` stays `1`.

## 1. Check

```bash
python3 tools/nginx-update/nginx-update.py
```

It prints the version in the patch, the latest stable from nginx.org and every advisory that the current version is vulnerable to and the latest one fixes, with the F5 advisory link. If it says we're already on the latest stable, tell the user and stop.

## 2. Bump

```bash
python3 tools/nginx-update/nginx-update.py --bump
```

Downloads the tarball, verifies its PGP signature against the keys on nginx.org and writes the new version and SHA-256 into the patch. A failed signature check stops it without touching the patch: report it to the user, don't work around it.

## 3. Which CVEs affect us

Go through each advisory from step 1 and say whether it applies, with the reason. Read the advisory and the `Security:` lines of the changelog link the script prints to know which module, directive or setup triggers it, then check it against:

- **Build**: `config/nginx.conf` enables the modules, and on a device `nginx -V` shows the configure arguments. A module that isn't built (mp4, HTTP/3 and the like) rules the CVE out.
- **Config shipped in the image**: the main config is generated at start into `/var/lib/nginx/uci.conf` from `/etc/nginx/uci.conf.template` and the `nginx` UCI config. The firewall UI servers live in `/etc/nginx/conf.d/` (`ns-ui.conf` and its `.inc` files, `_lan.proxy`), dynamic modules in `/etc/nginx/module.d/`. Reverse proxy rules from `ns.reverseproxy` end up as UCI `nginx` locations.
- **Defaults**: a directive that isn't set still has its nginx default, e.g. without `ssl_protocols` TLS 1.3 is enabled.

On a device, grep those files for the directive involved, e.g. `grep -rn underscores_in_headers /etc/nginx /var/lib/nginx/uci.conf`. `nginx -T -c /var/lib/nginx/uci.conf` doesn't work there since the generated config uses relative includes.

Sort each CVE into affects us, unlikely or doesn't affect us, and flag what couldn't be checked (custom files an admin can add under `/etc/nginx/conf.d/`, modules that are off by default like ModSecurity).

## 4. Hand off

Stop here and report the bump and the CVE table. Don't commit, push or open a PR unless the user asks. When they do:

- Commit subject: `build: updated nginx to <version>`
- PR body: one or two lines naming only the CVEs that affect us, plus `Advisories: https://nginx.org/en/security_advisories.html`. Ask before describing how a CVE can be triggered.

The build is the check that the feed's own nginx patches still apply to the new release, so mention that it still has to go through CI.
