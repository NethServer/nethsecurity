---
title: Configure the image
parent: Development workflow
---

# Configure the image

Choose which packages and OpenWrt options go into the image, and for which hardware target.

## How the configuration is built

When the builder container image is built, [`builder/configure-build.sh`](https://github.com/NethServer/nethsecurity/blob/main/builder/configure-build.sh) writes the OpenWrt `.config`:

1. it concatenates every `config/*.conf` fragment
2. it adds the version settings
3. it appends `config/targets/<TARGET>.conf`
4. it runs `make defconfig`, which adds the dependencies and fills in every option left out

The target file comes last, so its lines win over the fragments.

## Add a package or an option

Add the lines to a fragment in `config/`, one fragment per feature, named after the feature.
A fragment holds every package and option its feature needs, for example `config/nat_helpers.conf`:

```text
CONFIG_PACKAGE_kmod-nf-nathelper=y
CONFIG_PACKAGE_kmod-asn1-decoder=y
CONFIG_PACKAGE_kmod-lib-textsearch=y
CONFIG_PACKAGE_kmod-nf-nathelper-extra=y
```

- `=y` builds the package and puts it in the image.
- `=m` builds the package and publishes it in the repository, without putting it in the image: users install it with `apk` when they need it.

## Find the lines for a fragment

Use `make menuconfig` in the builder and compare the configuration before and after your changes:

1. Open a shell in the builder:

   ```shell
   ./build-nethsec.sh bash
   ```

2. Save the current configuration as a diff:

   ```shell
   ./scripts/diffconfig.sh > /tmp/before
   ```

3. Select the packages and options in `make menuconfig`, then save and exit.

4. Show what changed:

   ```shell
   ./scripts/diffconfig.sh > /tmp/after
   diff /tmp/before /tmp/after
   ```

   The lines starting with `>` are the new ones.

5. Copy the new lines into a fragment in your clone.
   The builder container is removed when you exit the shell, so copy them before you exit.

## Add a target

1. Create `config/targets/<name>.conf` with the `CONFIG_TARGET_*` lines of the hardware: target, subtarget, profile and package architecture.
   See `config/targets/x86_64.conf` for the default target.
2. Build with the new target:

   ```shell
   TARGET=<name> ./build-nethsec.sh
   ```

## Add files to the image

Files in `files/` are copied into the image as they are, keeping their path: `files/etc/config/firewall` becomes `/etc/config/firewall`.

Use `files/` only to override OpenWrt or upstream packages, for example:

- `files/etc/config/firewall`: the default firewall configuration
- `files/etc/modules.d/`: empty files that stop the NAT helper modules from loading at boot
- `files/etc/uci-defaults/`: first-boot changes to the defaults of upstream packages

Anything that belongs to a NethSecurity feature goes in its package instead, so it can be updated without a new image.
See [Packages](../backend/packages.md).
