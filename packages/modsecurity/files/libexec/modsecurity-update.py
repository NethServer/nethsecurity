#!/usr/bin/python3

#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

# Generate the ModSecurity configuration from UCI and keep the OWASP CRS up to date

import logging
import logging.handlers
import os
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
NGINX_MODULE = "/etc/nginx/module.d/ngx_http_modsecurity.module"
NGINX_ERROR_LOG = "syslog:server=unix:/dev/log,nohostname"
ENGINES = ("On", "DetectionOnly", "Off")

log = logging.getLogger("modsecurity-update")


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


def set_lan_error_log(u: EUci, value: str) -> bool:
    if u.get("nginx", "_lan", "error_log", default="") == value:
        return False
    u.set("nginx", "_lan", "error_log", value)
    u.commit("nginx")
    return True


def main():
    u = EUci()
    enabled = u.get("modsecurity", "main", "enabled", dtype=bool, default=False)
    engine = u.get("modsecurity", "main", "engine", default="DetectionOnly")
    crs_enabled = u.get("modsecurity", "main", "crs_enabled", dtype=bool, default=True)
    if engine not in ENGINES:
        log.error(f"Invalid engine '{engine}', expected one of {', '.join(ENGINES)}")
        raise SystemExit(1)

    changed = False
    if enabled and crs_enabled:
        try:
            changed = update_crs()
        except (requests.RequestException, OSError, tarfile.TarError, KeyError, ValueError) as e:
            log.error(f"CRS update failed: {e}")

    main_conf = f"Include /etc/modsecurity/modsecurity.conf\nSecRuleEngine {engine}\n"
    if crs_enabled and os.path.isdir(f"{CRS_DIR}/rules"):
        main_conf += f"Include {CRS_DIR}/crs-setup.conf\nInclude {CRS_DIR}/rules/*.conf\n"
    changed |= write_if_changed(MAIN_CONF, main_conf)

    # the module is a separate package, without it the directives below break nginx
    if enabled and os.path.exists(NGINX_MODULE):
        # rule matches are logged at info: the rsyslog rule keeps them and drops the other nginx info lines
        nginx_conf = f"modsecurity on;\nmodsecurity_rules_file {MAIN_CONF};\nerror_log {NGINX_ERROR_LOG} info;\n"
        changed |= write_if_changed(NGINX_CONF, nginx_conf)
        changed |= set_lan_error_log(u, f"{NGINX_ERROR_LOG} info")
    else:
        if os.path.exists(NGINX_CONF):
            os.remove(NGINX_CONF)
            changed = True
        changed |= set_lan_error_log(u, NGINX_ERROR_LOG)

    if changed:
        subprocess.run(["/etc/init.d/nginx", "reload"], check=True)


if __name__ == "__main__":
    logger = logging.getLogger()
    logger.setLevel(os.environ.get("LOGLEVEL", "INFO").upper())
    handler = logging.handlers.SysLogHandler("/dev/log", logging.handlers.SysLogHandler.LOG_DAEMON)
    handler.ident = "modsecurity-update: "
    logger.addHandler(handler)
    # retries are expected at boot, before DNS is up: log only the final failure
    logging.getLogger("urllib3").setLevel(logging.ERROR)
    main()
