---
title: Patch upstream
parent: Development workflow
---

# Patch upstream

Change an OpenWrt package or the kernel without taking it over, or take over a package when the changes are too many for a patch.

## Patch or fork

A patch keeps the upstream package and applies the NethSecurity changes on top at build time.
A fork copies the whole package into `packages/`: the NethSecurity feed comes first, so the fork replaces the upstream package with the same name.

There is no fixed rule: patch small changes, fork when you would change so much that a patch gets hard to maintain.

In a fork, put every change between two comment lines, written in the comment syntax of the file, so the NethSecurity code stands out from upstream:

```shell
# Start NethSecurity patch
"nft-reload")
    f_temp
    f_nftremove
    f_nftadd
    ;;
# End NethSecurity patch
```

This example is from [`adblock.sh`](https://github.com/NethServer/nethsecurity/blob/main/packages/adblock/files/adblock.sh).
Existing forks don't all have the markers yet: add them to the code you touch.

## How patches are applied

When the builder container image is built, [`builder/apply-patches.sh`](https://github.com/NethServer/nethsecurity/blob/main/builder/apply-patches.sh) applies every `.patch` file under `patches/` with `patch -p1`, from the folder of the OpenWrt tree that matches its path:

- `patches/feeds/packages/<name>.patch` is applied in `feeds/packages/`
- `patches/target/linux/generic/<name>.patch` is applied in `target/linux/generic/`

Write one patch per change, from the root of the feed or of the kernel folder, so one change can touch several packages of the same feed.
If a patch doesn't apply, the build stops.

## Create a feed patch

1. Open a shell in the builder:

   ```shell
   ./build-nethsec.sh bash
   ```

2. Stage the current state of the feed.
   The builder already applied the existing NethSecurity patches, and staging them keeps them out of your diff:

   ```shell
   git -C feeds/packages add -A
   ```

3. Edit the files under `feeds/packages/`.

4. Save your changes as a patch:

   ```shell
   git -C feeds/packages diff > /tmp/100-<package>-<change>.patch
   ```

5. From another terminal, while the shell is still open, copy the patch into your clone:

   ```shell
   podman cp nethsecurity-builder:/tmp/100-<package>-<change>.patch patches/feeds/packages/
   ```

For other feeds, replace `packages` with the feed name, for example `luci`.

## Create a kernel patch

Follow the same steps in `target/linux/generic/`:

```shell
git -C target/linux/generic add -A .
# add or edit files, for example a backport in backport-6.12/
git -C target/linux/generic add -N <new files>
git -C target/linux/generic diff --relative > /tmp/100-<change>.patch
```

`git add -N` makes new files, like a backport, show up in the diff.
`--relative` writes the paths from `target/linux/generic/`, where the patch is applied.
Copy the patch into `patches/target/linux/generic/` in your clone.

Remove a backport when `OWRT_VERSION` moves to an OpenWrt release that already has the fix.

## Patch the source code of a package

To change the source code of a package, not its Makefile or files, follow [Working with patches](https://openwrt.org/docs/guide-developer/toolchain/use-patches-with-buildsystem) in the OpenWrt docs.
The result is a new file in the package's `patches/` folder: save it in a feed patch with the steps above, using `git add -N` for the new file.
