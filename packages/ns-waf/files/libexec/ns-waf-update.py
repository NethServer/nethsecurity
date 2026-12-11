#!/usr/bin/python3

#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

# Generate the ModSecurity configuration from UCI and keep the OWASP CRS up to date

import logging
import logging.handlers
import os
import re
import shutil
import subprocess
import tarfile
import tempfile

import requests
from euci import EUci
from requests import Session
from requests.adapters import HTTPAdapter
from urllib3.util import Retry

CRS_DIR = "/etc/modsecurity/crs"
CRS_VERSION_FILE = f"{CRS_DIR}/version"
MAIN_CONF = "/etc/modsecurity/main.conf"
NGINX_CONF = "/etc/nginx/conf.d/modsecurity.conf"
ENGINES = ("On", "DetectionOnly")
# local rule IDs, CRS uses 900000 and up, modsecurity.conf 200000 and up
PROFILE_RULE_ID = 10000
RULE_ID = re.compile(r"\d+")
# a collection with an optional key, e.g. ARGS:id or REQUEST_COOKIES:session
TARGET = re.compile(r"[A-Z_]+(:[\w.-]+)?")

log = logging.getLogger("ns-waf-update")


def get_session() -> Session:
    s = Session()
    retries = Retry(
        total=20,
        backoff_factor=30,
        status_forcelist=[408, 429, 500, 502, 503, 504],
        backoff_max=300,
        respect_retry_after_header=True,
    )
    s.mount("https://", HTTPAdapter(max_retries=retries))
    return s


def read_file(path: str) -> str:
    try:
        with open(path) as f:
            return f.read()
    except FileNotFoundError:
        return ""


def write_if_changed(path: str, content: str) -> bool:
    if read_file(path) == content:
        return False
    with open(path, "w") as f:
        f.write(content)
    return True


def update_crs() -> bool:
    s = get_session()
    response = s.get("https://api.github.com/repos/coreruleset/coreruleset/releases/latest", timeout=30)
    response.raise_for_status()
    version = response.json()["tag_name"].removeprefix("v")
    if read_file(CRS_VERSION_FILE).strip() == version:
        log.debug(f"CRS {version} already installed")
        return False

    with tempfile.TemporaryDirectory() as tmp_dir:
        archive = os.path.join(tmp_dir, "crs.tar.gz")
        url = f"https://github.com/coreruleset/coreruleset/releases/download/v{version}/coreruleset-{version}-minimal.tar.gz"
        with s.get(url, timeout=30, stream=True) as download:
            download.raise_for_status()
            with open(archive, "wb") as f:
                shutil.copyfileobj(download.raw, f)
        with tarfile.open(archive) as tar:
            tar.extractall(tmp_dir, filter="data")
        src = os.path.join(tmp_dir, f"coreruleset-{version}")

        os.makedirs(CRS_DIR, exist_ok=True)
        shutil.rmtree(f"{CRS_DIR}/rules", ignore_errors=True)
        shutil.copytree(f"{src}/rules", f"{CRS_DIR}/rules")
        # keep local changes to the setup
        if not os.path.exists(f"{CRS_DIR}/crs-setup.conf"):
            shutil.copy(f"{src}/crs-setup.conf.example", f"{CRS_DIR}/crs-setup.conf")

    with open(CRS_VERSION_FILE, "w") as f:
        f.write(version)
    log.info(f"CRS {version} installed")
    return True


def nginx_has_pending_changes() -> bool:
    result = subprocess.run(["uci", "changes", "nginx"], capture_output=True, text=True, check=True)
    return result.stdout.strip() != ""


def profile_rules(u: EUci) -> str:
    """One rule per profile, matched on the SecWebAppId that nginx-proxy-gen sets on each reverse proxy location"""
    actions = {}
    for name in u.get_all("ns-waf"):
        if u.get("ns-waf", name) != "profile":
            continue
        engine = u.get("ns-waf", name, "engine", default="DetectionOnly")
        paranoia_level = u.get("ns-waf", name, "paranoia_level", default="1")
        if engine not in ENGINES or paranoia_level not in ("1", "2", "3", "4"):
            log.error(f"Profile '{name}' skipped: invalid engine '{engine}' or paranoia_level '{paranoia_level}'")
            continue
        actions[name] = [f"ctl:ruleEngine={engine}", f"setvar:tx.blocking_paranoia_level={paranoia_level}"]

    for section in u.get_all("ns-waf"):
        if u.get("ns-waf", section) != "exclusion":
            continue
        profile = u.get("ns-waf", section, "profile", default="")
        rule = u.get("ns-waf", section, "rule", default="")
        target = u.get("ns-waf", section, "target", default="")
        if profile not in actions or not RULE_ID.fullmatch(rule) or (target and not TARGET.fullmatch(target)):
            log.error(f"Exclusion '{section}' skipped: unknown profile '{profile}' or invalid rule '{rule}' or target '{target}'")
            continue
        actions[profile].append(f"ctl:ruleRemoveTargetById={rule};{target}" if target else f"ctl:ruleRemoveById={rule}")

    rules = ""
    for rule_id, (name, profile_actions) in enumerate(actions.items(), start=PROFILE_RULE_ID):
        rules += f'SecRule WEBAPPID "@streq {name}" "id:{rule_id},phase:1,pass,nolog,{",".join(profile_actions)}"\n'
    return rules


def waf_in_use(u: EUci) -> bool:
    return any(
        u.get("nginx", section) == "location" and u.get("nginx", section, "uci_waf_profile", default="")
        for section in u.get_all("nginx")
    )


def main():
    u = EUci()
    changed = False
    if not waf_in_use(u):
        # the CRS costs memory in every nginx process: load it only when a reverse proxy uses a profile
        if os.path.exists(NGINX_CONF):
            os.remove(NGINX_CONF)
            changed = True
    else:
        try:
            changed = update_crs()
        except (requests.RequestException, OSError, tarfile.TarError, KeyError, ValueError) as e:
            log.error(f"CRS update failed: {e}")

        # locations without a known profile only log
        main_conf = "Include /etc/modsecurity/modsecurity.conf\nSecRuleEngine DetectionOnly\n"
        if os.path.isdir(f"{CRS_DIR}/rules"):
            # profile rules go before the CRS, its initialization keeps the paranoia level they set
            main_conf += f"Include {CRS_DIR}/crs-setup.conf\n{profile_rules(u)}Include {CRS_DIR}/rules/*.conf\n"
        changed |= write_if_changed(MAIN_CONF, main_conf)

        # rules are loaded once here, only the reverse proxies turn the WAF on: the UI and API stay out of it
        nginx_conf = f"modsecurity off;\nmodsecurity_rules_file {MAIN_CONF};\n"
        changed |= write_if_changed(NGINX_CONF, nginx_conf)

    if not changed:
        return
    # reloading nginx now would also apply the changes still pending from the UI
    if nginx_has_pending_changes():
        log.warning("nginx has pending changes, configuration applied at the next run")
        return
    subprocess.run(["/etc/init.d/nginx", "reload"], check=True)


if __name__ == "__main__":
    logger = logging.getLogger()
    logger.setLevel(os.environ.get("LOGLEVEL", "INFO").upper())
    handler = logging.handlers.SysLogHandler("/dev/log", logging.handlers.SysLogHandler.LOG_DAEMON)
    handler.ident = "ns-waf-update: "
    logger.addHandler(handler)
    # retries are expected at boot, before DNS is up: log only the final failure
    logging.getLogger("urllib3").setLevel(logging.ERROR)
    main()
