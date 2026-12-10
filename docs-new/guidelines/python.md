---
title: Python
parent: Coding guidelines
---

# Python

Rules for the Python code in NethSecurity packages.

## Files

Every Python file starts with the shebang and the license header:

```python
#!/usr/bin/python3

#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#
```

Use the fixed path `#!/usr/bin/python3`, not `/usr/bin/env`.

Source files keep the `.py` extension in the package.
A script installed as a command drops it: `files/my-tool.py` is installed as `/usr/sbin/my-tool`.
Commit hooks keep the extension: `ns.commit` runs `.py` hooks inside its own process, and any other hook as a separate command.

## Entry point

A script puts its code in a `main()` function, called under the `__main__` guard:

```python
def main():
    ...


if __name__ == "__main__":
    main()
```

Commit hooks are the exception: `ns.commit` runs them with a `changes` variable already defined, so they have no `main()` and no guard.

## Libraries

- Read and write UCI with `euci`, not `uci`.
- Use the helpers of the [`nethsec` library](../reference/python3-nethsec.md) instead of writing your own, for example `nethsec.utils.generic_error()` and `nethsec.utils.validation_error()` for API errors.

## UCI commits

Scripts called by the API never commit UCI changes: the caller applies them with `ns.commit`.
Commit only when there is no other way, and say why in a comment.

Scripts that run on first boot, before the API, can commit.

## Tests

Changes to the `nethsec` library add or update its tests, which run in a container:

```shell
cd packages/python3-nethsec
./test.sh
```

CI runs the same tests on every change to `packages/python3-nethsec/`.
