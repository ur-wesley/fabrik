#!/bin/sh
# Entrypoint for the Fabrik sandbox container.
#
# Prepares the persistent home/workspace volumes, seeds provider CLIs into the
# user's PATH, waits for the Tailscale sidecar to come up (when requested), then
# execs fabrik-server with container-safe networking flags.
set -eu

HOME_DIR="${HOME:-/home/fabrik}"
PROVIDERS_BIN="${PROVIDERS_BIN:-/opt/fabrik/providers/bin}"
LOCAL_BIN="${HOME_DIR}/.local/bin"

# Directories that may live on persistent volumes. mkdir -p is best-effort: a
# volume created by an older image may be owned by another uid.
ensure_dirs() {
	data_dir="${FABRIK_DATA_DIR:-${HOME_DIR}/.config/io.w4y.fabrik}"
	for dir in \
		/workspace \
		"${LOCAL_BIN}" \
		"${data_dir}" \
		"${HOME_DIR}/.config" \
		"${HOME_DIR}/.local/share" \
		"${HOME_DIR}/.local/state" \
		"${HOME_DIR}/.cache" \
		"${HOME_DIR}/.claude" \
		"${HOME_DIR}/.opencode" \
		"${HOME_DIR}/.config/opencode" \
		"${HOME_DIR}/.local/share/opencode" \
		"${HOME_DIR}/.local/state/opencode" \
		"${HOME_DIR}/.cursor" \
		"${HOME_DIR}/.config/cursor" \
		"${HOME_DIR}/.local/share/cursor-agent" \
		"${HOME_DIR}/.antigravity" \
		"${HOME_DIR}/.gemini" \
		"${HOME_DIR}/.config/gh" \
		"${HOME_DIR}/.npm" \
		"${HOME_DIR}/.bun"; do
		mkdir -p "${dir}" 2>/dev/null || true
	done
	if [ ! -d "${HOME_DIR}/.ssh" ]; then
		mkdir -p "${HOME_DIR}/.ssh" 2>/dev/null || true
		chmod 0700 "${HOME_DIR}/.ssh" 2>/dev/null || true
	fi
}

# Fail fast if persistent volumes or bind mounts are owned by root instead of uid 1000.
ensure_writable() {
	uid="$(id -u)"
	gid="$(id -g)"
	data_dir="${FABRIK_DATA_DIR:-${HOME_DIR}/.config/io.w4y.fabrik}"
	for dir in "${HOME_DIR}" "${data_dir}"; do
		if [ ! -d "${dir}" ] || [ ! -w "${dir}" ]; then
			echo "sandbox: error: ${dir} is not writable by uid=${uid} gid=${gid} (fabrik)" >&2
			echo "sandbox: fix volume or host bind-mount ownership: chown -R 1000:1000 <host-path>" >&2
			exit 1
		fi
	done
}

# Seed provider binaries as symlinks only when missing, so startup is instant, the
# persistent volume never duplicates the image's ~1 GB of binaries, and a binary the
# user upgraded inside the volume is never overwritten by the image copy. Symlinks
# also keep realpath intact for wrappers like cursor-agent.
seed_providers() {
	[ -d "${PROVIDERS_BIN}" ] || return 0
	for bin in claude opencode cursor-agent agy; do
		src="${PROVIDERS_BIN}/${bin}"
		dst="${LOCAL_BIN}/${bin}"
		[ -x "${src}" ] || continue
		if [ ! -e "${dst}" ] && [ ! -L "${dst}" ]; then
			ln -s "${src}" "${dst}" 2>/dev/null || true
		elif [ -f "${dst}" ] && [ ! -L "${dst}" ] && [ "${bin}" = "cursor-agent" ]; then
			# Self-heal a volume seeded by an older image that copied only the
			# cursor-agent wrapper without its node/index.js companions.
			if ! "${dst}" --version >/dev/null 2>&1; then
				ln -sf "${src}" "${dst}" 2>/dev/null || true
			fi
		fi
	done
}

# True when an IPv4 address in 100.64.0.0/10 (Tailscale's CGNAT range) is
# present. The tailscale binary lives in the sidecar, so inspect the shared
# network namespace instead of running `tailscale ip`.
tailscale_ipv4_present() {
	if command -v ip >/dev/null 2>&1; then
		ip -4 addr show 2>/dev/null | awk '
			$1 == "inet" {
				split($2, a, "/")
				n = split(a[1], o, ".")
				if (n == 4 && o[1] == 100 && o[2] >= 64 && o[2] <= 127) found = 1
			}
			END { exit(found ? 0 : 1) }'
		return $?
	fi
	if [ -r /proc/net/fib_trie ]; then
		grep -Eq '100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.' /proc/net/fib_trie
		return $?
	fi
	return 1
}

wait_for_tailscale() {
	[ "${FABRIK_WAIT_TAILSCALE:-0}" = "1" ] || return 0
	waited=0
	while [ "${waited}" -lt 30 ]; do
		if tailscale_ipv4_present; then
			echo "sandbox: Tailscale address is up after ${waited}s"
			return 0
		fi
		sleep 1
		waited=$((waited + 1))
	done
	echo "sandbox: warning: no Tailscale 100.64.0.0/10 address after 30s; starting fabrik-server anyway" >&2
	return 0
}

ensure_dirs
ensure_writable
seed_providers
wait_for_tailscale

addr="${FABRIK_SERVER_ADDR:-auto}"
advertise="${FABRIK_SERVER_ADVERTISE_ADDR:-}"

if [ -n "${advertise}" ]; then
	exec fabrik-server start --addr "${addr}" --advertise-addr "${advertise}" --default-root /workspace "$@"
fi
exec fabrik-server start --addr "${addr}" --default-root /workspace "$@"
