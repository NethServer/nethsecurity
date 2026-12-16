#!/usr/bin/env python3

#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

import argparse
import hashlib
import os
import re
import subprocess
import sys
import tempfile
import xml.etree.ElementTree as ET
from pathlib import Path

import requests

PATCH = Path(__file__).resolve().parent.parent.parent / "patches" / "feeds" / "packages" / "100-nginx-update.patch"
NGINX_ORG = "https://nginx.org"
# sources nginx.org is generated from
NGINX_ORG_XML = "https://raw.githubusercontent.com/nginx/nginx.org/main/xml"


def fail(message: str) -> None:
    print(f"error: {message}", file=sys.stderr)
    sys.exit(1)


def fetch(url: str) -> requests.Response:
    response = requests.get(url, timeout=30)
    response.raise_for_status()
    return response


def parse_version(version: str) -> tuple[int, ...]:
    return tuple(int(part) for part in version.split("."))


def patch_value(text: str, key: str) -> str:
    match = re.search(rf"^\+{key}:=(\S+)$", text, re.MULTILINE)
    if match is None:
        fail(f"no +{key}:= line in {PATCH}")
    return match.group(1)


def latest_stable() -> str:
    versions = ET.fromstring(fetch(f"{NGINX_ORG_XML}/versions.xml").content)
    stable = versions.find("download[@tag='stable']/item")
    if stable is None:
        fail("no stable download in versions.xml")
    return stable.get("ver")


def in_vulnerable(version: tuple[int, ...], field: str) -> bool:
    # Windows-only advisories don't apply, "all" is the never-fixed CVE-2009-4487
    if field.startswith("nginx/Windows") or field == "all":
        return False
    for item in field.split(","):
        low, _, high = item.strip().partition("-")
        if parse_version(low) <= version <= parse_version(high or low):
            return True
    return False


def in_not_vulnerable(version: tuple[int, ...], field: str) -> bool:
    if field == "none":
        return False
    # "1.31.11+, 1.30.9+": fixed from that release on its own branch, the highest one covers every later branch
    fixed = [parse_version(item.strip().rstrip("+")) for item in field.split(",")]
    return any(version >= f and (version[:2] == f[:2] or f == max(fixed)) for f in fixed)


def is_vulnerable(version: tuple[int, ...], advisory: ET.Element) -> bool:
    return in_vulnerable(version, advisory.get("vulnerable")) and not in_not_vulnerable(version, advisory.get("good"))


def advisories() -> list[ET.Element]:
    result = list(ET.fromstring(fetch(f"{NGINX_ORG_XML}/en/security_advisories.xml").content).iter("item"))
    if not result:
        fail("no advisories in security_advisories.xml")
    return result


def verify_signature(tarball: Path, signature: Path, work: Path) -> None:
    gnupg_home = work / "gnupg"
    gnupg_home.mkdir(mode=0o700)
    env = {**os.environ, "GNUPGHOME": str(gnupg_home)}
    keys_page = fetch(f"{NGINX_ORG}/en/pgp_keys.html").text
    for key in sorted(set(re.findall(r'href="(/keys/[^"]+\.key)"', keys_page))):
        subprocess.run(
            ["gpg", "--batch", "--quiet", "--import"], input=fetch(f"{NGINX_ORG}{key}").content, env=env, check=True
        )
    result = subprocess.run(
        ["gpg", "--batch", "--verify", str(signature), str(tarball)],
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )
    if result.returncode != 0:
        fail(f"signature check failed for {tarball.name}:\n{result.stderr}")
    print(f"Signature OK: {result.stderr.strip().splitlines()[-1]}")


def bump(text: str, current: str, latest: str) -> None:
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        tarball = work / f"nginx-{latest}.tar.gz"
        signature = work / f"{tarball.name}.asc"
        tarball.write_bytes(fetch(f"{NGINX_ORG}/download/{tarball.name}").content)
        signature.write_bytes(fetch(f"{NGINX_ORG}/download/{signature.name}").content)
        verify_signature(tarball, signature, work)
        sha256 = hashlib.sha256(tarball.read_bytes()).hexdigest()

    text = text.replace(f"+PKG_VERSION:={current}\n", f"+PKG_VERSION:={latest}\n")
    text = text.replace(f"+PKG_HASH:={patch_value(text, 'PKG_HASH')}\n", f"+PKG_HASH:={sha256}\n")
    PATCH.write_text(text)
    print(f"Updated {PATCH.name}: PKG_VERSION {latest}, PKG_HASH {sha256}")


def main() -> None:
    parser = argparse.ArgumentParser(description="Compare the nginx in the image with the latest stable release")
    parser.add_argument("--bump", action="store_true", help="write the latest stable version and hash into the patch")
    args = parser.parse_args()

    text = PATCH.read_text()
    current = patch_value(text, "PKG_VERSION")
    latest = latest_stable()
    print(f"Current: {current}")
    print(f"Latest stable: {latest}")

    if parse_version(current) >= parse_version(latest):
        print("Already on the latest stable")
        return

    fixed = [
        a
        for a in advisories()
        if is_vulnerable(parse_version(current), a) and not is_vulnerable(parse_version(latest), a)
    ]
    print(f"\nAdvisories fixed by {latest}: {len(fixed)}")
    for advisory in fixed:
        print(
            f"- CVE-{advisory.get('cve')}: {advisory.get('name')} (vulnerable: {advisory.get('vulnerable')})"
            f" {advisory.get('advisory', '')}"
        )
    print(f"\nChangelog: {NGINX_ORG}/en/CHANGES-{'.'.join(latest.split('.')[:2])}")

    if args.bump:
        print()
        bump(text, current, latest)


if __name__ == "__main__":
    main()
