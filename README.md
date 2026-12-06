# ghsp (GitHub Security Peek)

Save GitHub Pull Requests and Issues locally before an account gets banned or deleted, then read them offline in your terminal just like `gh`.

Uses your existing `gh` login. No servers, no databases, no extra tokens.

## Why use ghsp?

When GitHub bans a spam or malicious account, their PRs, issues, and comments are often hidden behind `404 Not Found`. Attackers also hide bad code by force-pushing (which collapses bot warnings), editing comments after replies, or padding lines with hundreds of spaces and tabs so code sits off-screen in the diff viewer.

`ghsp` saves the full PR or issue on your machine so you can read, review, and share it later even after GitHub hides it.

## Requirements

- [GitHub CLI (`gh`)](https://cli.github.com/) logged in (`gh auth login`), or `GH_TOKEN` / `GITHUB_TOKEN` set.
- Go 1.21+ if building from source.

## Install

### 1. Direct Binary Install Script

**macOS and Linux:**
```bash
curl -fsSL https://raw.githubusercontent.com/devxdh/ghsp/main/scripts/install.sh | sh
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/devxdh/ghsp/main/scripts/install.ps1 | iex
```

### 2. Using Go

```bash
go install github.com/devxdh/ghsp@latest
```

### 3. Build from Source (with Make)

```bash
git clone https://github.com/devxdh/ghsp.git
cd ghsp
make install
```

Prebuilt binaries for Linux, macOS, and Windows (`.exe`) are also attached to every GitHub Release.

### Shell Autocomplete

The install scripts (`install.sh` / `install.ps1`) and `make install` try to place `<TAB>` completion files in standard shell directories for Bash, Zsh (including Oh My Zsh and Homebrew), Fish, and PowerShell. Open a new terminal tab to activate.

If you installed via `go install` or want to load completions manually:

```bash
# Bash
source <(ghsp completion bash)

# Zsh
source <(ghsp completion zsh)

# Fish
ghsp completion fish | source
```

`ghsp` uses Cobra's built-in completion and automatically suggests archived repo names (`-R`), author names (`--author`), and PR or issue numbers (`view`, `diff`).

### Uninstall

```bash
rm -f ~/.local/bin/ghsp ~/.local/share/bash-completion/completions/ghsp ~/.config/fish/completions/ghsp.fish ~/.local/share/zsh/site-functions/_ghsp ~/.oh-my-zsh/custom/completions/_ghsp
# or from the repo:
make uninstall
```

## Commands Explained

If you run `ghsp` inside a cloned GitHub repo, it automatically detects that repo. For `view`, `diff`, and `delete`, you can also pass a full GitHub URL directly, or omit `-R` and `ghsp` will find the item if it exists in your local archive.

### 1. Save PRs and Issues (`ghsp archive`)

Downloads the PR or issue, labels, CI check summaries, edit history (`userContentEdits`), all comments (including bot comments and collapsed/outdated review comments), force-push commit diffs, embedded HTTPS images, and generates a shareable `report.md`.

```bash
# Save specific PRs and issues by number
ghsp archive -R owner/repo --pr 123 --issue 456

# Save by pasting full GitHub URLs
ghsp archive https://github.com/owner/repo/pull/123 https://github.com/owner/repo/issues/456

# See all PRs and issues by an author in a repo without saving yet
ghsp archive -R owner/repo --author username --list-only

# Save all PRs and issues by an author in a repo
ghsp archive -R owner/repo --author username

# Save all PRs and issues by an author across an entire GitHub org
ghsp archive --org myorg --author username
```

### 2. Overview and List Saved Items (`ghsp status`, `ghsp pr list`, `ghsp issue list`)

Shows what you have saved locally. Works completely offline.

```bash
# Show archive folder path, counts, and all saved PRs and issues
ghsp status
ghsp list

# List saved PRs or issues for the current repo
ghsp pr list
ghsp issue list

# List for a specific repo or filter by author
ghsp pr list -R owner/repo --author username

# List across every repo you have saved
ghsp pr list --all
ghsp issue list --all

# Output raw JSON
ghsp status --json
ghsp pr list --json
```

### 3. Read Saved Threads (`ghsp pr view`, `ghsp issue view`)

Prints the PR or issue title, labels, description, red flags, and check results. Add `--comments` (or `-c`) to print the full timeline in exact time order, including bot warnings, collapsed/outdated review threads, edit diffs, and force-push events.

```bash
# View description and metadata (by number or URL)
ghsp pr view 123 -R owner/repo
ghsp pr view https://github.com/owner/repo/pull/123
ghsp issue view 456 -R owner/repo

# View full chronological thread with all comments, edits, and force-pushes
ghsp pr view 123 -R owner/repo --comments
ghsp issue view 456 -R owner/repo --comments

# Export shareable Markdown report or raw JSON
ghsp pr view 123 -R owner/repo --md
ghsp pr view 123 -R owner/repo --json
```

### 4. Inspect Code Changes (`ghsp pr diff`)

Prints the saved diff with colorized additions and deletions.

```bash
# View the PR diff
ghsp pr diff 123 -R owner/repo

# View before/after diffs from force-pushes
ghsp pr diff 123 -R owner/repo --force-push

# View a specific commit patch (full or prefix SHA) or all commit patches
ghsp pr diff 123 -R owner/repo --commit a1b2c3d4
ghsp pr diff 123 -R owner/repo --commits
```

### 5. Delete Saved Archives (`ghsp delete`)

Removes saved PRs, issues, repos, or your entire local archive (`ghsp rm` works as an alias).

```bash
# Delete one PR or issue (by flag or URL)
ghsp delete -R owner/repo --pr 123
ghsp delete https://github.com/owner/repo/issues/456

# Delete everything saved for a repo
ghsp delete -R owner/repo

# Delete your entire local archive
ghsp delete --all
```

## Automatic Red-Flag Checks

When you run `ghsp archive`, it runs four simple checks on saved diffs (including overwritten force-push patches) and the timeline, showing any findings at the top of `ghsp pr view`:

1. **Off-screen code:** Added lines longer than 300 characters or padded with more than 40 consecutive spaces or tabs.
2. **Hidden Unicode:** Invisible zero-width or bidirectional override characters.
3. **Buried bot warnings:** A force-push combined with an outdated or collapsed bot comment.
4. **Sensitive config changes:** Modifications to CI, build, or test-runner files (`.github/workflows/*`, `package.json`, lockfiles, `jest.config.*`, `Makefile`, `Dockerfile`, `setup.py`, `pyproject.toml`, `go.mod`).

## Where Files Are Stored

`ghsp` picks the archive folder in this order:

1. `--dir <path>` flag
2. `GHSP_DIR` environment variable
3. `$XDG_DATA_HOME/ghsp`
4. `~/.local/share/ghsp` (Linux/macOS) or `%LocalAppData%\ghsp` (Windows)

Inside that folder, items are grouped by owner, repo, and type:

```text
<root>/
└── <owner>/
    └── <repo>/
        ├── pull/
        │   └── <number>/
        │       ├── item.json   # Full metadata, labels, checks, and timeline
        │       ├── report.md   # Shareable Markdown report (GitHub-browsable)
        │       ├── pr.diff     # Unified diff
        │       ├── pr.patch    # Full patch
        │       ├── commits/    # Individual commit and force-push patches
        │       └── assets/     # Downloaded HTTPS images and attachments
        └── issue/
            └── <number>/
                ├── item.json
                ├── report.md
                └── assets/
```

To store archives inside a shared Git repo (for example, an org security archive repo), clone that repo and pass `--dir .` or set `GHSP_DIR=/path/to/your-archive-repo`.

## Command Reference

| Command | Description |
| :--- | :--- |
| `ghsp archive [url...]` | Archive PRs, issues, or an author's activity locally |
| `ghsp status` | Show archive folder path and all saved PRs/issues (`list` alias) |
| `ghsp pr list` | List archived pull requests (`--author`, `--all`, `--json`) |
| `ghsp pr view <number\|url>` | View archived PR (`-c/--comments`, `--md`, `--json`) |
| `ghsp pr diff <number\|url>` | View archived PR diff (`--force-push`, `--commit`, `--commits`) |
| `ghsp issue list` | List archived issues (`--author`, `--all`, `--json`) |
| `ghsp issue view <number\|url>` | View archived issue (`-c/--comments`, `--md`, `--json`) |
| `ghsp delete [url...]` | Delete saved PRs, issues, repos, or `--all` (`rm` alias) |
| `ghsp completion <shell>` | Generate shell completion (`bash`, `zsh`, `fish`, `powershell`) |

Global flags on all commands: `-R, --repo <owner/repo>`, `--dir <path>`.

## Docs

- [Command Guide](docs/COMMANDS_GUIDE.md)
