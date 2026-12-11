# ns-waf

ModSecurity v3 WAF for the nginx shipped with NethSecurity. Install `ns-waf`, it pulls in `nginx-mod-modsecurity` and `libmodsecurity`. All are built as optional packages by `config/waf.conf`.

## What's here

- `packages/libmodsecurity`: the ModSecurity library, with yajl, libxml2, lmdb and curl (Lua and GeoIP/MaxMind are left out), plus `/etc/modsecurity/unicode.mapping`.
- `packages/ns-waf`: the configuration, the CRS updater and the nginx integration. It lives apart from the library because OpenWrt turns runtime dependencies into build order, and nginx has to build between the two.
- `patches/feeds/packages/102-nginx-modsecurity.patch`: adds the `nginx-mod-modsecurity` module ([ModSecurity-nginx](https://github.com/owasp-modsecurity/ModSecurity-nginx)) to the upstream nginx package. (TODO: probably to move this line elsewhere?)

## What it does

- `/etc/config/ns-waf` drives the configuration:
  ```
  config main 'main'
  	option engine 'DetectionOnly'
  ```
  `engine` is the `SecRuleEngine` value, `On` or `DetectionOnly`. The default is passive: matches are logged as warnings and nothing gets blocked. There's no API yet, change it from the shell:
  ```
  uci set ns-waf.main.engine='On'
  uci commit ns-waf
  ```
- The [OWASP CRS](https://coreruleset.org) is loaded in nginx with the WAF off by default: only reverse proxies with `option modsecurity 'on'` on their UCI section are checked. The firewall UI and API never go through the WAF. There's no global on/off, the WAF runs where a reverse proxy turns it on.
- `/etc/init.d/ns-waf` runs `/usr/libexec/ns-waf-update` at boot, on install and after `uci commit ns-waf`. It downloads the latest CRS release when a new one is out, writes `/etc/modsecurity/main.conf` and `/etc/nginx/conf.d/modsecurity.conf`, and reloads nginx when something changed.
- A cron job checks for a new CRS release twice a day. The rules aren't part of the backup, after a sysupgrade they're downloaded again at boot.
- Rule matches, blocking or not, go to the JSON audit log in `/var/log/modsec_audit.log`, one line per transaction. Blocks are also logged by nginx at `error`, and the rsyslog rule moves them under the `modsecurity` app.
- With `engine 'On'`: 403 when the CRS anomaly score is exceeded, 400 when a request body can't be parsed.

## Limitations

- When the `nginx` UCI config has pending changes, `ns-waf-update` writes its files but doesn't reload nginx, since that would also apply the pending changes. The new configuration goes live at the next run (cron, boot or `uci commit ns-waf`) once the changes are committed or reverted, or at any nginx reload in the meantime. Same on package removal.
- The audit log isn't rotated nor sent to syslog, and `/var/log` is in RAM.
- The rules are downloaded from GitHub, without network access at the first start CRS stays off until a run succeeds.
- The rsyslog rule is picked up only after rsyslog restarts, nothing restarts it on install.

## TODO

- Decide how to handle the audit log: rotation or size cap, and getting it into syslog (rsyslog is built with `imfile`).
- Check that `uci changes nginx` sees the changes pending from the UI. ns-api scripts stage them in the default `/tmp/.uci` save dir, but changes staged through rpcd's `uci` ubus object live in a per-session save dir and would be missed.
- Check that `/etc/init.d/ns-waf start` from cron runs the update again: procd doesn't restart an instance whose configuration didn't change, and ns-dpi relies on the same pattern.
- `SecRequestBodyLimit` caps request bodies at about 13 MB and rejects anything bigger. Fine for most applications, but we'll need to figure out how to handle bigger uploads on proxied applications.
- Verify the GPG signature of the downloaded release.
- Test the new rules with `nginx -t` before the reload and roll back to the previous copy if they fail, a broken rule set stops nginx, UI included, at the next restart.
