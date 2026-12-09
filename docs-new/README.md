# Writing the developer docs

The developer docs are split by what a page is for.
Pick the section first, then copy the matching template from `_templates/`.

| Section | A page answers | Template |
| --- | --- | --- |
| `concepts/` | How does it work, and why is it built this way? | `_templates/concept.md` |
| `how-to/` | How do I do a specific task? | `_templates/how-to.md` |
| `reference/` | What are the exact values, options or formats? | `_templates/reference.md` |
| `process/` | How does the team release, support and ship? | `_templates/process.md` |

A page belongs to one section only.
When a topic needs both an explanation and steps, write two pages and link them.

## Front matter

Every page starts with:

```yaml
---
title: Build locally
parent: How-to
---
```

`title` is the navigation label, `parent` is the section title.
Pages about tasks on a running unit, not development, get `audience: admin` in the front matter and this line right under the heading:

```markdown
> Administrator task: run on a NethSecurity unit, not in the build environment.
```

## Writing rules

Wording follows the Nebula [writing guidelines](https://nethesis.github.io/nebula-design-system/writing-guidelines.md) and [glossary](https://nethesis.github.io/nebula-design-system/glossary.json), limited to the parts that fit prose: voice and tone, capitalization, units and the terms for NethSecurity and all products.
On top of those:

- One H1 per page, same text as `title`.
- One sentence per line, so diffs stay readable.
- Commands, packages and files go in backticks, headings included: `` ## `api-cli` ``.
- Name UI pages, menu items and buttons exactly as the UI shows them.
- Every fenced code block names its language: `shell`, `text`, `yaml`, `json`, `python`.
- Commands run on a unit use `shell` and show no prompt.
- Link to the live file on GitHub instead of copying its content.
- Say a thing once: link to the page that owns it.

## Lint

Run both linters from this folder:

```shell
markdownlint-cli2
vale .
```

`.markdownlint-cli2.yaml` checks the markdown structure.
`.vale.ini` and `.vale/styles/NethSecurity/` check the wording.

## Migration from `docs/`

| Old page | New page | Notes |
| --- | --- | --- |
| `index.md` | `index.md` | |
| `quickstart.md` | dropped | Download, install and access already live in the manual. Console `setup` and the LuCI warnings move to `concepts/conventions.md`. |
| `design/index.md` | `concepts/architecture.md`, `concepts/conventions.md` | Goals and design go to architecture, zones, UCI options and commit hooks go to conventions. |
| `design/api.md` | `concepts/api.md`, `how-to/call-an-api.md`, `how-to/add-an-api.md` | |
| `design/admin_users.md` | `concepts/admin-users.md` | |
| `design/distfeed.md` | `concepts/repositories.md`, `how-to/change-repository.md` | Channel and apk overrides are admin tasks. |
| `design/pqc.md` | `concepts/post-quantum.md` | |
| `design/templates_database.md` | `reference/templates-database.md` | |
| `design/license_headers.md` | `reference/license-headers.md` | |
| `design/python3-nethsec-apidocs.md` | `reference/python3-nethsec.md` | |
| `design/nat_helpers.md` | `how-to/nat-helpers.md` | Admin. |
| `design/watchdog.md` | `how-to/watchdog.md` | Admin. |
| `design/doh.md` | `how-to/dns-over-https.md` | Admin. |
| `design/pppoe.md` | `how-to/pppoe-test-server.md` | |
| `design/dnsdist.md` | dropped | Only says dnsdist was removed in 8.6. |
| `build/index.md` | `how-to/build-locally.md`, `how-to/configure-the-image.md`, `how-to/patch-upstream.md`, `how-to/sign-packages.md`, `how-to/set-up-a-runner.md`, `reference/build-variables.md`, `reference/versioning.md`, `process/release-an-image.md` | Release steps merge with `development_process.md`. |
| `development_process.md` | `process/development.md`, `process/release-an-image.md`, `process/release-packages.md` | |
| `README.md` | not migrated yet | Docs tooling comes later. |

`concepts/architecture.md` also takes the build pipeline, web stack and logging summary that today live only in `AGENTS.md`.
