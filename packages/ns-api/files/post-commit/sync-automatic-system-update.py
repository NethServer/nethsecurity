#!/usr/bin/python3

#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

# Write the cron job of automatic system updates once ns-api.automatic_system_update is committed,
# or remove it when automatic system updates are disabled

import subprocess

from euci import EUci

SCRIPT = "/usr/libexec/ns-api/automatic-system-update"

if any(change[1] == "automatic_system_update" for change in changes.get("ns-api", []) if len(change) > 1):  # noqa: F821
    u = EUci()
    enabled = u.get("ns-api", "automatic_system_update", "enabled", dtype=bool, default=False)
    days = u.get("ns-api", "automatic_system_update", "day", list=True, default=[])
    hour = u.get("ns-api", "automatic_system_update", "hour", dtype=int, default=None)
    delay = u.get("ns-api", "automatic_system_update", "random_delay", dtype=int, default=None)

    # fail before writing if the crontab can't be read: writing anyway would drop the other jobs
    crontab = subprocess.run(["crontab", "-l"], check=True, capture_output=True, text=True)
    lines = [line for line in crontab.stdout.splitlines() if SCRIPT not in line]
    if enabled and days and hour is not None and delay:
        cron_days = ",".join(str(d) for d in sorted({int(d) for d in days}))
        lines.append(f"0 {hour} * * {cron_days} sleep $(( RANDOM % {delay * 60} )); {SCRIPT}")
    subprocess.run(["crontab", "-"], input="".join(f"{line}\n" for line in lines), text=True, check=True)
