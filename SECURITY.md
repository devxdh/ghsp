# Security Policy

## Supported Versions

Security fixes are provided for the latest release of `ghsp`. Users are encouraged to stay on the most recent `v0.1.x` release (`v0.1.3` or newer).

| Version | Supported |
| --- | --- |
| `0.1.x` (latest release) | Yes |
| `< 0.1.3` (older releases) | No — please upgrade |

---

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub issues, discussions, or pull requests.**

Instead, report vulnerabilities privately via GitHub's **Private Vulnerability Reporting** feature:

- **Report here:** <https://github.com/devxdh/ghsp/security/advisories/new>

When submitting a report, please include as much of the following as possible:

- The `ghsp` version (or commit SHA) and your OS / architecture
- A clear description of the vulnerability and its potential impact
- Step-by-step reproduction instructions, sample input, or a proof-of-concept

### What to Expect

- **Acknowledgment:** We aim to acknowledge receipt of your report within **72 hours**.
- **Assessment & Fix:** We will investigate, validate the issue, and work with you on a fix and coordinated disclosure timeline.
- **Credit:** With your permission, we will credit you in the security advisory and release notes once a fix is published.

---

## Security Model & Scope

Because `ghsp` archives untrusted GitHub pull requests, issues, diffs, and attachments using your local `gh` credentials, the following boundaries are security-critical and in scope for vulnerability reports:

1. **No Execution of Untrusted Code:** `ghsp` must never run `git clone`, `git checkout`, or repository hooks on archived PRs; changes are stored strictly as inert `.diff` / `.patch` text files.
2. **Credential & Token Protection:** `ghsp` reads authentication only via `go-gh/v2` (`gh` CLI session or `GH_TOKEN` / `GITHUB_TOKEN`) and must never log, print, or write tokens into archived artifacts (`item.json`, `report.md`, or patches).
3. **SSRF & Redirect Safety:** Embedded asset downloads enforce `https://` only, block private/loopback/link-local/multicast IPs, connect to the validated IP to prevent DNS rebinding, and strip `Authorization` headers on cross-origin redirects.
4. **Path Traversal Safety:** Repository slugs (`owner/repo`), `--commit` SHA filters, and relative paths written to the local archive are validated to prevent directory traversal.
5. **Terminal Escape Injection Safety:** Untrusted GitHub fields (titles, authors, labels, bodies, diff hunks, commit messages, and diffs) are sanitized via `render.SanitizeTerminal` before terminal output.

### Out of Scope

- Evasion or false negatives in `ghsp`'s deterministic red-flag checks (`internal/scan`) — these are simple, deterministic indicators rather than a full SAST or malware sandbox. Suggestions for new checks can be opened as regular GitHub issues.
- Vulnerabilities in GitHub's own APIs, the `gh` CLI itself, or local OS/terminal bugs unrelated to `ghsp`.
