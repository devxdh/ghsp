# ghsp (GitHub Security Peek)

Save GitHub Pull Requests and Issues locally before an account gets banned or deleted, then read them offline in your terminal just like `gh`.

Uses your existing `gh` login. No servers, no databases, no extra tokens.

## Why use ghsp?

When GitHub bans a spam or malicious account, their PRs, issues, and comments disappear (`404 Not Found`). Attackers also hide bad code by force-pushing (which collapses bot warnings) or padding lines with hundreds of spaces and tabs so code sits off-screen in the diff viewer.

`ghsp` saves the full PR or issue on your machine so you can read, review, and share it later even after GitHub removes it.

## Requirements

- [GitHub CLI (`gh`)](https://cli.github.com/) logged in (`gh auth login`), or `GH_TOKEN` / `GITHUB_TOKEN` set.
- Go 1.21+ to build from source.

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

The install script (`install.sh`) and `make install` automatically install completion files for Bash, Fish, and Zsh into standard XDG directories (open a new shell or tab to activate).

If you installed via `go install` or want to load completions manually in the current shell:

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
rm -f ~/.local/bin/ghsp ~/.local/share/bash-completion/completions/ghsp ~/.config/fish/completions/ghsp.fish ~/.local/share/zsh/site-functions/_ghsp
# or from the repo:
make uninstall
```

## Commands Explained

If you run `ghsp` inside a cloned GitHub repo, it automatically knows which repo you mean. Otherwise, pass `-R owner/repo` or paste a GitHub URL.

### 1. Save PRs and Issues (`ghsp archive`)

Downloads the PR or issue, labels, CI check results, all comments (including bot comments and collapsed/outdated review comments), force-push commit diffs, and embedded images.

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

### 2. List Saved PRs and Issues (`ghsp pr list`, `ghsp issue list`)

Shows a table of what you have saved locally. Works completely offline.

```bash
# List saved PRs or issues for the current repo
ghsp pr list
ghsp issue list

# List for a specific repo or filter by author
ghsp pr list -R owner/repo --author username

# List across every repo you have saved
ghsp pr list --all
ghsp issue list --all

# Output raw JSON
ghsp pr list --json
```

### 3. Read Saved Threads (`ghsp pr view`, `ghsp issue view`)

Prints the PR or issue title, labels, description, and check results. Add `--comments` (or `-c`) to print the full timeline in exact time order, including bot warnings, collapsed/outdated review threads, and force-push events.

```bash
# View description and metadata
ghsp pr view 123 -R owner/repo
ghsp issue view 456 -R owner/repo

# View full chronological thread with all comments and force-pushes
ghsp pr view 123 -R owner/repo --comments
ghsp issue view 456 -R owner/repo --comments

# Output raw JSON
ghsp pr view 123 -R owner/repo --json
```

### 4. Inspect Code Changes (`ghsp pr diff`)

Prints the saved diff with colorized additions and deletions. Use `--force-push` to see what changed between force-pushes.

```bash
# View the PR diff
ghsp pr diff 123 -R owner/repo

# View before/after diffs from force-pushes
ghsp pr diff 123 -R owner/repo --force-push
```

### 5. Delete Saved Archives (`ghsp delete`)

Removes saved PRs, issues, repos, or your entire local archive. (`ghsp rm` works as an alias.)

```bash
# Delete one PR or issue
ghsp delete -R owner/repo --pr 123
ghsp delete -R owner/repo --issue 456

# Delete everything saved for a repo
ghsp delete -R owner/repo

# Delete your entire local archive
ghsp delete --all
```

## Automatic Red-Flag Warnings

When you run `ghsp archive`, it checks for three common tricks and shows a warning at the top of `ghsp pr view`:

1. **Off-screen code:** Added lines longer than 300 characters or padded with more than 40 spaces/tabs in a row.
2. **Hidden Unicode:** Invisible zero-width or bidirectional override characters.
3. **Buried bot warnings:** A force-push combined with an outdated or collapsed bot comment.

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
        │       ├── pr.diff     # Unified diff
        │       ├── pr.patch    # Full patch
        │       ├── commits/    # Individual commit and force-push patches
        │       └── assets/     # Downloaded images and attachments
        └── issue/
            └── <number>/
                ├── item.json
                └── assets/
```

To store archives inside a shared Git repo (for example, an org security archive repo), clone that repo and pass `--dir .` or set `GHSP_DIR=/path/to/your-archive-repo`.

## Docs

- [Architecture](docs/ARCHITECTURE.md)
- [Development Plan](docs/DEVELOPMENT_PLAN.md)
- [Testing](docs/TESTING.md)
