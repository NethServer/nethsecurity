#!/usr/bin/python3

#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

# Generate the ModSecurity configuration from UCI and keep the OWASP CRS up to date

import glob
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
PLUGINS_DIR = "/etc/modsecurity/plugins"
MAIN_CONF = "/etc/modsecurity/main.conf"
# version folders included by main.conf, the active ones and the ones of the previous run are kept
VERSION_DIR = re.compile(r"^Include ((?:/etc/modsecurity/crs|/etc/modsecurity/plugins/[\w-]+)/[\w.-]+)/", re.MULTILINE)
CRS_VERSION = re.compile(r"v?\d+\.\d+\.\d+")
PLUGIN_NAME = re.compile(r"[a-z0-9-]+")
GITHUB_REPO = re.compile(r"[\w.-]+/[\w.-]+")
TAG = re.compile(r"[\w.-]+")
NGINX_CONF = "/etc/nginx/conf.d/modsecurity.conf"
ENGINES = ("On", "DetectionOnly")
# local rule IDs, CRS uses 900000 and up, modsecurity.conf 200000 and up
PLUGINS_OFF_RULE_ID = 9999
PROFILE_RULE_ID = 10000
RULE_ID = re.compile(r"\d+")
# a collection with an optional key, e.g. ARGS:id or REQUEST_COOKIES:session
TARGET = re.compile(r"[A-Z_]+(:[\w.-]+)?")

log = logging.getLogger("ns-waf-update")


