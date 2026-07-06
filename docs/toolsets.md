# Toolsets

Pass any subset to `ADO_TOOLSETS` (e.g. `ADO_TOOLSETS=core,wit,git`). 7pace uses the toolset name `sevenpace`. An unrecognized name fails startup with an error listing the valid names, rather than silently registering fewer tools than expected.

| Toolset        | Host           | Covers                                                            |
| -------------- | -------------- | ---------------------------------------------------------------- |
| `core`         | dev.azure.com  | projects (CRUD), teams, team members, team settings/field values/iterations, processes |
| `wit`          | dev.azure.com  | work items (CRUD, batch update), WIQL, comments, types, fields, tags, attachments, revisions, recycle bin |
| `git`          | dev.azure.com  | repos (create/delete/import), branches, commits, file commits, PRs (+ iterations/diffs), threads, reviewers, votes, statuses, annotated tags, pushes |
| `pipelines`    | dev.azure.com  | pipelines, runs, builds, logs, definitions (CRUD), tags, artifacts |
| `release`      | vsrm           | release definitions (CRUD), releases, deployments, approvals     |
| `test`         | dev.azure.com  | test plans, suites, cases, runs, results, points, configurations |
| `boards`       | dev.azure.com  | backlogs, iterations, capacity, boards, columns                  |
| `artifacts`    | feeds          | feeds, packages, package versions                                |
| `wiki`         | dev.azure.com  | wikis (CRUD/rename), pages (CRUD, append, list-tree, by-id, stats), attachments, moves |
| `graph`        | vssps          | users, groups, memberships                                       |
| `security`     | dev.azure.com  | security namespaces, access control lists                        |
| `servicehooks` | dev.azure.com  | subscriptions (CRUD)                                             |
| `dashboards`   | dev.azure.com  | dashboards, widgets                                              |
| `audit`        | auditservice   | audit log query                                                  |
| `distributedtask` | dev.azure.com | variable groups, environments, agent pools, secure files, deployment groups |
| `serviceendpoint` | dev.azure.com | service connections (endpoints, CRUD) and types               |
| `policy`       | dev.azure.com  | branch/repo policy configurations (CRUD), types, PR evaluations  |
| `search`       | almsearch      | code, work item, and wiki full-text search (multi-value scoping, sort, facets) |
| `processes`    | dev.azure.com  | process customization (CRUD): work item types, fields, states, behaviors |
| `memberentitlement` | vsaex     | user/group entitlements (licensing)                             |
| `notification` | dev.azure.com  | notification subscriptions (CRUD) and event types                |
| `extension`    | extmgmt        | installed extensions (list, install/uninstall/enable/disable)    |
| `tfvc`         | dev.azure.com  | TFVC changesets, branches, items                                |
| `advsec`       | advsec         | Advanced Security code-scanning alerts                          |
| `approvals`    | dev.azure.com  | pipeline run approvals and checks (configurations CRUD)         |
| `identities`   | vssps          | legacy identity lookup                                          |
| `operations`   | dev.azure.com  | async operation status                                         |
| `profile`      | vssps          | the authenticated user's profile                              |
| `macros`       | dev.azure.com  | composite tools: complete PR, create bug, publish wiki page (+images) |
| `stats`        | dev.azure.com  | surveys: contributors (repo/project/org), PR/work-item/build stats |
| `favorites`    | dev.azure.com  | list/create/delete the caller's favorites (queries, dashboards, etc.) |
| `deliveryplans` | dev.azure.com | list delivery plans and get a plan's metadata                   |
| `notes`        | local (SQLite) | engineering notes (project/env/service/version/repo/branch/users, time range): add/list/get/update/delete/summary, distinct-value listing, key/value config, optional 7pace push/pull |
| `sevenpace`    | timehub.7pace  | worklogs, worklog↔work-item joins, work-item time rollups, budgets, raw OData query, plus a best-effort write endpoint for new worklogs |

See the full [Tools](tools.md) list for the individual tools in each toolset.
