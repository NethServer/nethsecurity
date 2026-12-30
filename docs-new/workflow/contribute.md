---
title: Contribute
parent: Development workflow
---

# Contribute

How a change gets from your branch into NethSecurity.

## Handbook

NethSecurity follows the [developer handbook](https://handbook.nethserver.org/) for the shared process:

- [Issues and releases](https://handbook.nethserver.org/issues/)
- [Pull requests](https://handbook.nethserver.org/pull_requests/)
- [Commit messages](https://handbook.nethserver.org/commit_messages/)
- [Version numbering](https://handbook.nethserver.org/version_numbering/)

The rules below are specific to NethSecurity, and win where they differ from the handbook.

## Issues

Open issues in [NethServer/nethsecurity](https://github.com/NethServer/nethsecurity/issues).

- Title: `Area: problem`, for example `IPsec: deleted tunnels stay listed in the IPsec firewall zone`.
- Type: Bug or Feature.
- Milestone: the image the change is planned for, for example `8.9.0`.
- Project: NethSecurity.

A bug report has the steps to reproduce, the expected and the actual behavior, and the image and package versions.
A feature request explains why it's needed and the solution you propose.

Labels:

| Label | Meaning |
| --- | --- |
| `testing` | The packages are available from the testing repositories |
| `verified` | All test cases passed |
| `needs image` | The change works only with a new image |
| `controller` | The issue is about the controller |
| `milestone goal` | An announced goal of the milestone |

## Commit messages

Use `type(scope): subject`, all lowercase, for example `fix(ns-api): export tunnel minimum TLS version`.

- Type: `feat`, `fix`, `build`, `chore`, `docs`, `refactor` or `perf`.
- Scope: the package, like `ns-api` or `adblock`, or the area, like `kernel` or `build`.
  Leave it out when the change has no single scope.

Pull requests are squash-merged, and GitHub adds the pull request number to the subject: `fix(ns-api): export tunnel minimum TLS version (#2087)`.
When the history of the changes must be preserved, rebase instead: every commit lands on the branch with its own message.

## Pull requests

Open pull requests against `main`: everything stays in `main` until it's released.
Work on a future image that would break the current one, like a move to a new OpenWrt version, goes in a `next/<version>` branch, for example `next/8.10.0`, while `main` keeps supporting the current release.

The description says what changes and why, and ends with `Closes: <issue URL>` when there is an issue.
The issue carries the test cases, following the [handbook flow](https://handbook.nethserver.org/issues/).
A pull request without an issue adds a "How to test" section instead.
When useful, add a "Notes for the release" section.

A pull request needs at least one approval before merging.
Push directly to `main` only for version bumps.

## Branches and channels

Every push to `main` builds an image and publishes it to the `dev` channel.
Changes reach the `staging` and `stable` channels through the `staging` and `release` branches: see [Release](release.md).

## Pull request builds

A pull request that changes `builder/`, `config/`, `files/`, `packages/`, `patches/`, `build.conf.defaults`, `build-nethsec.sh` or the workflows builds an image in CI.

- The image, its manifest, its SBOM and the build logs are attached to the workflow run as artifacts.
- The image and the packages are published to the `pr<number>` channel, for example `pr2087`, which is removed when the pull request is closed.

Pull requests from forks get only the artifacts: they have no access to the repository credentials, so nothing is published to a channel.
