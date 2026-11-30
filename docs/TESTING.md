# `ghsp` Testing Strategy

**Core rule:** **No mocks** for GitHub API behavior. Integration tests run against live GitHub data using the developer's authenticated `gh` CLI token, writing to `t.TempDir()` via `--dir` / `store` root so tests never pollute the user's real archive.

---

## 1. Real Integration Tests (No Mocks)

Tests in `internal/gh` and end-to-end CLI tests require an authenticated `gh` session (`gh auth token`). If no token is available in CI without auth, fail fast or gate explicitly with a clear message—never substitute fake HTTP responses.

### Primary Test Targets
1. **PR Archive & Replay (`GHSP_TEST_PR_URL`, defaults to `https://github.com/cli/cli/pull/15183`):**
   - Verify `item.json` is written with title, body, author, state, **labels**, `statusCheckRollup` checks, comments, review threads, and timeline events.
   - Verify `pr.diff` and `pr.patch` are non-empty and valid.
   - Verify any embedded images in `bodyHTML` are downloaded into `assets/` (or logged cleanly if unreachable).
   - Verify `ghsp pr list`, `ghsp pr view <n> --comments`, and `ghsp pr diff <n>` succeed **offline** reading solely from the temp archive directory.
2. **Issue Archive & Replay (`GHSP_TEST_ISSUE_URL`, defaults to `https://github.com/cli/cli/issues/15188`):**
   - Verify `item.json` captures title, body, author, state, **labels**, and chronological comments.
   - Verify `ghsp issue list` and `ghsp issue view <n> --comments` render cleanly from the temp archive directory.
3. **Author / Repo Discovery (`--author`):**
   - Query PRs/issues by the target author in the test repo and verify `gh`-style listing and selective archiving work end-to-end.
4. **Custom Storage Path (`--dir` & `GHSP_DIR`):**
   - Verify precedence: `--dir` overrides `GHSP_DIR`, which overrides the XDG default.
5. **Delete (`DeleteItem`, `DeleteRepo`, `DeleteAll`):**
   - Verify individual items, repos, and the full archive root can be deleted cleanly.

---

## 2. Unit Tests (Pure Offline Logic)

Unit tests cover deterministic local logic with real sample fixtures (no network mocks):
- **Chronological Timeline Merger:** Given comments, reviews, inline threads (including `isOutdated`/`isMinimized`), and `HeadRefForcePushedEvent`, verify strict `createdAt` ordering and `[OUTDATED / COLLAPSED]` badge rendering.
- **Red-Flag Scanner (`internal/scan`):**
  - Detects `>300`-char added lines and `>40` consecutive spaces/tabs.
  - Detects BiDi (`U+202E`, etc.) and zero-width (`U+200B`) characters.
  - Triggers suppression alert when `force_push` + `outdated`/`minimized` bot comment coexist.
  - Produces zero false positives on normal code diffs.
- **URL & Target Parser:** Parses `https://github.com/owner/repo/pull/2307`, `https://github.com/owner/repo/issues/2299`, `owner/repo#2307`, and `-R owner/repo --pr 2307 --issue 2299`.

---

## 3. Running Tests

```bash
# Run all unit + real GitHub integration tests (uses active `gh` token)
go test -v ./...
```
