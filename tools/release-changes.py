#!/usr/bin/env python3

#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

import re
import subprocess
import sys


def git(*args):
    return subprocess.run(
        ["git", *args], check=False, capture_output=True, text=True
    ).stdout


def version(ref, pkg):
    makefile = git("show", f"{ref}:packages/{pkg}/Makefile")
    v = re.search(r"^PKG_VERSION:=(.*)$", makefile, re.MULTILINE)
    r = re.search(r"^PKG_RELEASE:=(.*)$", makefile, re.MULTILINE)
    return f"{v[1] if v else '?'}-{r[1] if r else '?'}"


old = sys.argv[1] if len(sys.argv) > 1 else "release"
new = sys.argv[2] if len(sys.argv) > 2 else "main"

files = git("diff", "--name-only", f"{old}..{new}", "--", "packages").split()
for pkg in sorted({f.split("/")[1] for f in files}):
    print(f"== {pkg}: {version(old, pkg)} -> {version(new, pkg)}")
    print(
        git(
            "log",
            "--oneline",
            "--no-decorate",
            f"{old}..{new}",
            "--",
            f"packages/{pkg}",
        )
    )
