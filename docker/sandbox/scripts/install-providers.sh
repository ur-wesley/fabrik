#!/bin/sh
# Install the four ACP provider CLIs into /opt/fabrik/providers/bin.
#
# Runs during the image build as the non-root "fabrik" user. Each provider gets
# an isolated HOME under /opt/fabrik/providers/home/<name> so the installers do
# not leak credentials or shell state. The resulting binaries are copied into
# PROVIDERS_BIN; entrypoint.sh seeds them into ~/.local/bin on first start.
#
# Environment:
#   ALLOW_PARTIAL_PROVIDERS=1  keep going when a provider fails (default 0: fail the build).
set -eu

PROVIDERS_ROOT="${PROVIDERS_ROOT:-/opt/fabrik/providers}"
PROVIDERS_BIN="${PROVIDERS_BIN:-${PROVIDERS_ROOT}/bin}"
ALLOW_PARTIAL_PROVIDERS="${ALLOW_PARTIAL_PROVIDERS:-0}"

failures=0
total=0

find_bin() {
	# find_bin NAME HOME: print the first executable named NAME under HOME.
	name="$1"
	home="$2"
	for candidate in \
		"${home}/.local/bin/${name}" \
		"${home}/.opencode/bin/${name}" \
		"${home}/.bun/bin/${name}" \
		"${home}/.cursor/bin/${name}" \
		"${home}/.antigravity/bin/${name}" \
		"${home}/.local/share/${name}/${name}" \
		"${home}/${name}"; do
		if [ -x "${candidate}" ]; then
			printf '%s\n' "${candidate}"
			return 0
		fi
	done
	find "${home}" -type f -name "${name}" -perm -u+x 2>/dev/null | head -n 1
}

run_installer() {
	# run_installer NAME URL BIN
	name="$1"
	url="$2"
	bin="$3"
	home="${PROVIDERS_ROOT}/home/${name}"
	total=$((total + 1))
	mkdir -p "${home}" "${PROVIDERS_BIN}"

	printf '%-12s ' "${name}"
	if HOME="${home}" PATH="${home}/.local/bin:${home}/.opencode/bin:${home}/.bun/bin:/usr/local/bin:/usr/bin:/bin" \
		bash -c "curl -fsSL '${url}' | bash" >/dev/null 2>&1; then
		found="$(find_bin "${bin}" "${home}")"
		if [ -n "${found}" ]; then
			cp -Lf "${found}" "${PROVIDERS_BIN}/${bin}"
			chmod 0755 "${PROVIDERS_BIN}/${bin}"
			version="$("${PROVIDERS_BIN}/${bin}" --version 2>/dev/null | head -n 1 || true)"
			[ -n "${version}" ] || version="installed"
			printf 'ok       %s (%s)\n' "${PROVIDERS_BIN}/${bin}" "${version}"
			return 0
		fi
		printf 'failed   installer succeeded but %s was not found under %s\n' "${bin}" "${home}"
	else
		printf 'failed   installer exited non-zero: %s\n' "${url}"
	fi
	failures=$((failures + 1))
	return 1
}

printf '%-12s %-8s %s\n' "PROVIDER" "STATUS" "BINARY"
run_installer "opencode" "https://opencode.ai/v2/install" "opencode" || true
run_installer "claude" "https://claude.ai/install.sh" "claude" || true
run_installer "cursor" "https://cursor.com/install" "cursor-agent" || true
run_installer "antigravity" "https://antigravity.google/cli/install.sh" "agy" || true

# Drop empty staging homes; the binaries live in PROVIDERS_BIN.
rm -rf "${PROVIDERS_ROOT}/home"

if [ "${failures}" -ne 0 ]; then
	if [ "${ALLOW_PARTIAL_PROVIDERS}" = "1" ]; then
		echo "warning: ${failures}/${total} providers failed; ALLOW_PARTIAL_PROVIDERS=1 so the build continues" >&2
	else
		echo "error: ${failures}/${total} providers failed (set ALLOW_PARTIAL_PROVIDERS=1 to build anyway)" >&2
		exit 1
	fi
fi

echo "installed $((total - failures))/${total} providers into ${PROVIDERS_BIN}"
