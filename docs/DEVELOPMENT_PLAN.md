# `ghsp` Development Plan

Build in three focused phases. Each phase produces a working, testable binary with zero speculative abstractions.

---

## Phase 1: Project Scaffold, Storage & `ghsp archive`
**Goal:** Archive real PRs, issues, force-push commits, labels, CI check summaries, and images locally.

1. **Module & CLI Bootstrap**
   - `go mod init github.com/<owner>/ghsp` (using `github.com/cli/go-gh/v2` and `github.com/spf13/cobra`).
   - Implement `internal/store` path resolution (`--dir` > `GHSP_DIR` > `$XDG_DATA_HOME/ghsp` > `~/.local/share/ghsp`) and atomic file writes.
2. **GitHub Fetcher (`internal/gh`)**
   - GraphQL queries for PR (`title`, `body`, `bodyHTML`, `state`, `author`, `labels`, `statusCheckRollup`, `comments`, `reviews`, `reviewThreads` with `isOutdated`/`isMinimized`/`minimizedReason`, `timelineItems` including `HEAD_REF_FORCE_PUSHED_EVENT`).
   - GraphQL queries for Issue (`title`, `body`, `bodyHTML`, `state`, `author`, `labels`, `comments`, `timelineItems`).
   - Pagination handling for comments, review threads, and timeline items.
   - REST fetches for `pr.diff`, `pr.patch`, and `compare/{before}...{after}` / commit patches for force-push SHAs.
   - Asset downloader: parse image URLs from `bodyHTML`, strip `Authorization` on cross-origin redirects, save to `assets/`, and record local mapping.
   - Author/Org search: query `repo:owner/repo author:<user>` or `org:<org> author:<user>`, print `gh`-style table, and archive selected/all items.
3. **Verify Phase 1**
   - Run real integration tests against public GitHub PRs and issues.

---

## Phase 2: Offline Replay (`list`, `view`, `diff`)
**Goal:** Replay archived PRs and issues offline with `gh` CLI parity.

1. **Listing (`ghsp pr list`, `ghsp issue list`)**
   - Scan `item.json` files under `<root>/<owner>/<repo>/`, filter by `--author`, render `gh`-style table (`NUMBER`, `TITLE`, `AUTHOR`, `STATE`, `LABELS`, `ARCHIVED`) or `--json`.
2. **Viewing (`ghsp pr view`, `ghsp issue view`)**
   - Render header block (title, state, author, labels, CI checks summary) and Markdown body.
   - With `--comments`: merge issue comments, bot comments, review summaries, inline review threads (with `diffHunk` + file/line), and force-push events in **strict chronological order**.
   - Explicitly surface `[OUTDATED / COLLAPSED: <reason>]` on minimized/outdated comments—never hide them.
3. **Diffing (`ghsp pr diff`)**
   - Output `pr.diff` (respecting `NO_COLOR` / `GH_PAGER`).
   - With `--force-push`: display stored `beforeCommit` → `afterCommit` patch diffs.

---

## Phase 3: Lightweight Red-Flag Scanner & Polish
**Goal:** Surface diff-hiding tricks automatically during `archive` and `view`.

1. **Scanner (`internal/scan`)**
   - Scan added diff lines for `>300` chars or `>40` consecutive spaces/tabs.
   - Scan diffs/markdown for BiDi overrides and zero-width Unicode.
   - Correlate `force_push` events with `outdated`/`minimized` bot comments.
   - Persist findings in `item.json` and show a concise warning banner in `ghsp pr view`.
2. **Documentation & Release Polish**
   - Add `README.md` with install (`gh extension install` / `go install`) and usage examples.
   - Verify full `go test ./...` suite passes.
