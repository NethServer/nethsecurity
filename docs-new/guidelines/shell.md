---
title: Shell
parent: Coding guidelines
---

# Shell

Rules for the shell scripts in NethSecurity packages.

## Shell or Python

Write new code in [Python](python.md).
Use a shell script only when Python would be cumbersome, like a few lines of glue around commands.

## Files

Scripts use bash and start with the license header:

```shell
#!/bin/bash

#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

set -e
```

Two kinds of scripts use `sh` instead, since OpenWrt runs them with it:

- scripts in `/etc/uci-defaults/`: `#!/bin/sh`
- init scripts: `#!/bin/sh /etc/rc.common`

Start with `set -e`, so the script stops at the first failure.
Handle the commands that are allowed to fail explicitly, for example with `|| true`.

## Configuration and services

Read the configuration with the OpenWrt helpers, `config_load` and `config_get` from `/lib/functions.sh`, or with the `uci` command.

Run services with procd: set `USE_PROCD=1` in the init script and start the program in `start_service()`.
For example, the init script of `ns-stats`:

```shell
#!/bin/sh /etc/rc.common

USE_PROCD=1
START=99

start_service() {
    config_load ns-stats

    local addr
    config_get addr daemon addr "127.0.0.1:8081"

    procd_open_instance
    procd_set_param command "/usr/sbin/ns-stats"
    procd_append_param command "-addr"
    procd_append_param command "$addr"
    procd_close_instance
}
```

## Linting

New scripts pass [ShellCheck](https://www.shellcheck.net/):

```shell
shellcheck <script>
```

Existing scripts aren't checked yet.
