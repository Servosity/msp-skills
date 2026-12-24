# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.5] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.1.4] - 2026-12-17

### Security
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A stored credential in an MCP tool result is masked in place.** Only the fields that carry it read `[redacted]`; the rest of the result comes back, where before the whole result was withheld. A credential shorter than 8 characters is matched only as a whole word, so ordinary output is no longer withheld by chance.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `KEEPER_MCP_READ_ONLY=1` for read-only access. To enable writes, set `KEEPER_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.1.3] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.2] - 2026-11-10

### Fixed
- **Writing to the local store costs almost no CPU.** The credential check on rows written to the local store read every row through each decoder it knows. It now refuses a row only when the row carries a secret a vendor response returned (raw or JSON-escaped) and stores every other row unread. The local store is no longer searched for this program's own credentials; what the CLI prints, writes to other files or sends is checked exactly as before (#612).

## [0.1.1] - 2026-11-09

### Changed
- **Lower startup cost.** The credential check over the program's own fixed text and the local store's fixed SQL statements reads its verdict from a table built for this connector, instead of decoding that text again in every process (about 0.5 CPU-s at startup and 0.4 CPU-s on each store open). A credential in that text is withheld exactly as before (#662).

### Fixed
- **Local store memory no longer climbs.** The credential check on rows written to the local store no longer grows with each page or spikes on one large record. The check is exactly as strict as before (#612).
- **One withheld row no longer drops the rest.** A row the credential check keeps out of the local store is skipped instead of failing its whole batch, so every other row is stored (#612).

## [0.1.0] - 2026-11-05

### Added
- First release: read-only Keeper admin and MSP reports through Keeper Commander Service Mode, as a CLI and an MCP server.
- `posture report`, `posture diff`, `posture runs` and `events list`: cross-client 2FA, password health, BreachWatch, inactivity and seats, with stored history and a change feed.
- `users risk`, `users hygiene` and `users find` across every managed company, from the newest stored run.
- A fixed command allowlist (`keeper-cli allowlist`); no path to a vault record.
- The shared credential kit: the Service Mode API key is held from the first statement of the program and withheld from every output, file, log and MCP result.

### Security
- The API key goes only to `KEEPER_BASE_URL` over https. Plain http is refused on every host, localhost included, and no redirect is followed.
