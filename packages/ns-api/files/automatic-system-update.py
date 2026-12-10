#!/usr/bin/python3

#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

#
# Automatic system (image) updates, executed by cron at the scheduled time:
# install the latest image only when it is newer than the installed one.
# The cron job is written by the sync-automatic-system-update.py post-commit hook.
#

import subprocess
import sys
import syslog

import requests
import semver
from euci import EUci
from uci import UciExceptionNotFound


def log(priority, message):
    syslog.openlog("automatic-system-update")
    syslog.syslog(priority, message)


def ha_enabled(u):
    # same check as ns.ha status: the node is primary or backup of a cluster
    try:
        sections = u.get_all("keepalived")
    except UciExceptionNotFound:
        return False
    return "primary" in sections or "backup" in sections


def get_installed_version():
    with open("/etc/os-release") as f:
        for line in f:
            if line.startswith("VERSION="):
                return line.split("=", 1)[1].strip().strip('"')
    return ""


def get_latest_version():
    url = subprocess.run(["/usr/libexec/ns-repository-url"], check=True, capture_output=True, text=True).stdout.strip()
    response = requests.get(f"{url}/latest_release", headers={"Accept": "application/json"}, timeout=10)
    response.raise_for_status()
    return response.text.strip()


def upgrade_in_progress():
    # a manual update started from the UI runs ns-upgrade and then sysupgrade
    for name in ("ns-upgrade", "sysupgrade"):
        if subprocess.run(["pgrep", "-f", name], check=False, capture_output=True).returncode == 0:
            return True
    return False


def main():
    u = EUci()
    if not u.get("ns-api", "automatic_system_update", "enabled", dtype=bool, default=False):
        log(syslog.LOG_INFO, "Automatic system update is disabled, nothing to do")
        return 0
    if ha_enabled(u):
        log(syslog.LOG_WARNING, "High availability is enabled, skipping automatic system update")
        return 0
    if upgrade_in_progress():
        log(syslog.LOG_WARNING, "A system update is already in progress, skipping")
        return 0

    installed = get_installed_version()
    try:
        latest = get_latest_version()
    except requests.exceptions.HTTPError as e:
        # never log the exception text: the repository URL can contain the subscription credentials
        log(syslog.LOG_ERR, f"Cannot check the latest release: HTTP error {e.response.status_code}")
        return 1
    except (requests.exceptions.RequestException, subprocess.CalledProcessError, OSError) as e:
        log(syslog.LOG_ERR, f"Cannot check the latest release: {type(e).__name__}")
        return 1

    try:
        newer = semver.compare(latest, installed) > 0
    except ValueError:
        log(syslog.LOG_WARNING, f"Cannot compare versions '{installed}' and '{latest}', skipping")
        return 0

    if not newer:
        log(syslog.LOG_INFO, f"System is up to date ({installed}), nothing to do")
        return 0

    log(syslog.LOG_NOTICE, f"Updating system from {installed} to {latest}")
    # on success sysupgrade reboots the unit and this process never returns
    p = subprocess.run(["/usr/sbin/ns-upgrade"], check=False, capture_output=True, text=True)
    output = (p.stdout + p.stderr).strip()
    log(syslog.LOG_ERR, f"System update to {latest} failed (exit code {p.returncode}): {output}")
    # ns-upgrade stops ns-plug before downloading: bring the controller connection back
    if u.get("ns-plug", "config", "server", default=""):
        subprocess.run(["/etc/init.d/ns-plug", "start"], check=False, capture_output=True)
    return 1


if __name__ == "__main__":
    sys.exit(main())
