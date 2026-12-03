# modsecurity

ModSecurity v3 WAF for the nginx shipped with NethSecurity. Install it with `nginx-mod-modsecurity`, both are built as optional packages by `config/waf.conf`.

## What's here

- `packages/modsecurity`: builds the `modsecurity` package, which provides `libmodsecurity`, with yajl, libxml2, lmdb and curl. Lua and GeoIP/MaxMind are left out.
- `patches/feeds/packages/102-nginx-modsecurity.patch`: adds the `nginx-mod-modsecurity` module ([ModSecurity-nginx](https://github.com/owasp-modsecurity/ModSecurity-nginx)) to the upstream nginx package. (TODO: probably to move this line elsewhere?)

## What it does

- `/etc/config/modsecurity` drives the configuration:
  ```
  config main 'main'
  	option enabled '1'
  	option engine 'DetectionOnly'
  	option crs_enabled '1'
  ```
  `enabled` turns the WAF on for every nginx server, `engine` is the `SecRuleEngine` value (`On`, `DetectionOnly` or `Off`), `crs_enabled` loads the [OWASP CRS](https://coreruleset.org). The default is passive: matches are logged as warnings and nothing gets blocked.
- `/etc/init.d/modsecurity` runs `/usr/libexec/modsecurity-update` at boot, on install and after `uci commit modsecurity`. It downloads the latest CRS release when a new one is out, writes `/etc/modsecurity/main.conf` and `/etc/nginx/conf.d/modsecurity.conf`, and reloads nginx when something changed. The nginx snippet is written only when `nginx-mod-modsecurity` is installed.
- A cron job checks for a new CRS release twice a day. The rules aren't part of the backup, after a sysupgrade they're downloaded again at boot.
- While the WAF is enabled, the nginx error log is raised to `info` (the `_lan` server and the http level, which the reverse proxy servers inherit), since rule matches that don't block are logged at `info`. The rsyslog rule moves the ModSecurity lines under the `modsecurity` app as warnings and drops the other nginx `info`, `notice` and `warn` lines.
- With `engine 'On'`: 403 when the CRS anomaly score is exceeded, 400 when a request body can't be parsed.

## TODO

- Check the logging on a device: matches in `DetectionOnly` show up as `modsecurity` warnings, blocks as errors, the nginx access log still gets through, the other nginx `info`/`notice`/`warn` lines are dropped (the rule assumes nginx syslog error lines start with `[level] `), and the error log goes back to `error` when the WAF is disabled or the package removed. The extra ns-ui server on a custom port still logs at `error`.
- `SecRequestBodyLimit` caps request bodies at about 13 MB and rejects anything bigger, which breaks the image upload from the UI. Fine for most applications, but we'll need to figure out how to handle bigger uploads.
- CRS blocks the UI dashboard: the uptime chart queries `/api/metrics/query_range` with a PromQL expression that scores 8, over the threshold of 5.
- Verify the GPG signature of the downloaded release.
- Test the new rules with `nginx -t` before the reload and roll back to the previous copy if they fail, a broken rule set stops nginx, UI included, at the next restart.
