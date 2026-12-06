# AGENTS.md — ghsp (GitHub Security Peek) Code Guidelines

This document is the source of truth for code review standards and engineering conventions in `ghsp`. It is intended for both human contributors and AI agents.

`ghsp` is a lightweight, `gh`-native Go CLI that archives GitHub pull requests, issues, force-push diffs, edit histories, and attachments locally before an account ban or deletion, and replays them offline.

---

## Referenced Documents

If a path changes, update it here and in any inline references.

- [README](README.md) — installation, commands, storage layout, and red-flag checks
- [Command Guide](docs/COMMANDS_GUIDE.md) — copy-pasteable command reference
- [Makefile](Makefile) — `vet`, `test`, `test-unit`, `build`, `build-all`, `install`, `uninstall`
- [Test Workflow](.github/workflows/test.yml) — CI vet, live tests, and cross-platform build checks
- [Release Workflow](.github/workflows/release.yml) — `v*` tag release build and GitHub Release publishing

---

## 1. Repository Topology

```text
main.go                  # CLI entrypoint
internal/
  cli/                   # Cobra commands (archive, pr, issue, status, delete), completion, TTY spinner
  gh/                    # go-gh/v2 GraphQL + REST fetcher, SSRF-safe HTTPS asset downloader
  store/                 # Flat-file storage (<root>/<owner>/<repo>/{pull,issue}/<n>/), atomic writes
  scan/                  # 4 simple, deterministic red-flag checks on diffs and timelines
  render/                # gh-style terminal output, ANSI sanitizer, and report.md generator
scripts/
  install.sh             # macOS/Linux installer + auto-completion setup
  install.ps1            # Windows PowerShell installer + $PROFILE completion setup
docs/
  COMMANDS_GUIDE.md      # User command examples
```

---

## 2. Repo-Wide Rules

### 2.1 Runtime, Dependencies, and Builds
- **Go with `CGO_ENABLED=0`:** All release targets (`linux`, `darwin`, `windows` for `amd64`/`arm64`) must compile as static binaries without CGO.
- **Keep dependencies minimal:** Reuse stdlib and `github.com/cli/go-gh/v2` + `github.com/spf13/cobra`. Do not add SQLite, ORMs, `go-git`, TUI frameworks, or background daemons.

### 2.2 Formatting, Linting, and Comments
- **Formatting & Vet:** Run `make vet` (`go vet ./...`) and keep all Go files `gofmt`-clean.
- **Package comments:** Every Go package must have a `// Package <name> ...` (or `// Command ghsp ...`) doc comment.
- **Plain-English comments:** Write concise docstrings on exported functions and types. Keep inline comments focused on non-obvious *why* (e.g., GitHub API quirks, security boundaries, atomic write invariants) in simple language.
- **Keep docs in sync:** When adding or changing CLI commands, flags, or red-flag rules, update [README.md](README.md) and [docs/COMMANDS_GUIDE.md](docs/COMMANDS_GUIDE.md) in the same PR.

### 2.3 Commits and Releases
- Use Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`).
- Releases are triggered by pushing `v*` tags (`git tag -a vX.Y.Z -m "vX.Y.Z" && git push origin vX.Y.Z`), which runs `.github/workflows/release.yml`.

---

## 3. Security & Scope Guardrails

Because `ghsp` handles untrusted PRs/issues and uses the user's `gh` token, treat these rules as non-negotiable:

1. **Never execute or check out untrusted code:** Do not run `git clone`, `git checkout`, or repo hooks on archived PRs. Store code changes strictly as inert `.diff` / `.patch` text files.
2. **Protect the GitHub token:** Read auth only via `go-gh/v2` (`gh` CLI session / `GH_TOKEN`). Never log, print, or serialize the token into `item.json` or `report.md`.
3. **SSRF & redirect safety:** Embedded asset downloads must enforce `https://` only, block private/loopback/link-local/multicast IPs (`isBlockedIP`), connect to the validated IP to prevent DNS rebinding, and strip `Authorization` on cross-origin redirects.
4. **Path traversal safety:** Validate `owner`/`repo` slugs (`validSlugRe`), reject `..` or `/` in `--commit` SHA filters, and sanitize relative paths in `store.SaveFile`.
5. **Terminal escape injection safety:** Pass untrusted GitHub strings (`Title`, `Author`, `Label`, `Body`, `DiffHunk`, `Commit` messages, diffs) through `render.SanitizeTerminal` before writing to a terminal.
6. **No noisy heuristics:** Keep `internal/scan` deterministic and simple. Do not add AST parsing, SAST rulesets, or entropy/base64 guessing.

