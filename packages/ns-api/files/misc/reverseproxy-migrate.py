#!/usr/bin/python3

#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

# Move the destination path of $upstream proxies from proxy_pass to a rewrite

import subprocess

from euci import EUci
from nethsec import reverse_proxy, utils

e_uci = EUci()
changed = False
for location_id, location in utils.get_all_by_type(e_uci, "nginx", "location").items():
    proto, _, destination = location.get("proxy_pass", "").partition("://$upstream")
    # skip proxies without a path and hand-written ones like $upstream$request_uri
    if not destination.startswith("/") or "$" in destination:
        continue
    host = ""
    for entry in e_uci.get("nginx", location_id, "set", list=True, default=[]):
        if entry.startswith("$upstream "):
            host = entry.split(" ")[1]
    if host:
        reverse_proxy.set_proxy_pass(e_uci, location_id, f"{proto}://{host}{destination}")
        changed = True

if changed:
    e_uci.commit("nginx")
    # on apk upgrade nginx is already running, at boot ns-reverse-proxy generates the config later
    if subprocess.run(["/etc/init.d/nginx", "running"]).returncode == 0:
        subprocess.run(["/usr/libexec/nginx-proxy-gen"])
