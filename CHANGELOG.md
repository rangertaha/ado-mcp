# Changelog

All notable changes to this project are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.2] - 2026-07-06

Grows to **274 tools across 34 toolsets** and **7 workflow prompts**, adding the `ado` CLI, a local notes store with optional 7pace sync, and a broad correctness pass across the existing toolset (pagination, response envelopes, request shapes, API versions, and URL scoping).

### Added

- **`ado` command-line tool** (built on `urfave/cli`): `ado mcp` runs the MCP
  server, `ado test` verifies Azure DevOps connectivity, and
  `ado note add|list|update|delete` manage the local notes store (no Azure
  DevOps credentials required for `note`).
- **Release tooling**: GoReleaser config producing archives for Linux, macOS,
  and Windows (amd64/arm64) plus a GitHub Release on tag push; `make snapshot`
  for local builds; svu-backed `make bump` / `make next` for
  conventional-commit versioning.
- **Documentation site**: MkDocs Material site published to GitHub Pages.
- **Version reporting** via `runtime/debug.ReadBuildInfo`, with an ldflags
  override (`internal.version`) for release builds.
- **Notes store** (`notes` toolset) — engineering notes (project, env, service,
  version, repo, branch, users, a real start/stop time range, summary, and
  body) persisted to SQLite (via GORM) under the user's application directory
  (`<user config dir>/ado-mcp/data/ado-mcp.db`, overridable with `ADO_MCP_HOME`).
  Tools: `notes_add`, `notes_list`, `notes_get`, `notes_update`, `notes_delete`,
  `notes_summary`, `notes_list_values` (deduped/sorted distinct values per
  dimension), and a generic `notes_get_config`/`notes_set_config`/`notes_list_config`
  key-value store for remembered defaults.
- **7pace worklog sync** — `sevenpace_create_worklog` (a best-effort write tool
  against a separate, `SEVENPACE_REST_BASE`-configured 7pace REST endpoint,
  since the integrated Reporting API is read-only) plus `notes_push_sevenpace`
  (sends only a note's date/start/stop/summary as a new worklog) and
  `notes_pull_sevenpace` (creates notes from existing worklogs).
- **`new_note` prompt** — interactively creates a note field-by-field,
  suggesting defaults from `notes_list_values`/`notes_get_config`.
- **Application directory** — the server resolves and creates a per-user config
  directory on startup (`config.HomeDir`/`DataDir`).
- Client api-version negotiation (added in 0.1.x line) and broader unit tests
  across client, config, server, wiki, stats, wit, git, pipelines, release,
  boards, macros, 7pace, and the notes store.

### Changed

- The binary is now `ado` and the MCP server is launched via the `ado mcp`
  subcommand (previously the standalone `ado-mcp` binary). Install path is now
  `github.com/rangertaha/ado-mcp/cmd/ado`. Update MCP client configs to run
  `ado mcp`.

### Fixed

- **Pagination**: `graph_list_users`/`graph_list_groups`, `advsec_list_alerts`,
  `audit_query_log`, `dtask_list_deployment_group_targets`,
  `pipelines_list_builds`, `release_list_definitions`/`list_releases`/
  `list_deployments`, `wit_list_comments`, and `test_list_configurations`/
  `list_suites`/`list_cases` now return a `continuationToken` and actually
  page past the first batch of results, instead of silently discarding
  next-page data returned by Azure DevOps.
- **Wrong response envelopes**: `wit_list_deleted_work_items` and
  `deliveryplans_list` now decode Azure DevOps' actual `{count,value}` list
  envelope instead of a bare JSON array, which previously made both calls
  fail every time regardless of whether any data existed.
- **Corrupted attachments**: `wiki_create_attachment`, `wit_create_attachment`,
  and `macro_publish_wiki_page_with_images` now decode their base64 content
  before uploading; previously the base64 text itself was stored as the
  file's bytes, corrupting every attachment.
- **Wrong request shapes rejected by Azure DevOps**: `extension_set_state`
  (wrong endpoint/body for the real Update API), `wit_batch_update` (wrong
  HTTP method on the outer batch dispatch), `test_create_run` (a numeric
  plan ID sent where a string is required), and
  `processes_create_behavior`'s `inherits` field (was sending the response
  shape instead of the documented request shape) now match Azure DevOps'
  actual API contracts.
- **Wrong API versions**: `profile`, `search`, `memberentitlement`, `graph`'s
  descriptor lookup, `advsec` (introduced at a later API version than
  previously assumed), and `approvals`' plain endpoints (as opposed to its
  check-configuration endpoints) now request the correct `api-version`.
- **Wrong org/project URL scoping**: `dtask_create_variable_group` and
  `serviceendpoint_create`/`serviceendpoint_update` now hit Azure DevOps'
  actual organization-scoped endpoints instead of a project-scoped path that
  doesn't exist for those operations.
