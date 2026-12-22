# ns-waf

ModSecurity v3 WAF for the nginx shipped with NethSecurity. Install `ns-waf`, it pulls in `nginx-mod-modsecurity` and `libmodsecurity`. All are built as optional packages by `config/waf.conf`.

## What's here

- `packages/libmodsecurity`: the ModSecurity library, with yajl, libxml2, curl and Lua 5.1 (LMDB and GeoIP/MaxMind are left out), plus `/etc/modsecurity/unicode.mapping`. Lua and LuaSocket are there for the CRS plugins that need them.
- `packages/ns-waf`: the configuration, the CRS updater and the nginx integration. It lives apart from the library because OpenWrt turns runtime dependencies into build order, and nginx has to build between the two.
- `patches/feeds/packages/102-nginx-modsecurity.patch`: adds the `nginx-mod-modsecurity` module ([ModSecurity-nginx](https://github.com/owasp-modsecurity/ModSecurity-nginx)) to the upstream nginx package. (TODO: probably to move this line elsewhere?)

## What it does

- The WAF is set per reverse proxy through profiles in `/etc/config/ns-waf`. A proxy without a profile isn't checked, and the firewall UI and API never go through the WAF:
  ```
  config crs 'crs'
  	option version 'latest'

  config plugin 'wordpress'
  	option name 'wordpress-rule-exclusions'
  	option repo 'coreruleset/wordpress-rule-exclusions-plugin'
  	option version 'latest'

  config profile 'wordpress'
  	option engine 'On'
  	option paranoia_level '2'
  	list plugin 'wordpress'

  config exclusion
  	option profile 'wordpress'
  	option rule '942100'
  	option target 'ARGS:id'
  ```
  - `crs`: the CRS used by every profile. `version` is `latest` (default), `lts` (the newest release of the [LTS line](https://github.com/coreruleset/coreruleset/blob/main/SECURITY.md)) or an exact version like `4.25.1`.
  - `plugin`: a [CRS plugin](https://github.com/coreruleset/plugin-registry) from GitHub. `name` is the plugin name as in its files and `-plugin_enabled` variable, `repo` its GitHub repository, `version` is `latest` (default, the latest release) or a tag like `v1.2.0`. `fake-bot` does DNS lookups that block the nginx worker on every request claiming to be a known crawler, so it needs a fast DNS. `antivirus` needs a reachable ClamAV. `body-decompress` is skipped, it doesn't work with ModSecurity v3.
  - `profile`: the section name is the profile name, letters, digits and `_` only. `engine` is `On` (blocks) or `DetectionOnly` (only logs, the default). `paranoia_level` is the CRS paranoia level, `1` (default) to `4`. `list plugin` names the `plugin` sections the profile uses.
  - `exclusion`: tunes a CRS rule for a profile. Without `target` the rule is off for the profile, with `target` (a collection with an optional key, like `ARGS:id` or `REQUEST_COOKIES:session`) the rule ignores only that.
  - The profile goes on the reverse proxy `location` in `/etc/config/nginx` as `option uci_waf_profile`, see [Usage](#usage).
- The [OWASP CRS](https://coreruleset.org) is loaded once at http level, only when at least one location has a profile: every extra copy costs about 34 MB in each nginx process. `nginx-proxy-gen` turns `uci_waf_profile` into `modsecurity on` and a `SecWebAppId` for the location, and `main.conf` has one rule per profile matching that `WEBAPPID` before the CRS rules: it sets the engine and paranoia level, turns on the profile's plugins and removes the excluded rules and targets. Locations with an unknown profile only log, without plugins.
- Plugins used by any profile are loaded once in the same rule set, each in its own rule ID range, in the CRS plugin order (`-config`, `-before`, CRS rules, `-after`). They start off and each profile turns on its own through `tx.<name>-plugin_enabled`. Two CRS versions can't run side by side: nginx refuses the duplicated rule IDs.
- `/etc/init.d/ns-waf` runs `/usr/libexec/ns-waf-update` at boot, on install and on every `ns-waf` or `nginx` config reload. When a profile is in use it downloads the CRS and plugin versions asked for into `/etc/modsecurity/crs/<tag>/` and `/etc/modsecurity/plugins/<name>/<tag>/`, writes `/etc/modsecurity/main.conf` and `/etc/nginx/conf.d/modsecurity.conf`, and reloads nginx when something changed.
- Every new configuration is tested with `nginx -t` first: if it fails the previous one is restored and the error logged. The versions in use and the previous ones are kept on disk, the rest removed. When a download fails the version in use stays.
- A cron job checks for new `latest` and `lts` releases twice a day. The rules aren't part of the backup. In an HA cluster only the active node downloads them, `ns-ha` syncs them to the other one.
- Rule matches go straight to syslog under the `modsecurity` app, one line per matched rule with its ID, message, matched data, URI and a `unique_id` shared by the lines of the same request. The reverse proxy is in `[hostname]` for domains and `[uri]` for paths on the default virtual host. ModSecurity logs matches through the nginx error log at `info` and blocks at `error`: `nginx-proxy-gen` sets an `info` error log on WAF locations, and the rsyslog rule renames the app, raises matches to `warning` and drops nginx's own `info` lines. From syslog they reach `/var/log/messages`, VictoriaLogs and any forwarder. The ModSecurity audit log is off.
- With `engine 'On'`: 403 when the CRS anomaly score is exceeded, 400 when a request body can't be parsed.
- Invalid profiles and exclusions are skipped and logged by `ns-waf-update`.

## Usage

There's no API or UI yet, everything is done from the shell of the firewall.

### When to use it

Put a profile on reverse proxies that publish a web application to untrusted clients, usually from the WAN: a CMS, a webmail, a portal, anything with forms or a login page. It's not worth it, and it's the most likely to break, on:

- proxies reachable only from trusted networks
- APIs and sync clients that send unusual payloads (WebDAV, CalDAV, binary uploads): they tend to trip the protocol rules
- applications uploading more than about 13 MB in a single request, see the `SecRequestBodyLimit` TODO below

Every application needs its own tuning, so give each one its own profile even when the settings start out the same. Exclusions are per profile: tuning one application doesn't open holes in another.

### Create a profile

Start with `DetectionOnly` and paranoia level 1, matches are logged and nothing gets blocked:
```
uci set ns-waf.nextcloud=profile
uci set ns-waf.nextcloud.engine='DetectionOnly'
uci set ns-waf.nextcloud.paranoia_level='1'
uci commit ns-waf
reload_config
```

### Add the application's plugin

If the [CRS plugin registry](https://github.com/coreruleset/plugin-registry) has a rule exclusion plugin for the application (WordPress, Nextcloud, Drupal, phpMyAdmin, Roundcube and more), add it before tuning, it covers the known false positives:
```
uci set ns-waf.nextcloud_rules=plugin
uci set ns-waf.nextcloud_rules.name='nextcloud-rule-exclusions'
uci set ns-waf.nextcloud_rules.repo='coreruleset/nextcloud-rule-exclusions-plugin'
uci add_list ns-waf.nextcloud.plugin='nextcloud_rules'
uci commit ns-waf
reload_config
```

### Attach it to a reverse proxy

Find the `location` of the reverse proxy. Path proxies have `uci_server '_lan'`, domain proxies have the `/` location of their own server:
```
uci show nginx | grep -E "=location|\.location=|uci_server=|uci_description="
```

Set the profile on it and apply:
```
uci set nginx.<location>.uci_waf_profile='nextcloud'
uci commit nginx
reload_config
```

To check it's on, the location in `/etc/nginx/conf.d/<server>.proxy` now has `modsecurity on` and `SecWebAppId nextcloud`. To take the WAF off the proxy, `uci delete nginx.<location>.uci_waf_profile`, then commit and `reload_config` again.

### Tune it

Use the application for a while, covering the usual operations (login, upload, settings), then look at what matched, counted by URI and rule:
```
grep ' modsecurity: Warning' /var/log/messages | sed -E 's/.*\[id "([0-9]+)"\].*\[msg "([^"]*)"\].*\[data "([^"]*)"\].*\[uri "([^"]*)"\].*/\4\t\1\t\2\t\3/' | sort | uniq -c | sort -rn
```

Each line is a count, the URI, the rule ID, its message and what it matched, e.g.:
```
3 /index.php	942100	SQL Injection Attack Detected via libinjection	Matched Data: s&1c found within ARGS:id: 1'--
```

The same from the Logs page of the UI or VictoriaLogs:
```
app_name:modsecurity "Warning." | extract '[id "<id>"]' | extract '[uri "<uri>"]' | stats by (uri, id) count() hits | sort by (hits desc)
```

Rules `949110` and `959100` are the anomaly score totals, not something to exclude. For a false positive, exclude the rule only on the field it matched, the `ARGS:id` after "found within":
```
uci add ns-waf exclusion
uci set ns-waf.@exclusion[-1].profile='nextcloud'
uci set ns-waf.@exclusion[-1].rule='942100'
uci set ns-waf.@exclusion[-1].target='ARGS:id'
uci commit ns-waf
reload_config
```

Leave `target` out only when the rule is wrong for the whole application, it turns the rule off for every request of the profile.

### Start blocking

Once the logs stay quiet for normal use, switch the profile to blocking:
```
uci set ns-waf.nextcloud.engine='On'
uci commit ns-waf
reload_config
```

Raise `paranoia_level` only after that, one step at a time: every level adds rules and false positives, so go back to `DetectionOnly` and tune again before blocking.

### Removing ns-waf

Take the profile off every reverse proxy before removing the package, otherwise the `modsecurity` lines stay in the proxies and nginx, UI included, fails at its next restart:

```
for o in $(uci show nginx | grep -o '^nginx\.[^.]*\.uci_waf_profile'); do uci delete "$o"; done
uci commit nginx
reload_config
apk del ns-waf
```

When installing ns-waf again on a unit whose reverse proxies still have `uci_waf_profile`, run `/etc/init.d/ns-reverse-proxy restart` to turn the WAF back on.

### Upgrades and restores

ns-waf isn't part of the image: after an upgrade the UI is unavailable for about a minute, until `ns-restore-extra-packages` installs ns-waf again. A backup with WAF profiles restored on a unit without ns-waf needs `apk add ns-waf`.

## Limitations

- When the `nginx` UCI config has pending changes, `ns-waf-update` writes its files but doesn't reload nginx, since that would also apply the pending changes. The new configuration goes live at the next run (cron, boot or a config reload) once the changes are committed or reverted, or at any nginx reload in the meantime. Same on package removal.
- The `data` of a match holds the value that matched, so a login form tripping a rule can put a password in the logs, and from there on remote syslog servers.
- A scanner hitting a WAF location writes several lines per request to syslog.

## TODO

- Check that `uci changes nginx` sees the changes pending from the UI. ns-api scripts stage them in the default `/tmp/.uci` save dir, but changes staged through rpcd's `uci` ubus object live in a per-session save dir and would be missed.
- `SecRequestBodyLimit` caps request bodies at about 13 MB and rejects anything bigger. Fine for most applications, but we'll need to figure out how to handle bigger uploads on proxied applications.
- Verify the GPG signature of the downloaded CRS release, they're signed with the key in the CRS `SECURITY.md`.
- Add plugins from a private provider: a tar.gz URL in the CRS plugin layout, with a token.