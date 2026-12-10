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

print_log_tail() {
	# Keep build failures diagnosable: installers explain themselves on stderr.
	[ -s "$1" ] || return 0
	tail -n 5 "$1" | sed 's/^/         /' >&2 || true
}

run_installer() {
	# run_installer NAME URL BIN
	name="$1"
	url="$2"
	bin="$3"
	home="${PROVIDERS_ROOT}/home/${name}"
	total=$((total + 1))
	mkdir -p "${home}" "${PROVIDERS_BIN}"
	log="$(mktemp)"

	printf '%-12s ' "${name}"
	# set -o pipefail belongs to the inner shell that runs the pipe: without it
	# `curl ... | bash` reports bash's exit status, so a failed download "succeeds"
	# with exit 0 and the build only fails later without a reason.
	if HOME="${home}" PATH="${home}/.local/bin:${home}/.opencode/bin:${home}/.bun/bin:/usr/local/bin:/usr/bin:/bin" \
		bash -c "set -o pipefail; curl -fsSL '${url}' | bash" >"${log}" 2>&1; then
		found="$(find_bin "${bin}" "${home}")"
		if [ -n "${found}" ]; then
			real="$(realpath "${found}")"
			real_dir="$(dirname "${real}")"
			# A provider like cursor-agent is a shell wrapper that runs
			# "$SCRIPT_DIR/node" "$SCRIPT_DIR/index.js". Copying only the wrapper
			# breaks it, so stage the whole package directory and symlink the bin.
			if [ -f "${real_dir}/index.js" ] || [ -x "${real_dir}/node" ] || is_script "${real}"; then
				pkg="${PROVIDERS_ROOT}/pkg/${name}"
				rm -rf "${pkg}" "${PROVIDERS_BIN}/${bin}"
				mkdir -p "${PROVIDERS_ROOT}/pkg"
				cp -a "${real_dir}" "${pkg}"
				ln -s "../pkg/${name}/$(basename "${real}")" "${PROVIDERS_BIN}/${bin}"
				printf 'ok       %s -> %s (package)\n' "${PROVIDERS_BIN}/${bin}" "${pkg}"
			else
				cp -Lf "${real}" "${PROVIDERS_BIN}/${bin}"
				chmod 0755 "${PROVIDERS_BIN}/${bin}"
				printf 'ok       %s (binary)\n' "${PROVIDERS_BIN}/${bin}"
			fi
			# Claude's native updater keeps versioned binaries under
			# ~/.local/share/claude/versions/<ver>; entrypoint.sh seeds this image
			# version there so `claude update` has a well-formed base to upgrade.
			if [ "${name}" = "claude" ]; then
				ver="$(basename "${real}")"
				if [ -z "${ver}" ] || [ "${ver}" = "claude" ]; then
					ver="$("${PROVIDERS_BIN}/${bin}" --version 2>/dev/null | awk 'NR==1 {print $1}' || true)"
				fi
				if [ -n "${ver}" ]; then
					printf '%s\n' "${ver}" >"${PROVIDERS_ROOT}/claude.version"
				fi
			fi
			rm -f "${log}"
			return 0
		fi
		printf 'failed   installer succeeded but %s was not found under %s\n' "${bin}" "${home}"
	else
		printf 'failed   installer exited non-zero: %s\n' "${url}"
	fi
	print_log_tail "${log}"
	rm -f "${log}"
	failures=$((failures + 1))
	return 1
}

is_script() {
	# is_script PATH: true when PATH starts with a #! interpreter line.
	[ -f "$1" ] || return 1
	head -c 2 "$1" 2>/dev/null | grep -q '#!'
}

printf '%-12s %-8s %s\n' "PROVIDER" "STATUS" "BINARY"
run_installer "opencode" "https://opencode.ai/v2/install" "opencode" || true
run_installer "claude" "https://claude.ai/install.sh" "claude" || true
run_installer "cursor" "https://cursor.com/install" "cursor-agent" || true
run_installer "antigravity" "https://antigravity.google/cli/install.sh" "agy" || true

# Drop the staging homes BEFORE verification: a provider that still needs files from
# its install home (like cursor-agent needing its node/index.js companions) must fail
# here so a broken image never ships as healthy.
rm -rf "${PROVIDERS_ROOT}/home"

printf '%-12s %-8s %s\n' "PROVIDER" "VERIFY" "BINARY"
for bin in claude opencode cursor-agent agy; do
	[ -e "${PROVIDERS_BIN}/${bin}" ] || [ -L "${PROVIDERS_BIN}/${bin}" ] || continue
	if "${PROVIDERS_BIN}/${bin}" --version >/dev/null 2>&1; then
		version="$("${PROVIDERS_BIN}/${bin}" --version 2>/dev/null | head -n 1 || true)"
		printf '%-12s %-8s %s\n' "${bin}" "ok" "${version:-installed}"
	else
		printf '%-12s %-8s %s\n' "${bin}" "failed" "--version exited non-zero after staging homes were removed" >&2
		failures=$((failures + 1))
	fi
done

if [ "${failures}" -ne 0 ]; then
	if [ "${ALLOW_PARTIAL_PROVIDERS}" = "1" ]; then
		echo "warning: ${failures}/${total} providers failed; ALLOW_PARTIAL_PROVIDERS=1 so the build continues" >&2
	else
		echo "error: ${failures}/${total} providers failed (set ALLOW_PARTIAL_PROVIDERS=1 to build anyway)" >&2
		exit 1
	fi
fi

echo "installed $((total - failures))/${total} providers into ${PROVIDERS_BIN}"