- **git branch references**: `git_list_commits`, `git_get_file`,
  `git_create_branch`, and `git_push_file` now accept a fully-qualified ref
  (e.g. `refs/heads/main`, the form returned by a repository's default
  branch or a pull request's ref names) as readily as a bare branch name,
  instead of silently failing to match anything.
- **Notes search/filter**: a literal `%` or `_` in `notes_list`'s `search` or
  `user` filter no longer matches unrelated notes (SQL `LIKE` wildcards are
  now escaped).
- **Reliability**: the notes SQLite store no longer returns sporadic
  "database is locked" errors under concurrent tool calls; the server now
  shuts down cleanly on SIGINT/SIGTERM instead of reporting every ordinary
  stop as a fatal error; an unrecognized `ADO_TOOLSETS` entry now fails
  startup with a clear message instead of silently registering fewer tools
  (or, if every entry is unrecognized, zero tools at all); the HTTP response
  cache is now bounded so a long-running server doesn't accumulate memory
  indefinitely; and a 429 (rate-limited) response now surfaces its
  `Retry-After` value and never triggers a spurious API-version retry.

## [0.1.1] - 2026-06-29

### Fixed

- **Release archive naming**: release archives are now named without a version
  segment (e.g. `ado-mcp_darwin_arm64.tar.gz` instead of
  `ado-mcp_0.1.0_darwin_arm64.tar.gz`), so the `releases/latest/download/...`
  links used throughout the install instructions keep resolving across
  releases instead of going stale the moment a new version ships.

### Changed

- Assorted README/docs polish (install instructions, configuration table,
  tool/prompt listings).

## [0.1.0] - 2026-06-29

Initial release: a Go MCP server exposing broad Azure DevOps coverage plus
7pace Timetracker — **188 tools across 31 toolsets** and **6 workflow prompts**.

### Added

- **Server foundation**
  - MCP server built on the official `modelcontextprotocol/go-sdk`, served over stdio.
  - Generic JSON REST client: PAT (Basic) and bearer auth, default/per-request
    `api-version`, paging (continuation tokens, `$top`/`$skip`), raw-body support
    for logs, and structured `APIError` responses.
  - Automatic `api-version` negotiation: on a 400 "version not supported", the
    client reads the server's supported versions and retries once — transparently
    handling preview-only endpoints.
  - Typed tool registration with JSON Schema inferred from Go structs (input and
    output), MCP annotation hints (read-only / destructive / idempotent), and
    list results wrapped as objects.
  - Configuration via environment: `ADO_ORG_URL`, `ADO_PAT`, `SEVENPACE_ORG`,
    `SEVENPACE_TOKEN`, `ADO_TOOLSETS`, `ADO_READONLY`.
  - Multi-host routing: `dev.azure.com`, `vssps`, `vsrm`, `feeds`,
    `auditservice`, `almsearch`, `vsaex`, `extmgmt`, `advsec`.

- **Azure DevOps toolsets** — core, work items (incl. WIQL, comments, tags,
  classification nodes, queries, relations, attachments), git (repos, branches,
  commits, file commits, pull requests, threads, reviewers, votes, statuses),
  pipelines/build, release, test, boards, artifacts, wiki, graph, security,
  service hooks, dashboards, audit, distributed task (variable groups,
  environments, agent pools, secure files), service endpoints, policy, search
  (code/work-item/wiki), processes, member entitlement, notifications,
  extensions, TFVC, advanced security, approvals & checks, identities,
  operations, and profile.

- **Composite macros** — complete (merge) a pull request, create a bug with an
  optional comment, publish a wiki page (create/update), and publish a wiki page
  with image attachments in one call.

- **Statistics / surveys toolset** — contributor stats per repo/project/org,
  pull-request activity, work-item breakdowns, and build success rates.

- **7pace Timetracker** — current user, users, activity types, and worklog CRUD.

- **Workflow prompts** — `triage_bug`, `review_pr`, `sprint_status`,
  `explore_repo`, `update_wiki_page`, `log_my_day`.

- **Project** — read-only mode, per-toolset filtering, README, MIT license,
  Makefile, and a GitHub Actions CI workflow (build/test/lint).

### Fixed

- Wiki page updates now send the required `If-Match` ETag, so editing an existing
  page works instead of failing with a precondition error (applied to both the
  `wiki` toolset and the `macro_publish_wiki_page` macro).
- Deleting a work-log entry that does not exist now reports "record not found"
  (and a non-zero exit) instead of falsely confirming the delete, matching the
  behavior of `log update` (`ado log delete` / `logs_delete`).
- Build-outcome stats now honor the `maxBuilds` cap exactly by clamping each
  page request to the remaining budget, instead of over-fetching a full page and
  tallying more builds than requested (`stats_builds`).
- Project-wide pull-request stats now skip a repository whose PRs cannot be read
  (reported via a new `skippedRepos` count) instead of aborting the entire scan,
  matching the commit-stats behavior (`stats_pull_requests`).
- API-version negotiation now compares against an `api-version` supplied via the
  request query and selects the newest matching supported version independent of
  the order the server lists them.

[Unreleased]: https://github.com/rangertaha/ado-mcp/compare/v0.1.2...HEAD
[0.1.2]: https://github.com/rangertaha/ado-mcp/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/rangertaha/ado-mcp/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/rangertaha/ado-mcp/releases/tag/v0.1.0
