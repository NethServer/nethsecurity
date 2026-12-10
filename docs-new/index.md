---
title: Home
---

# NethSecurity developer docs

NethSecurity is a firewall distribution built on [OpenWrt](https://openwrt.org/), developed in the [NethServer/nethsecurity](https://github.com/NethServer/nethsecurity) repository.
These docs are for developers who know Linux and Git but not OpenWrt or NethSecurity, and want to understand how the system fits together, build an image, add or change a feature and release it.
To install and use NethSecurity, see the [administrator manual](https://docs.nethsecurity.org/en/latest/).

The docs have these sections:

- Development workflow: from a clone of the repository to a release.
- Coding guidelines: rules for Python, shell scripts, packages, APIs and docs.
- Architecture: the whole system on one page.
- Backend: how each subsystem works and how a package plugs into it.
- Frontend: the web interface and how it talks to the API.
- Components: parts used across the system, like authentication and package repositories.
- Reference: API methods, build variables and other values to look up.
- Examples: a sample package built step by step.
- How-tos: single tasks, including a few administrator tasks run on a unit.
