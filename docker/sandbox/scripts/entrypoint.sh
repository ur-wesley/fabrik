#!/bin/sh
# Entrypoint for the Fabrik sandbox container.
#
# Prepares the persistent home/workspace volumes, seeds provider CLIs into the
# user's PATH, waits for the Tailscale sidecar to come up (when requested), then
# execs fabrik-server with container-safe networking flags.
set -eu

HOME_DIR="${HOME:-/home/fabrik}"
PROVIDERS_ROOT="${PROVIDERS_ROOT:-/opt/fabrik/providers}"
PROVIDERS_BIN="${PROVIDERS_BIN:-${PROVIDERS_ROOT}/bin}"
LOCAL_BIN="${HOME_DIR}/.local/bin"
DATA_HOME="${XDG_DATA_HOME:-${HOME_DIR}/.local/share}"

# Nested Docker endpoint. compose.yml no longer forwards the host shell's
# DOCKER_HOST (a rootless VPS would leak unix:///run/user/...): .env provides it
# through env_file, and FABRIK_DOCKER_HOST is the documented fallback spelling.
if [ -z "${DOCKER_HOST:-}" ] && [ -n "${FABRIK_DOCKER_HOST:-}" ]; then
	export DOCKER_HOST="${FABRIK_DOCKER_HOST}"
fi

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
		"${DATA_HOME}/claude/versions" \
		"${HOME_DIR}/.local/state" \
		"${HOME_DIR}/.local/state/rex" \
		"${HOME_DIR}/.config/rex" \
		"${HOME_DIR}/.cache" \
		"${HOME_DIR}/.claude" \
		"${HOME_DIR}/.opencode" \
		"${HOME_DIR}/.opencode/bin" \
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
		"${HOME_DIR}/.bun" \
		"${HOME_DIR}/.t3"; do
		mkdir -p "${dir}" 2>/dev/null || true
	done
	if [ ! -d "${HOME_DIR}/.ssh" ]; then
		mkdir -p "${HOME_DIR}/.ssh" 2>/dev/null || true
		chmod 0700 "${HOME_DIR}/.ssh" 2>/dev/null || true
	fi
	# compose.persist.yml can hand us an empty host directory, which would leave
	# every terminal without a shell environment: seed the skeleton files once
	# (never clobbering an existing one).
	for file in .bashrc .profile; do
		if [ ! -e "${HOME_DIR}/${file}" ] && [ -f "/etc/skel/${file}" ]; then
			cp -f "/etc/skel/${file}" "${HOME_DIR}/${file}" 2>/dev/null || true
		fi
	done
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

