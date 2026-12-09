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

# True when the user already owns a working (non-image) binary for BIN: an
# upgrade installed inside the persistent volume must win over the image copy.
user_owns_bin() {
	for dir in \
		"${HOME_DIR}/.opencode/bin" \
		"${HOME_DIR}/.cursor/bin" \
		"${HOME_DIR}/.antigravity/bin" \
		"${HOME_DIR}/.bun/bin" \
		"${LOCAL_BIN}"; do
		candidate="${dir}/$1"
		if [ -f "${candidate}" ] && [ ! -L "${candidate}" ] && [ -x "${candidate}" ]; then
			return 0
		fi
	done
	return 1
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
		# A copy seeded by an older image (the cursor-agent wrapper without its
		# node/index.js companions) cannot run: repoint it at the image package.
		if [ "${bin}" = "cursor-agent" ] && [ -f "${dst}" ] && [ ! -L "${dst}" ] &&
			! "${dst}" --version >/dev/null 2>&1; then
			ln -sf "${src}" "${dst}" 2>/dev/null || true
			continue
		fi
		# A dangling symlink (the image rebuilt with a new provider path) needs
		# repair, unless the user owns a real binary elsewhere in the volume.
		if [ -L "${dst}" ] && [ ! -e "${dst}" ]; then
			if user_owns_bin "${bin}"; then
				rm -f "${dst}" 2>/dev/null || true
			else
				ln -sf "${src}" "${dst}" 2>/dev/null || true
			fi
			continue
		fi
		# Never re-link over an upgraded binary the user installed in the volume.
		if user_owns_bin "${bin}"; then
			continue
		fi
		if [ ! -e "${dst}" ] && [ ! -L "${dst}" ]; then
			ln -s "${src}" "${dst}" 2>/dev/null || true
		fi
	done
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
configure_git_auth
start_display
wait_for_tailscale

addr="${FABRIK_SERVER_ADDR:-auto}"
advertise="${FABRIK_SERVER_ADVERTISE_ADDR:-}"

if [ -n "${advertise}" ]; then
	exec fabrik-server start --addr "${addr}" --advertise-addr "${advertise}" --default-root /workspace "$@"
fi
exec fabrik-server start --addr "${addr}" --default-root /workspace "$@"
