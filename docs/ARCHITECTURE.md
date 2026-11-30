# `ghsp` Architecture & Specification

**`ghsp` (GitHub Security Peek)** is a lightweight Go CLI built on `github.com/cli/go-gh/v2` that archives GitHub PRs and issues locally before an account ban or deletion (`404`), and replays them offline in `gh` CLI style.

---

## 1. Scope

### Included
- **Auth & Context:** Uses existing `gh` CLI auth (`gh auth token` / `GH_TOKEN`) and infers `-R owner/repo` from the current git remote.
- **Targets:** Archive by PR number, Issue number, both together, full GitHub URL, or by `--author` (in a repo `-R` or across an `--org`).
- **Captured Data:**
  - PR/Issue metadata: title, body, state, author, `authorAssociation`, **labels**, timestamps.
  - Chronological timeline: human comments, **bot comments**, review summaries, and inline **review threads** (`path`, `line`, `diffHunk`, `isOutdated`, `isMinimized`, `minimizedReason`). Collapsed/outdated warnings are never hidden.
  - **Force pushes & commits:** `HeadRefForcePushedEvent` (`beforeCommit`, `afterCommit`, `actor`, `createdAt`) plus per-commit patches/diffs for both pre- and post-force-push SHAs.
  - **CI check summaries:** `statusCheckRollup` (check names, statuses, conclusions).
  - **Media/attachments:** Images/files resolved via `bodyHTML` signed URLs and saved to `assets/`.
- **Offline Replay (`gh`-style):**
  - `ghsp pr list` / `ghsp issue list`
  - `ghsp pr view <n> [--comments]` / `ghsp issue view <n> [--comments]`
  - `ghsp pr diff <n> [--force-push]`
- **3 Lightweight Red-Flag Checks:**
  1. Added diff lines `>300` chars or containing `>40` consecutive spaces/tabs.
  2. Invisible / BiDi Unicode (`U+202A–U+202E`, `U+2066–U+2069`, `U+200B`, `U+FEFF`).
  3. Suppression correlation (`force_push` event + `outdated`/`minimized` bot comment).

### Excluded
- No SQLite / ORMs / DB migrations (flat files only).
- No `go-git`, no `git clone`, and **never** `git checkout` of untrusted code.
- No full CI Actions `.zip` log downloads.
- No TUI frameworks, daemons/background watchers, plugin systems, or write/moderation actions.
- No full SAST / AST parsing / entropy heuristics.

---

## 2. Storage Location

### Default + Custom Override
Allowing users to choose where archives live is **explicitly supported** via flag and environment variable, with a predictable XDG default so offline `list`/`view`/`diff` work out of the box.

**Precedence (highest to lowest):**
1. `--dir <path>` CLI flag
2. `GHSP_DIR` environment variable
3. `$XDG_DATA_HOME/ghsp`
4. OS default: `~/.local/share/ghsp` (Linux/macOS) or `%LocalAppData%\ghsp` (Windows)

### Directory Layout
```text
<root>/
└── <owner>/
    └── <repo>/
        ├── pull/
        │   └── <number>/
        │       ├── item.json   # Metadata, labels, checks, chronological timeline, red flags
        │       ├── pr.diff     # Unified PR diff
        │       ├── pr.patch    # Full PR patch
        │       ├── commits/    # <sha>.patch for PR commits & force-push before/after SHAs
        │       └── assets/     # Downloaded images/attachments (<sha256-prefix>.<ext>)
        └── issue/
            └── <number>/
                ├── item.json   # Metadata, labels, chronological comments & timeline
                └── assets/     # Downloaded images/attachments
```

---

## 3. CLI Command Surface

```text
ghsp archive [-R owner/repo] [--pr <n>...] [--issue <n>...] [--author <user>] [--org <org>] [--dir <path>]
ghsp archive <github-url>... [--dir <path>]

ghsp pr list     [-R owner/repo] [--author <user>] [--json] [--dir <path>]
ghsp pr view     <number> [-R owner/repo] [-c|--comments] [--json] [--dir <path>]
ghsp pr diff     <number> [-R owner/repo] [--force-push] [--dir <path>]

ghsp issue list  [-R owner/repo] [--author <user>] [--json] [--dir <path>]
ghsp issue view  <number> [-R owner/repo] [-c|--comments] [--json] [--dir <path>]
```

---

## 4. Package Layout

```text
ghsp/
├── main.go
├── go.mod
├── docs/
└── internal/
    ├── cli/       # Cobra commands & flag wiring
    ├── gh/        # go-gh/v2 GraphQL + REST client, force-push diff & asset fetcher
    ├── store/     # Flat-file persistence & path resolution (--dir / GHSP_DIR / XDG)
    ├── scan/      # 3 lightweight diff/timeline red-flag checks
    └── render/    # gh-compatible terminal tables, view --comments, and diff output
```