# True when PATH is a symlink into the image provider tree. Those links belong to
# the image: providers seeded them, so the sandbox may repair or drop them, and
# they are never mistaken for a user install.
is_sandbox_link() {
	[ -L "$1" ] || return 1
	raw="$(readlink "$1" 2>/dev/null || true)"
	case "${raw}" in
		"${PROVIDERS_ROOT}"/* | /opt/fabrik/providers/*) return 0 ;;
	esac
	resolved="$(readlink -f "$1" 2>/dev/null || true)"
	case "${resolved}" in
		"${PROVIDERS_ROOT}"/* | /opt/fabrik/providers/*) return 0 ;;
	esac
	return 1
}

# True when the user already owns a working provider binary for BIN: an upgrade
# installed inside the persistent volume must win over the image copy. Native
# installs are symlinks (`claude` into ~/.local/share/claude/versions/<ver>,
# `cursor-agent` into ~/.local/share/cursor-agent/...), so only links into the
# image provider tree are rejected here.
user_owns_bin() {
	for dir in \
		"${HOME_DIR}/.opencode/bin" \
		"${HOME_DIR}/.cursor/bin" \
		"${HOME_DIR}/.antigravity/bin" \
		"${HOME_DIR}/.bun/bin" \
		"${LOCAL_BIN}"; do
		candidate="${dir}/$1"
		if [ -e "${candidate}" ] && [ -x "${candidate}" ] && ! is_sandbox_link "${candidate}"; then
			return 0
		fi
	done
	return 1
}

# Install one file without ever leaving a half-written executable behind: the
# server may start a provider mid-copy.
copy_atomic() {
	cp -Lf "$1" "${2}.tmp.$$" && chmod 0755 "${2}.tmp.$$" && mv -f "${2}.tmp.$$" "$2"
}

# Claude's updater keeps versioned binaries in ~/.local/share/claude/versions/<ver>
# and repoints ~/.local/bin/claude at the newest one, so `claude update` only works
# inside the volume with that layout in place. Seed the image version when it is
# missing, then link the highest version present: both a user update (2.1.341 over
# 2.1.336) and an image update (2.1.350 over 2.1.330) win over what they replace.
seed_claude() {
	dst="${LOCAL_BIN}/claude"
	versions="${DATA_HOME}/claude/versions"
	if user_owns_bin claude; then
		return 0
	fi
	mkdir -p "${versions}" 2>/dev/null || true
	img_ver="$(awk 'NR==1 {print $1}' "${PROVIDERS_ROOT}/claude.version" 2>/dev/null || true)"
	if [ -z "${img_ver}" ] && [ -x "${PROVIDERS_BIN}/claude" ]; then
		img_ver="$("${PROVIDERS_BIN}/claude" --version 2>/dev/null | awk 'NR==1 {print $1}' || true)"
	fi
	img_ver="${img_ver:-0.0.0-image}"
	if [ -x "${PROVIDERS_BIN}/claude" ] && [ ! -e "${versions}/${img_ver}" ]; then
		copy_atomic "${PROVIDERS_BIN}/claude" "${versions}/${img_ver}" || true
	fi
	best=""
	for candidate in "${versions}"/*; do
		[ -f "${candidate}" ] || continue
		[ -x "${candidate}" ] || continue
		best="$(printf '%s\n%s\n' "${best}" "$(basename "${candidate}")" | sort -V | tail -n 1)"
	done
	[ -n "${best}" ] || best="${img_ver}"
	if [ -x "${versions}/${best}" ]; then
		ln -sfn "${versions}/${best}" "${dst}" 2>/dev/null || true
	fi
	return 0
}

# OpenCode's `opencode update` probes its own install location and refuses to
# self-update a binary it did not install. ~/.local/bin/opencode must therefore
# never be a link into the image on a fresh volume: seed a real file under
# ~/.opencode/bin (first on PATH) and drop a stale image link that would shadow it.
seed_opencode() {
	dst="${LOCAL_BIN}/opencode"
	if is_sandbox_link "${dst}"; then
		rm -f "${dst}" 2>/dev/null || true
	fi
	if ! user_owns_bin opencode && [ -x "${PROVIDERS_BIN}/opencode" ]; then
		mkdir -p "${HOME_DIR}/.opencode/bin" 2>/dev/null || true
		copy_atomic "${PROVIDERS_BIN}/opencode" "${HOME_DIR}/.opencode/bin/opencode" || true
	fi
}

# `agy update` writes next to the binary it runs, so the seeded copy must live in
# the volume (~/.local/bin) rather than be a symlink into the read-only image.
seed_agy() {
	dst="${LOCAL_BIN}/agy"
	if user_owns_bin agy; then
		if is_sandbox_link "${dst}"; then
			rm -f "${dst}" 2>/dev/null || true
		fi
		return 0
	fi
	if [ -x "${PROVIDERS_BIN}/agy" ]; then
		if is_sandbox_link "${dst}"; then
			rm -f "${dst}" 2>/dev/null || true
		fi
		copy_atomic "${PROVIDERS_BIN}/agy" "${dst}" || true
	fi
	return 0
}

# cursor-agent is a wrapper that runs "$SCRIPT_DIR/node" "$SCRIPT_DIR/index.js", so
# it stays a symlink into the image package (data, not a copy) unless the user
# installed one in the volume.
seed_cursor() {
	dst="${LOCAL_BIN}/cursor-agent"
	src="${PROVIDERS_BIN}/cursor-agent"
	[ -x "${src}" ] || return 0
	# A copy seeded by an older image (the wrapper without its node/index.js
	# companions) cannot run: repoint it at the image package.
	if [ -f "${dst}" ] && [ ! -L "${dst}" ] && ! "${dst}" --version >/dev/null 2>&1; then
		ln -sf "${src}" "${dst}" 2>/dev/null || true
		return 0
	fi
	if user_owns_bin cursor-agent; then
		# The volume copy wins; an image link at the same path would shadow it.
		if is_sandbox_link "${dst}"; then
			rm -f "${dst}" 2>/dev/null || true
		fi
		return 0
	fi
	# A dangling link (image rebuilt elsewhere) needs repair, a missing one seeding.
	if [ -L "${dst}" ] && [ ! -e "${dst}" ]; then
		ln -sf "${src}" "${dst}" 2>/dev/null || true
	elif [ ! -e "${dst}" ] && [ ! -L "${dst}" ]; then
		ln -s "${src}" "${dst}" 2>/dev/null || true
	fi
	return 0
}

# Seed the image's provider CLIs into the persistent home so the native updaters
# (`claude update`, `opencode update`, `agy update`) can run and persist there.
seed_providers() {
	[ -d "${PROVIDERS_BIN}" ] || return 0
	seed_claude
	seed_opencode
	seed_agy
	seed_cursor
	return 0
}

# Seed the t3 CLI as a symlink only when missing, so a user-run `t3 update`
# inside the persistent volume is never overwritten by the image copy.
seed_tools() {
	tools_bin="/opt/fabrik/tools/bin"
	src="${tools_bin}/t3"
	dst="${LOCAL_BIN}/t3"
	[ -x "${src}" ] || return 0
	if [ -L "${dst}" ] && [ ! -e "${dst}" ]; then
		# Dangling link after an image change: relink, but keep a real user t3.
		ln -sf "${src}" "${dst}" 2>/dev/null || true
		return 0
	fi
	if [ ! -e "${dst}" ] && [ ! -L "${dst}" ]; then
		ln -s "${src}" "${dst}" 2>/dev/null || true
	fi
}

# Best-effort git credentials for the GitHub CLI: without this, private HTTPS
# clones and `git push` fail inside the sandbox even with GH_TOKEN set.
configure_git_auth() {
	if [ -z "${GH_TOKEN:-}${GITHUB_TOKEN:-}" ]; then
		return 0
	fi
	command -v gh >/dev/null 2>&1 || return 0
	if git config --global --get credential.https://github.com.helper >/dev/null 2>&1; then
		return 0
	fi
	gh auth setup-git >/dev/null 2>&1 || true
}

# Seed the Playwright MCP server config for Cursor/ACP discovery. Fabrik's
# connectors.DiscoverMCP reads ~/.cursor/mcp.json, so every ACP chat/workflow
# in the sandbox automatically discovers Playwright MCP. Never overwrite an
# existing user file.
seed_playwright_mcp() {
	mcp_file="${HOME_DIR}/.cursor/mcp.json"
	if [ -e "${mcp_file}" ] || [ -L "${mcp_file}" ]; then
		return 0
	fi
	mkdir -p "${HOME_DIR}/.cursor" 2>/dev/null || true
	cat > "${mcp_file}" 2>/dev/null <<'EOF' || true
{
  "mcpServers": {
    "playwright": {
      "command": "playwright-mcp",
      "args": ["--browser=chromium", "--no-sandbox"]
    }
  }
}
EOF
}

# Seed a single MCP config file with the "fabrik" entry when absent.
# Strictly additive: never overwrites existing servers or an existing "fabrik"
# entry, and skips files containing invalid JSON with a warning on stderr.
seed_fabrik_mcp_file() {
	file="$1"
	parent_key="$2"
	entry_json="$3"

	if [ -e "${file}" ] || [ -L "${file}" ]; then
		if ! jq -e . "${file}" >/dev/null 2>&1; then
			echo "sandbox: warning: ${file} contains invalid JSON; skipping fabrik MCP seed" >&2
			return 0
		fi
		if jq -e --arg pk "${parent_key}" 'has($pk) and (.[$pk] != null) and (.[$pk] | type != "object")' "${file}" >/dev/null 2>&1; then
			echo "sandbox: warning: ${file} has non-object .${parent_key}; skipping fabrik MCP seed" >&2
			return 0
		fi
		if jq -e --arg pk "${parent_key}" 'has($pk) and (.[$pk] | type == "object") and (.[$pk] | has("fabrik"))' "${file}" >/dev/null 2>&1; then
			return 0
		fi
	else
		mkdir -p "$(dirname "${file}")" 2>/dev/null || return 0
	fi

	tmp="${file}.tmp.$$"
	if [ -e "${file}" ]; then
		if jq --arg pk "${parent_key}" --argjson entry "${entry_json}" \
			'.[$pk] = ((.[$pk] // {}) + {"fabrik": $entry})' "${file}" > "${tmp}" 2>/dev/null; then
			mv -f "${tmp}" "${file}" 2>/dev/null || rm -f "${tmp}"
		else
			rm -f "${tmp}"
		fi
	else
		if printf '{}\n' | jq --arg pk "${parent_key}" --argjson entry "${entry_json}" \
			'.[$pk] = {"fabrik": $entry}' > "${tmp}" 2>/dev/null; then
			mv -f "${tmp}" "${file}" 2>/dev/null || rm -f "${tmp}"
		else
			rm -f "${tmp}"
		fi
	fi
}

# Seed Fabrik MCP config entries for Cursor, Claude Code, and OpenCode when
# missing. Idempotent and strictly additive so user customizations persist.
seed_fabrik_mcp() {
	command -v jq >/dev/null 2>&1 || return 0
	fabrik_cmd=""
	if command -v fabrik >/dev/null 2>&1; then
		fabrik_cmd="fabrik"
	elif [ -x /usr/local/bin/fabrik ]; then
		fabrik_cmd="/usr/local/bin/fabrik"
	else
		return 0
	fi

	mcp_entry="$(jq -cn --arg cmd "${fabrik_cmd}" '{"command": $cmd, "args": ["mcp"]}')"
	opencode_entry="$(jq -cn --arg cmd "${fabrik_cmd}" '{"type": "local", "command": [$cmd, "mcp"], "enabled": true}')"

	seed_fabrik_mcp_file "${HOME_DIR}/.cursor/mcp.json" "mcpServers" "${mcp_entry}"
	seed_fabrik_mcp_file "${HOME_DIR}/.claude.json" "mcpServers" "${mcp_entry}"
	seed_fabrik_mcp_file "${HOME_DIR}/.config/opencode/opencode.json" "mcp" "${opencode_entry}"
	return 0
}

# Start a headless X display (Xvfb :99) for headed Chromium, plus opt-in
# loopback-only live browser viewing via x11vnc + noVNC/websockify.
# noVNC listens strictly on 127.0.0.1:6080, so only authenticated /v1/tunnel
# clients can view it; nothing is exposed to the tailnet or the public.
start_display() {
	if [ "${FABRIK_SANDBOX_DISPLAY:-1}" != "1" ]; then
		# No Xvfb: drop the image's DISPLAY=:99 so headless Playwright and the
		# agent CLIs do not dial a display that does not exist.
		unset DISPLAY
		return 0
	fi
	command -v Xvfb >/dev/null 2>&1 || return 0
	# A live X99 socket with a running Xvfb means a display is already up; reuse it.
	# On `docker restart` the socket file can survive while no Xvfb runs, so also
	# require a live Xvfb process before reusing.
	if [ -S /tmp/.X11-unix/X99 ] && pgrep -x Xvfb >/dev/null 2>&1; then
		DISPLAY=":99"
		export DISPLAY
	else
		# Drop stale lock/socket left behind by a crashed Xvfb or a container restart.
		rm -f /tmp/.X99-lock 2>/dev/null || true
		if [ -S /tmp/.X11-unix/X99 ] && ! pgrep -x Xvfb >/dev/null 2>&1; then
			rm -f /tmp/.X11-unix/X99 2>/dev/null || true
		fi
		if [ ! -S /tmp/.X11-unix/X99 ]; then
			Xvfb :99 -screen 0 "${FABRIK_DISPLAY_RES:-1440x900x24}" -nolisten tcp >/dev/null 2>&1 &
		fi
		DISPLAY=":99"
		export DISPLAY
		# Wait briefly (up to ~3s) for the X socket to appear.
		waited=0
		while [ ! -S /tmp/.X11-unix/X99 ] && [ "${waited}" -lt 3 ]; do
			sleep 1
			waited=$((waited + 1))
		done
	fi
	# Opt-in live viewing. Both daemons bind loopback-only.
	if [ "${FABRIK_SANDBOX_NOVNC:-0}" = "1" ]; then
		command -v x11vnc >/dev/null 2>&1 || return 0
		command -v websockify >/dev/null 2>&1 || return 0
		pgrep -x x11vnc >/dev/null 2>&1 || x11vnc -display :99 -localhost -rfbport 5900 -forever -shared -nopw -quiet >/dev/null 2>&1 &
		pgrep -f websockify >/dev/null 2>&1 || websockify --web=/usr/share/novnc 127.0.0.1:6080 127.0.0.1:5900 >/dev/null 2>&1 &
	fi
}

# True when ADDR is a loopback host:port (127.0.0.1:port, localhost:port, [::1]:port).
is_loopback_addr() {
	case "$1" in
		127.0.0.1:* | localhost:* | "[::1]:"*)
			port="${1##*:}"
			case "${port}" in
				"" | *[!0-9]*) return 1 ;;
				*) return 0 ;;
			esac
			;;
		*) return 1 ;;
	esac
}

# Start the Superlogical Rex server in the background unless FABRIK_SANDBOX_REX=0.
# Default mode is built-in Tailscale (tsnet), which needs no TUN device or sidecar
# changes; loopback mode binds strictly to loopback for /v1/tunnel forwarding.
start_rex() {
	rex_authkey="${REX_TAILSCALE_AUTHKEY:-}"
	# Never leak the enrollment key into Rex child shells, fabrik-server, or ACP agents.
	unset REX_TAILSCALE_AUTHKEY

	if [ "${FABRIK_SANDBOX_REX:-1}" != "1" ]; then
		unset rex_authkey
		return 0
	fi
	if ! command -v rex >/dev/null 2>&1; then
		echo "sandbox: warning: rex binary not found; skipping rex server" >&2
		unset rex_authkey
		return 0
	fi
	# Avoid duplicate daemons on docker restart / re-entry.
	if pgrep -f '^(/usr/local/bin/)?rex server run( |$)' >/dev/null 2>&1; then
		unset rex_authkey
		return 0
	fi

	rex_state_dir="${XDG_STATE_HOME:-${HOME_DIR}/.local/state}/rex"
	rex_log="${rex_state_dir}/server.log"
	rex_mode="${FABRIK_SANDBOX_REX_MODE:-tailscale}"
	mkdir -p "${rex_state_dir}" 2>/dev/null || true

	set -- server run --state-dir "${rex_state_dir}"
	if [ -n "${REX_LOG_LEVEL:-}" ]; then
		set -- "$@" --log-level "${REX_LOG_LEVEL}"
	fi

	case "${rex_mode}" in
		tailscale)
			rex_host="${REX_TAILSCALE_HOSTNAME:-${FABRIK_SANDBOX_NAME:-fabrik-vps}-rex}"
			set -- "$@" --tailscale --tailscale-hostname "${rex_host}"
			if [ -n "${REX_TAILSCALE_ADVERTISE_TAG:-}" ]; then
				set -- "$@" --tailscale-advertise-tag "${REX_TAILSCALE_ADVERTISE_TAG}"
			fi
			if [ "${REX_TAILSCALE_ALLOW_TAILNET_MEMBERS:-0}" = "1" ]; then
				set -- "$@" --tailscale-allow-tailnet-members
			fi
			if [ -n "${rex_authkey}" ]; then
				set -- "$@" --tailscale-auth-key-file -
				echo "sandbox: starting rex server (mode=tailscale hostname=${rex_host} auth=key logs=${rex_log})"
				printf '%s\n' "${rex_authkey}" | rex "$@" >>"${rex_log}" 2>&1 &
				unset rex_authkey
				return 0
			fi
			echo "sandbox: starting rex server (mode=tailscale hostname=${rex_host} auth=interactive logs=${rex_log})"
			;;
		loopback)
			rex_addr="${FABRIK_SANDBOX_REX_ADDR:-127.0.0.1:7297}"
			if ! is_loopback_addr "${rex_addr}"; then
				echo "sandbox: error: FABRIK_SANDBOX_REX_ADDR=${rex_addr} must be loopback in loopback mode" >&2
				unset rex_authkey
				return 0
			fi
			set -- "$@" --extra-listen "http://${rex_addr}" --allow-anonymous
			echo "sandbox: starting rex server (mode=loopback addr=http://${rex_addr} logs=${rex_log})"
			;;
		*)
			echo "sandbox: warning: unknown FABRIK_SANDBOX_REX_MODE=${rex_mode} (expected tailscale or loopback); skipping rex server" >&2
			unset rex_authkey
			return 0
			;;
	esac

	unset rex_authkey
	rex "$@" >>"${rex_log}" 2>&1 </dev/null &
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
seed_tools
seed_playwright_mcp
seed_fabrik_mcp
configure_git_auth
start_display
start_rex
wait_for_tailscale

addr="${FABRIK_SERVER_ADDR:-auto}"
advertise="${FABRIK_SERVER_ADVERTISE_ADDR:-}"

if [ -n "${advertise}" ]; then
	exec fabrik-server start --addr "${addr}" --advertise-addr "${advertise}" --default-root /workspace "$@"
fi
exec fabrik-server start --addr "${addr}" --default-root /workspace "$@"
