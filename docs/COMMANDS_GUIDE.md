# ghsp Command Testing Guide

A quick, copy-pasteable guide to test every `ghsp` command and flag.

## 1. Archive PRs and Issues

```bash
# Archive by PR and issue numbers
ghsp archive -R cli/cli --pr 15183 --issue 15188

# Archive by GitHub URLs
ghsp archive https://github.com/cli/cli/pull/15183 https://github.com/cli/cli/issues/15188
```

## 2. Search and Archive by Author or Org

```bash
# Preview all PRs and issues by an author in a repo (no download)
ghsp archive -R cli/cli --author aloneangel45 --list-only

# Preview across an entire organization
ghsp archive --org cli --author aloneangel45 --list-only

# Archive all PRs and issues by an author in a repo
ghsp archive -R cli/cli --author aloneangel45
```

## 3. Overview and List Archived Items (Offline)

```bash
# Show archive folder path and everything saved locally
ghsp status
ghsp list

# List for a specific repo
ghsp pr list -R cli/cli
ghsp issue list -R cli/cli

# Filter by author
ghsp pr list -R cli/cli --author aloneangel45

# List across all archived repos
ghsp pr list --all
ghsp issue list --all

# Output JSON
ghsp pr list -R cli/cli --json
ghsp issue list -R cli/cli --json
```

## 4. View PRs, Issues, and Full Threads (Offline)

```bash
# View description, labels, CI checks, and red flags
ghsp pr view 15183 -R cli/cli
ghsp issue view 15188 -R cli/cli

# View full chronological thread (comments, bot warnings, reviews, force-pushes)
ghsp pr view 15183 -R cli/cli --comments
ghsp issue view 15188 -R cli/cli -c

# Output JSON or shareable Markdown report
ghsp pr view 15183 -R cli/cli --json
ghsp pr view 15183 -R cli/cli --md
ghsp issue view 15188 -R cli/cli --json
ghsp issue view 15188 -R cli/cli --md
```

## 5. View Diffs and Force-Push Diffs (Offline)

```bash
# Unified PR diff
ghsp pr diff 15183 -R cli/cli

# Before/after diffs from force-pushes
ghsp pr diff 15183 -R cli/cli --force-push

# Specific commit patch (full or short SHA) or all commit patches
ghsp pr diff 15183 -R cli/cli --commit d9f06d31
ghsp pr diff 15183 -R cli/cli --commits
```

## 6. Auto-Detect Current Repo

```bash
cd /path/to/any/cloned-repo
ghsp pr list
ghsp pr list --all
```

## 7. Custom Storage Directory (`--dir` and `GHSP_DIR`)

```bash
ghsp archive --dir /tmp/ghsp-case -R cli/cli --pr 15183
ghsp pr view 15183 --dir /tmp/ghsp-case -R cli/cli --comments
GHSP_DIR=/tmp/ghsp-case ghsp pr list -R cli/cli
```

## 8. Delete Archives (`delete` / `rm`)

```bash
# Delete a single PR or issue
ghsp delete -R cli/cli --pr 15183
ghsp rm -R cli/cli --issue 15188

# Delete all archives for a repo
ghsp delete -R cli/cli

# Delete everything in a custom archive folder
ghsp delete --dir /tmp/ghsp-case --all
```

## 9. Autocomplete (`<TAB>`)

```bash
ghsp <TAB>
ghsp pr view <TAB>
ghsp pr list -R <TAB>
ghsp pr list --author <TAB>
```
