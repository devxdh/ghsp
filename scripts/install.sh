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

echo "Installed ghsp to ${INSTALL_DIR}/ghsp"
case ":$PATH:" in
	*":${INSTALL_DIR}:"*) ;;
	*) echo "Add ${INSTALL_DIR} to your PATH: export PATH=\"${INSTALL_DIR}:\$PATH\"" ;;
esac
echo "Enable autocomplete (example for bash): source <(ghsp completion bash)"
