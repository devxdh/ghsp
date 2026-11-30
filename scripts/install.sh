#!/bin/sh
set -eu

REPO="${GHSP_REPO:-devxdh/ghsp}"
INSTALL_DIR="${GHSP_INSTALL_DIR:-}"

need_cmd() {
	if ! command -v "$1" >/dev/null 2>&1; then
		echo "Error: required command '$1' not found." >&2
		exit 1
	fi
}

need_cmd curl
need_cmd uname

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "$OS" in
	linux) OS="linux" ;;
	darwin) OS="darwin" ;;
	*)
		echo "Unsupported OS: $OS (download Windows binaries from GitHub Releases)" >&2
		exit 1
		;;
esac

case "$ARCH" in
	x86_64|amd64) ARCH="amd64" ;;
	arm64|aarch64) ARCH="arm64" ;;
	*)
		echo "Unsupported architecture: $ARCH" >&2
		exit 1
		;;
esac

if [ -z "$INSTALL_DIR" ]; then
	if [ -w /usr/local/bin ]; then
		INSTALL_DIR="/usr/local/bin"
	else
		INSTALL_DIR="$HOME/.local/bin"
		mkdir -p "$INSTALL_DIR"
	fi
fi

ASSET="ghsp-${OS}-${ARCH}"
BASE_URL="https://github.com/${REPO}/releases/latest/download"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "Downloading ${ASSET} from ${REPO}..."
curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP_DIR}/ghsp"
curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP_DIR}/checksums.txt"

if command -v sha256sum >/dev/null 2>&1; then
	EXPECTED="$(grep " ${ASSET}\$" "${TMP_DIR}/checksums.txt" | awk '{print $1}')"
	ACTUAL="$(sha256sum "${TMP_DIR}/ghsp" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
	EXPECTED="$(grep " ${ASSET}\$" "${TMP_DIR}/checksums.txt" | awk '{print $1}')"
	ACTUAL="$(shasum -a 256 "${TMP_DIR}/ghsp" | awk '{print $1}')"
else
	EXPECTED=""
	ACTUAL=""
fi

if [ -n "$EXPECTED" ] && [ "$EXPECTED" != "$ACTUAL" ]; then
	echo "Checksum verification failed for ${ASSET}" >&2
	exit 1
fi

chmod +x "${TMP_DIR}/ghsp"
mv "${TMP_DIR}/ghsp" "${INSTALL_DIR}/ghsp"

# Best-effort auto-install of shell completions into standard directories (Linux & macOS)
XDG_DATA="${XDG_DATA_HOME:-$HOME/.local/share}"
XDG_CONF="${XDG_CONFIG_HOME:-$HOME/.config}"

if mkdir -p "${XDG_DATA}/bash-completion/completions" 2>/dev/null; then
	"${INSTALL_DIR}/ghsp" completion bash > "${XDG_DATA}/bash-completion/completions/ghsp" 2>/dev/null || true
fi
if [ -d /opt/homebrew/etc/bash_completion.d ] && [ -w /opt/homebrew/etc/bash_completion.d ]; then
	"${INSTALL_DIR}/ghsp" completion bash > /opt/homebrew/etc/bash_completion.d/ghsp 2>/dev/null || true
fi

if mkdir -p "${XDG_CONF}/fish/completions" 2>/dev/null; then
	"${INSTALL_DIR}/ghsp" completion fish > "${XDG_CONF}/fish/completions/ghsp.fish" 2>/dev/null || true
fi

if mkdir -p "${XDG_DATA}/zsh/site-functions" 2>/dev/null; then
	"${INSTALL_DIR}/ghsp" completion zsh > "${XDG_DATA}/zsh/site-functions/_ghsp" 2>/dev/null || true
fi
if [ -d "$HOME/.oh-my-zsh" ] && mkdir -p "${ZSH_CUSTOM:-$HOME/.oh-my-zsh/custom}/completions" 2>/dev/null; then
	"${INSTALL_DIR}/ghsp" completion zsh > "${ZSH_CUSTOM:-$HOME/.oh-my-zsh/custom}/completions/_ghsp" 2>/dev/null || true
fi
for zdir in /opt/homebrew/share/zsh/site-functions /usr/local/share/zsh/site-functions /home/linuxbrew/.linuxbrew/share/zsh/site-functions; do
	if [ -d "$zdir" ] && [ -w "$zdir" ]; then
		"${INSTALL_DIR}/ghsp" completion zsh > "${zdir}/_ghsp" 2>/dev/null || true
	fi
done
rm -f "$HOME"/.zcompdump* 2>/dev/null || true

echo "Installed ghsp to ${INSTALL_DIR}/ghsp (with bash/fish/zsh completions)"
case ":$PATH:" in
	*":${INSTALL_DIR}:"*) ;;
	*) echo "Add ${INSTALL_DIR} to your PATH: export PATH=\"${INSTALL_DIR}:\$PATH\"" ;;
esac
