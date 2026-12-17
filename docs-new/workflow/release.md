---
title: Release
parent: Development workflow
---

# Release

Publish a new image or new packages to the NethSecurity repositories.

## Branches and channels

Each branch publishes to a channel of the [package repositories](../components/repositories.md):

| Branch | Channel |
| --- | --- |
| `main` | `dev` |
| `staging` | `staging` |
| `release` | `stable` |

Move changes from `main` to `staging`, and from `staging` to `release`, by merging or by cherry-picking, depending on what has to ship.

## Versions

The `staging` and `release` builds take the version from `build.conf.defaults`: `NETHSECURITY_VERSION`, followed by `BUILD_SEMVER_SUFFIX` when it's set.

The first build of a version uploads the image and the packages.
Later builds of the same version upload only the packages: the published image never changes.

## Release an image

1. On `main`, set `NETHSECURITY_VERSION` in `build.conf.defaults` to the new version, and `OWRT_VERSION` too if the image moves to a new OpenWrt release.
2. For a pre-release, add `BUILD_SEMVER_SUFFIX`, for example `BUILD_SEMVER_SUFFIX=-beta.1` or `-rc.1`.
3. Move the change to `staging`: the pre-release is published to the `staging` channel.
   Repeat with the next suffix until the image is ready.
4. Remove `BUILD_SEMVER_SUFFIX` and move the change to `release`: the image is published to the `stable` channel.
5. Tag the release commit with the version, following [semantic versioning](https://semver.org/), for example `8.8.1`, and draft a GitHub release from the tag.
   Attach the manifest and the SBOM from the artifacts of the release build, not the image.
6. Update the changelog in the [administrator manual](https://github.com/NethServer/nethsecurity-docs), and merge the pending documentation pull requests.
7. Close the issues and the milestone, archive the done items on the project board, and release the controller if it needs to.
8. Publish the announcement on [NethServer Community](https://community.nethserver.org) and the [Nethesis Partner Portal](https://partner.nethesis.it).

## Release packages

1. List the packages that changed since the last release, with their versions and commits:

   ```shell
   git fetch origin
   tools/release-changes.py origin/release origin/main
   ```

2. Bump `PKG_VERSION` or `PKG_RELEASE` of each changed package in a release commit, following the [version rules](../guidelines/packages.md#versions).
   Feature and fix commits leave versions alone.
3. Move the change to `staging`, then to `release`.

The packages are published for the current image version.
Changes that work only with a new image get the `needs image` label and wait for the next image.

Units with a subscription get the packages from the subscription repository, after a delay: see [Package repositories](../components/repositories.md).

## Supported images and security fixes

Package updates go only to the current image.
A fix for an older image ships as a new image of the current version.

- A new image is released for every OpenWrt release.
- A critical CVE (CVSS 9.0 to 10.0) in userspace ships as a package update with the fix cherry-picked, or as a new image when that isn't possible.
- Lower-rated CVEs wait for the next OpenWrt release.