---

## 4. Per-Package Guidelines

### 4.1 `internal/cli`
- Mirror `gh` CLI UX (`-R owner/repo`, auto-detect current git repo, `--json`, `-c/--comments`).
- Keep `ghsp pr view` / `pr diff` / `issue view` predictable: accept both numbers and GitHub URLs, and when `-R` is omitted, fall back to resolving uniquely from the local archive (`resolveArchivedTarget`).
- `startSpinner` writes only to `os.Stderr` and only when `term.FromEnv().IsTerminalOutput()` is true so piped/JSON output stays clean.
- Deduplicate targets in `ghsp archive` (`deduplicateTargets`) so overlapping flags don't re-fetch the same item.

### 4.2 `internal/gh`
- Reuse `Client.httpClient` across REST calls for connection pooling; use bounded concurrency (4 workers) for commit patches and assets.
- GitHub's GraphQL `search(type: ISSUE)` requires `is:pr` or `is:issue` in the query string; `SearchByAuthor` queries both separately and merges them.
- Preserve `userContentEdits` on PRs, issues, comments, and review comments, as well as `HeadRefForcePushedEvent` (`beforeCommit` / `afterCommit`) and `isMinimized` / `isOutdated` flags.

### 4.3 `internal/store`
- Storage root precedence: `--dir` > `GHSP_DIR` > `$XDG_DATA_HOME/ghsp` > `~/.local/share/ghsp`.
- Directory layout: `<root>/<owner>/<repo>/{pull,issue}/<number>/`.
- Use `writeAtomic` (temp file + `os.Rename`) for all writes so interrupted runs never corrupt `item.json` or patches.
- Never overwrite or delete an existing local archive if an upstream fetch fails (e.g., if GitHub already returned `404`).

### 4.4 `internal/scan`
- Maintain only the 4 simple checks:
  1. `whitespace-obfuscation` (added line `>300` chars or `>40` consecutive spaces/tabs)
  2. `invisible-bidi-unicode` (BiDi overrides and zero-width chars)
  3. `force-push-bot-suppression` (`force_push` event + `outdated`/`minimized` bot comment)
  4. `sensitive-file-touch` (CI/build/test-runner config files, deduplicated per file)
- Scan both `pr.diff` and all archived `commits/*.patch` / `commits/forcepush-*.diff` files.

### 4.5 `internal/render`
- **Terminal (`render.go`):** Keep plain message prose in the default terminal foreground; only highlight senders, timestamps, state/bot/outdated/minimized/force-push/edit badges, headings, code blocks, links, `#refs`, and `@mentions`. Never hide collapsed or outdated comments.
- **Markdown (`report.go`):** `BuildMarkdownReport` must emit clean, ANSI-free Markdown suitable for GitHub Web UI and Gists.

---

## 5. Testing Rules

- **No mocks for GitHub API:** Integration and E2E tests (`TestRealArchiveAndOfflineReplay`, `TestEndToEndBinaryCLI`) must run against real GitHub targets using active `gh` auth and write only to `t.TempDir()`.
- **Fast offline unit tests:** Pure unit tests (`scan`, `store`, `render`, URL/target parsing, SSRF IP blocking, completion generation) must pass under `make test-unit` (`go test -v -short ./...`).
- **Pre-commit check:** Always run `make vet && make test` (or `make test-unit` offline) before pushing.
