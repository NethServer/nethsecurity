---
title: Build
parent: Development workflow
---

# Build

Build a NethSecurity image or a single package from your clone of the repository.

## Before you start

You need a Linux machine with Git, rootless Podman and Internet access: the build clones OpenWrt and its package feeds.

Settings come from three places, each overriding the one before:

1. `build.conf.defaults`, tracked in Git: the OpenWrt and NethSecurity versions and the target.
2. `build.conf`, ignored by Git: your local overrides.
3. Environment variables set when you run the build.

To change a setting for every build, create `build.conf` with only the variables you change, one `NAME=value` per line.
Everything else keeps following `build.conf.defaults` when the repository updates it.
See [Build variables](../reference/build-variables.md) for every variable.

Packages are signed with a throwaway key generated at build time, unless you provide one: see [Sign packages](../how-to/sign-packages.md).

## Build the image

From the root of the repository, run:

```shell
./build-nethsec.sh
```

The script builds the `nethsecurity-next` container image from `builder/Containerfile`, then runs `make` inside a container named `nethsecurity-builder`.
The container image copies `packages/`, `patches/`, `files/` and `config/` from your clone, so every run builds your current changes.

When the build succeeds, the script replaces `bin/` with the build output:

- the image under `bin/targets/`: for the default target, `bin/targets/x86/64/nethsecurity-<version>-x86-64-generic-squashfs-combined-efi.img.gz`
- the packages under `bin/packages/` and `bin/targets/`, depending on the package

The build logs go to `build-logs/`, also when the build fails.

## Build one package

A package needs the build tools, the toolchain and the kernel before it can compile.
Pass the `make` targets to the script in this order, with the package before `package/index`:

```shell
./build-nethsec.sh tools/install toolchain/install \
    target/linux/compile package/kernel/linux/compile \
    package/ns-api/compile \
    package/index
```

To build more packages, list each `package/<name>/compile` before `package/index`.
Dependencies are built with the package, so you don't list them.

The target uses the package's directory name, which can differ from the package name when one Makefile builds several packages.
The package must be enabled in a `config/*.conf` fragment: otherwise the build skips it with `package not selected` and still succeeds.

The package ends up under `bin/packages/` or `bin/targets/`, depending on the package.
`bin/` holds only the result of the last build, so this removes any image you built before.

For the full compiler output, set `BUILD_VERBOSE=1` before the command.

## Open a shell in the builder

```shell
./build-nethsec.sh bash
```

The shell starts in `/home/buildbot/openwrt`, the OpenWrt tree, where you can run `make` and the OpenWrt scripts.
The container is removed when you exit: changes outside the build volumes are lost, so make your changes in your clone and rebuild.

## Start clean

The build keeps part of the OpenWrt tree in Podman volumes, so later builds are faster.
`build-nethsec.sh` creates five volumes for each OpenWrt version:

| Volume | Path in the builder |
| --- | --- |
| `nethsecurity_builder_<OWRT_VERSION>_build` | `/home/buildbot/openwrt/build_dir` |
| `nethsecurity_builder_<OWRT_VERSION>_staging` | `/home/buildbot/openwrt/staging_dir` |
| `nethsecurity_builder_<OWRT_VERSION>_cache` | `/home/buildbot/openwrt/.ccache` |
| `nethsecurity_builder_<OWRT_VERSION>_downloads` | `/home/buildbot/openwrt/download` |
| `nethsecurity_builder_<OWRT_VERSION>_dl` | `/home/buildbot/openwrt/dl` |

To start from scratch, remove them all:

```shell
podman volume rm $(podman volume ls -q --filter name=nethsecurity_builder_)
```
