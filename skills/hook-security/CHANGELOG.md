# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.3] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.1.2] - 2026-12-16

### Security
- Updated the CLI and MCP server to Go 1.26.12 and `mcp-go` v1.8.0.
- The MCP setup examples use `HOOK_SECURITY_MCP_READ_ONLY=1` for read-only access. To enable writes, set `HOOK_SECURITY_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Campaign lists preserve the cursor returned by Hook Security, including a cursor of `0`, when fetching the next page.

## [0.1.1] - 2026-11-14

### Fixed
- **`store_status` no longer stays `partial` for good when your token cannot read a resource.** A resource Hook refuses this token (HTTP 403) is now recorded as skipped instead of half-finished. `search` and `sql` report `complete_with_skips` when everything else finished and name what was skipped under `skipped_forbidden`. A resource that failed for any other reason still leaves the store `partial` and is named under `incomplete_resources`, and the `sync` summary names both. The `sync` exit code is unchanged ([#692](https://github.com/Servosity/msp-skills/issues/692)).
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling, not what the sync achieved. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.1.0] - 2026-11-11

### Added
- Every read-only endpoint of Hook's API v1 as a CLI command and an MCP tool:
  organizations and their summaries, campaigns and results, enrollments and batches,
  courses, people, groups and billable users.
- `client-risk`: clients ranked by phishing click rate, with a fleet rate computed from
  totals.
- `clicked-untrained`: people who clicked and have not finished training, with course
  status and due date.
- `overdue-training`: overdue training grouped by client, with `--counts-only` to leave
  out names and emails.
- `qbr`: one client's quarterly review data in one command.
- Optional local SQLite copy through `sync`, with `search` and `sql`.

### Security
- The shared credential kit holds every credential from process start and withholds any
  output, file write or outbound request carrying one, in any encoding.

### Fixed
- `qbr --days N` now covers exactly N days, counting the end date.
- `doctor` reports a 403 from the credential probe as a warning, so `--fail-on warn` sees it.
