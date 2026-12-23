#!/bin/sh
# Install the headless Fabrik remote server (fabrik-server) from GitHub releases.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/ur-wesley/fabrik/main/install/fabrik-server.sh | sh
#
# Environment:
#   FABRIK_SERVER_VERSION        Release tag to install (e.g. v3.0.0). Default: latest release.
#   FABRIK_SERVER_INSTALL_DIR    Install directory. Default: $HOME/.local/bin
#   FABRIK_SERVER_SKIP_CHECKSUM  Set to 1 to skip SHA-256 verification (not recommended).
#   FABRIK_SERVER_INSTALL_T3     Set to 1 to install T3 Code via "fabrik-server t3 install" if missing.
set -eu

REPO="ur-wesley/fabrik"

fail() {
	echo "fabrik-server install: $*" >&2
	exit 1
}

# fetch URL DEST: download with curl, falling back to wget.
fetch() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL -o "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$2" "$1"
	else
		fail "neither curl nor wget is installed"
	fi
}

# sha256_of FILE: print the lowercase hex SHA-256 of FILE.
sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{print $1}'
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | awk '{print $1}'
	else
		fail "neither sha256sum nor shasum is installed"
	fi
}

# verify_checksum FILE SUMS ASSET: check FILE's SHA-256 against the line for ASSET in SUMS
# (sha256sum format: "<hash>  <filename>"). Aborts on a missing line or a mismatch.
# Asset names may carry the binary-mode "*" prefix that sha256sum -b writes.
verify_checksum() {
	file="$1"
	sums="$2"
	asset="$3"
	expected="$(awk -v a="$asset" '{ n = $2; sub(/^\*/, "", n); if (n == a) { print $1; exit } }' "$sums")"
	if [ -z "$expected" ]; then
		fail "no checksum entry for ${asset} in checksums.txt; refusing to install"
	fi
	case "$expected" in
		*[!0-9a-fA-F]*) fail "malformed checksum for ${asset} in checksums.txt" ;;
	esac
	if [ "${#expected}" -ne 64 ]; then
		fail "malformed checksum for ${asset} in checksums.txt"
	fi
	actual="$(sha256_of "$file")"
	if [ "$actual" != "$expected" ]; then
		fail "checksum mismatch for ${asset} (expected ${expected}, got ${actual}); refusing to install"
	fi
	echo "Checksum verified for ${asset}"
}

# find_t3: return 0 when a t3 executable is already installed in a standard location.
find_t3() {
	if command -v t3 >/dev/null 2>&1; then
		return 0
	fi
	for candidate in \
		"${HOME}/.t3/bin/t3" \
		"${HOME}/.fabrik/tools/t3/bin/t3" \
		"/opt/fabrik/tools/bin/t3"; do
		if [ -x "${candidate}" ]; then
			return 0
		fi
	done
	return 1
}

main() {
	case "$(uname -s)" in
		Linux) os="linux" ;;
		Darwin) os="darwin" ;;
		*) fail "unsupported OS: $(uname -s) (supported: Linux, Darwin)" ;;
	esac

	case "$(uname -m)" in
		x86_64 | amd64) arch="amd64" ;;
		aarch64 | arm64) arch="arm64" ;;
		*) fail "unsupported architecture: $(uname -m) (supported: x86_64, aarch64)" ;;
	esac

	INSTALL_DIR="${FABRIK_SERVER_INSTALL_DIR:-$HOME/.local/bin}"
	asset="fabrik-server-${os}-${arch}"
	if [ -n "${FABRIK_SERVER_VERSION:-}" ]; then
		base="https://github.com/${REPO}/releases/download/${FABRIK_SERVER_VERSION}"
	else
		base="https://github.com/${REPO}/releases/latest/download"
	fi

	tmp_dir="$(mktemp -d)"
	trap 'rm -rf "$tmp_dir"' EXIT INT TERM
	tmp_file="${tmp_dir}/${asset}"
	sums_file="${tmp_dir}/checksums.txt"

	echo "Downloading ${base}/${asset}"
	fetch "${base}/${asset}" "$tmp_file" || fail "download failed: ${base}/${asset}"

	if [ "${FABRIK_SERVER_SKIP_CHECKSUM:-0}" = "1" ]; then
		echo "Warning: FABRIK_SERVER_SKIP_CHECKSUM=1 set; skipping SHA-256 verification." >&2
	else
		fetch "${base}/checksums.txt" "$sums_file" || fail "download failed: ${base}/checksums.txt"
		verify_checksum "$tmp_file" "$sums_file" "$asset"
	fi

	chmod +x "$tmp_file"
	mkdir -p "$INSTALL_DIR"
	# Stage the binary inside the install directory, then rename it over the target:
	# the rename is atomic, stays on one filesystem, and works while the old binary
	# is still running (downloading into /tmp fails with ETXTBSY when /tmp and the
	# install directory are different filesystems and fabrik-server is up).
	staged="${INSTALL_DIR}/.fabrik-server.tmp.$$"
	cp -f "$tmp_file" "$staged" || {
		rm -f "$staged"
		fail "could not stage ${staged}"
	}
	if ! chmod 0755 "$staged" || ! mv -f "$staged" "${INSTALL_DIR}/fabrik-server"; then
		rm -f "$staged"
		fail "could not replace ${INSTALL_DIR}/fabrik-server"
	fi

	echo "Installed ${INSTALL_DIR}/fabrik-server"
	"${INSTALL_DIR}/fabrik-server" version || true

	if ! find_t3 && [ "${FABRIK_SERVER_INSTALL_T3:-0}" = "1" ]; then
		"${INSTALL_DIR}/fabrik-server" t3 install || echo "Warning: T3 Code install failed; retry later with: fabrik-server t3 install" >&2
	fi

	case ":${PATH}:" in
		*":${INSTALL_DIR}:"*) ;;
		*) echo "Warning: ${INSTALL_DIR} is not on your PATH. Add it, e.g.: export PATH=\"${INSTALL_DIR}:\$PATH\"" ;;
	esac

	cat <<NEXT

Next steps:
  1. Start the server (saves the address plus a random free port):
       fabrik-server start --addr auto
     or pin a specific address, e.g. your Tailscale IP:
       fabrik-server start --addr <ip>
  2. Run it as a background service:         fabrik-server service install
  3. Pair a client device:                    fabrik-server pair
NEXT
	if ! find_t3; then
		cat <<NEXT_T3
  4. Install T3 Code and check your setup:
       fabrik-server t3 install
       fabrik-server doctor
NEXT_T3
	fi
}

# FABRIK_SERVER_SOURCE_ONLY=1 lets tests source the functions without running the installer.
if [ "${FABRIK_SERVER_SOURCE_ONLY:-0}" != "1" ]; then
	main "$@"
fi