def get_session() -> Session:
    s = Session()
    retries = Retry(
        total=5,
        backoff_factor=2,
        status_forcelist=[408, 429, 500, 502, 503, 504],
        backoff_max=30,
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


def download_and_extract(s: Session, url: str, tmp_dir: str):
    archive = os.path.join(tmp_dir, "archive.tar.gz")
    with s.get(url, timeout=(10, 30), stream=True) as download:
        download.raise_for_status()
        with open(archive, "wb") as f:
            shutil.copyfileobj(download.raw, f)
    with tarfile.open(archive) as tar:
        tar.extractall(tmp_dir, filter="data")


def crs_tag(s: Session, version: str) -> str:
    """Tag of the CRS release matching version: latest, lts or an exact version"""
    if version == "latest":
        response = s.get("https://api.github.com/repos/coreruleset/coreruleset/releases/latest", timeout=(10, 30))
        response.raise_for_status()
        return response.json()["tag_name"]
    if version == "lts":
        response = s.get("https://api.github.com/repos/coreruleset/coreruleset/releases?per_page=100", timeout=(10, 30))
        response.raise_for_status()
        # LTS releases are marked in their name only, e.g. "v4.25.2 (LTS)"
        lts = [r for r in response.json() if "(LTS)" in r["name"] and not r["draft"] and not r["prerelease"]]
        if not lts:
            raise ValueError("no LTS release found")
        return max(lts, key=lambda r: r["published_at"])["tag_name"]
    if not CRS_VERSION.fullmatch(version):
        raise ValueError(f"invalid CRS version '{version}'")
    return "v" + version.removeprefix("v")


def install_crs(s: Session, tag: str) -> str:
    """Download the CRS release once, returns its folder"""
    path = f"{CRS_DIR}/{tag}"
    if os.path.isdir(path):
        return path
    version = tag.removeprefix("v")
    with tempfile.TemporaryDirectory() as tmp_dir:
        download_and_extract(
            s,
            f"https://github.com/coreruleset/coreruleset/releases/download/{tag}/coreruleset-{version}-minimal.tar.gz",
            tmp_dir,
        )
        src = os.path.join(tmp_dir, f"coreruleset-{version}")
        shutil.rmtree(f"{path}.tmp", ignore_errors=True)
        os.makedirs(f"{path}.tmp")
        shutil.copytree(f"{src}/rules", f"{path}.tmp/rules")
        shutil.copy(f"{src}/crs-setup.conf.example", f"{path}.tmp/crs-setup.conf")
        os.rename(f"{path}.tmp", path)
    log.info(f"CRS {tag} installed")
    return path


def plugin_tag(s: Session, repo: str, version: str) -> str:
    if version != "latest":
        return version
    response = s.get(f"https://api.github.com/repos/{repo}/releases/latest", timeout=(10, 30))
    response.raise_for_status()
    return response.json()["tag_name"]


def install_plugin(s: Session, name: str, repo: str, tag: str) -> str:
    """Download the plugin release once, returns its folder"""
    path = f"{PLUGINS_DIR}/{name}/{tag}"
    if os.path.isdir(path):
        return path
    with tempfile.TemporaryDirectory() as tmp_dir:
        download_and_extract(s, f"https://github.com/{repo}/archive/refs/tags/{tag}.tar.gz", tmp_dir)
        src = glob.glob(f"{tmp_dir}/*/plugins")
        if not src:
            raise ValueError("no plugins folder in the release")
        os.makedirs(os.path.dirname(path), exist_ok=True)
        shutil.rmtree(f"{path}.tmp", ignore_errors=True)
        shutil.copytree(src[0], f"{path}.tmp")
        os.rename(f"{path}.tmp", path)
    log.info(f"Plugin {name} {tag} installed")
    return path


def active_dirs(main_conf: str) -> list:
    return VERSION_DIR.findall(main_conf)


def active_dir(main_conf: str, prefix: str) -> str:
    """Version folder under prefix that main.conf includes now, used when the download fails"""
    return next((d for d in active_dirs(main_conf) if os.path.dirname(d) == prefix), "")


def cleanup(keep: set):
    """Remove the version folders that neither the new nor the previous main.conf include"""
    for path in glob.glob(f"{CRS_DIR}/*") + glob.glob(f"{PLUGINS_DIR}/*/*"):
        if path not in keep:
            if os.path.isdir(path):
                shutil.rmtree(path)
            else:
                os.remove(path)
    for path in glob.glob(f"{PLUGINS_DIR}/*"):
        if not os.listdir(path):
            os.rmdir(path)


def install_rules(u: EUci, old_main_conf: str):
    """Returns the CRS folder and the folder of each plugin used by a profile, keeping the active ones on failure"""
    s = get_session()
    version = u.get("ns-waf", "crs", "version", default="latest")
    try:
        crs = install_crs(s, crs_tag(s, version))
    except (requests.RequestException, OSError, tarfile.TarError, KeyError, ValueError) as e:
        crs = active_dir(old_main_conf, CRS_DIR)
        log.error(f"CRS {version} install failed, keeping '{crs}': {e}")

    used = set()
    for section in u.get_all("ns-waf"):
        if u.get("ns-waf", section) == "profile":
            used.update(u.get("ns-waf", section, "plugin", list=True, default=[]))
    plugins = {}
    for section in sorted(used):
        if u.get("ns-waf", section, default="") != "plugin":
            log.error(f"Plugin '{section}' not found")
            continue
        name = u.get("ns-waf", section, "name", default="")
        repo = u.get("ns-waf", section, "repo", default="")
        version = u.get("ns-waf", section, "version", default="latest")
        if not PLUGIN_NAME.fullmatch(name) or not GITHUB_REPO.fullmatch(repo) or not TAG.fullmatch(version):
            log.error(f"Plugin '{section}' skipped: invalid name '{name}', repo '{repo}' or version '{version}'")
            continue
        # ModSecurity v3 can't parse its rules, nginx would refuse the whole configuration
        if name == "body-decompress":
            log.error(f"Plugin '{section}' skipped: {name} doesn't work with ModSecurity v3")
            continue
        try:
            plugins[section] = (name, install_plugin(s, name, repo, plugin_tag(s, repo, version)))
        except (requests.RequestException, OSError, tarfile.TarError, KeyError, ValueError) as e:
            path = active_dir(old_main_conf, f"{PLUGINS_DIR}/{name}")
            log.error(f"Plugin '{section}' {version} install failed, keeping '{path}': {e}")
            if path:
                plugins[section] = (name, path)
    return crs, plugins


def nginx_has_pending_changes() -> bool:
    result = subprocess.run(["uci", "changes", "nginx"], capture_output=True, text=True, check=True)
    return result.stdout.strip() != ""


def profile_rules(u: EUci, plugins: dict) -> str:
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
        for plugin in u.get("ns-waf", name, "plugin", list=True, default=[]):
            if plugin in plugins:
                actions[name].append(f"setvar:tx.{plugins[plugin][0]}-plugin_enabled=1")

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

    # plugins are off unless the profile of the location turns them on
    rules = ""
    if plugins:
        disable = ",".join(f"setvar:tx.{name}-plugin_enabled=0" for name, _ in plugins.values())
        rules += f'SecAction "id:{PLUGINS_OFF_RULE_ID},phase:1,pass,nolog,{disable}"\n'
    for rule_id, (name, profile_actions) in enumerate(actions.items(), start=PROFILE_RULE_ID):
        rules += f'SecRule WEBAPPID "@streq {name}" "id:{rule_id},phase:1,pass,nolog,{",".join(profile_actions)}"\n'
    return rules


def waf_in_use(u: EUci) -> bool:
    return any(
        u.get("nginx", section) == "location" and u.get("nginx", section, "uci_waf_profile", default="")
        for section in u.get_all("nginx")
    )


def build_main_conf(u: EUci, crs: str, plugins: dict) -> str:
    # locations without a known profile only log
    main_conf = "Include /etc/modsecurity/modsecurity.conf\nSecRuleEngine DetectionOnly\n"
    if not crs:
        return main_conf

    def plugin_includes(kind: str) -> str:
        files = [f for _, path in plugins.values() for f in sorted(glob.glob(f"{path}/*-{kind}.conf"))]
        return "".join(f"Include {f}\n" for f in files)

    # CRS plugin order, profile rules go before the CRS: its initialization keeps the paranoia level they set
    main_conf += f"Include {crs}/crs-setup.conf\n"
    main_conf += plugin_includes("config")
    main_conf += profile_rules(u, plugins)
    main_conf += plugin_includes("before")
    main_conf += f"Include {crs}/rules/*.conf\n"
    main_conf += plugin_includes("after")
    return main_conf


def write_or_remove(path: str, content: str):
    if content:
        with open(path, "w") as f:
            f.write(content)
    elif os.path.exists(path):
        os.remove(path)


def nginx_config_ok() -> bool:
    result = subprocess.run(["nginx", "-t", "-c", "/etc/nginx/uci.conf"], check=False, capture_output=True, text=True)
    if result.returncode != 0:
        log.error(f"nginx configuration test failed: {result.stderr.strip()}")
    return result.returncode == 0


def main():
    u = EUci()
    old_main_conf = read_file(MAIN_CONF)
    old_nginx_conf = read_file(NGINX_CONF)
    if not waf_in_use(u):
        # the CRS costs memory in every nginx process: load it only when a reverse proxy uses a profile
        main_conf, nginx_conf = old_main_conf, ""
    else:
        crs, plugins = install_rules(u, old_main_conf)
        main_conf = build_main_conf(u, crs, plugins)
        # rules are loaded once here, only the reverse proxies turn the WAF on: the UI and API stay out of it
        nginx_conf = f"modsecurity off;\nmodsecurity_rules_file {MAIN_CONF};\n"

    if main_conf == old_main_conf and nginx_conf == old_nginx_conf:
        return
    write_or_remove(MAIN_CONF, main_conf)
    write_or_remove(NGINX_CONF, nginx_conf)
    # a broken rule set would stop nginx, UI included, at its next restart
    if nginx_conf and not nginx_config_ok():
        write_or_remove(MAIN_CONF, old_main_conf)
        write_or_remove(NGINX_CONF, old_nginx_conf)
        log.error("Previous configuration restored")
        raise SystemExit(1)
    cleanup(set(active_dirs(main_conf)) | set(active_dirs(old_main_conf)))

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
