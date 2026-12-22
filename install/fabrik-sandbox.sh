#!/bin/sh
# Install the Fabrik VPS sandbox: Docker Compose stack with a Tailscale sidecar,
# headless fabrik-server, and all four ACP providers preinstalled.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/ur-wesley/fabrik/main/install/fabrik-sandbox.sh | sh
#
# Environment:
#   FABRIK_SANDBOX_DIR      Stack directory. Default: $HOME/.fabrik-sandbox
#   FABRIK_SANDBOX_MODE     tailscale (default) or hostnet (Tailscale already on the host)
#   TS_AUTHKEY              Tailscale auth key (tailscale mode)
#   FABRIK_SANDBOX_NAME     Tailnet hostname. Default: fabrik-vps
#   FABRIK_SANDBOX_DIND     Set to 1 to start the rootless DinD sidecar (--profile dind)
#   FABRIK_DOCKER_HOST      Docker endpoint for the sandbox. Default with dind: tcp://dind:2375
#   FABRIK_SANDBOX_REX      Start Superlogical Rex server (1 default, 0 disabled)
#   FABRIK_SANDBOX_REX_MODE Rex transport: tailscale (default) or loopback
#   FABRIK_SANDBOX_REX_ADDR Loopback bind address for loopback mode (default 127.0.0.1:7297)
#   REX_TAILSCALE_HOSTNAME  Rex tailnet hostname (default <FABRIK_SANDBOX_NAME>-rex)
#   REX_TAILSCALE_AUTHKEY   Separate Tailscale auth key for Rex's built-in tsnet node
#   REX_TAILSCALE_ADVERTISE_TAG          Optional ACL tag for tagged auth keys (e.g. tag:ci)
#   REX_TAILSCALE_ALLOW_TAILNET_MEMBERS  Set to 1 to allow tailnet members on a tagged node
#   FABRIK_SANDBOX_REF      Git ref for the compose files. Default: main
set -eu

REPO="ur-wesley/fabrik"
SOURCE_REF="${FABRIK_SANDBOX_REF:-main}"
BASE_URL="https://raw.githubusercontent.com/${REPO}/${SOURCE_REF}/docker/sandbox"

fail() {
	echo "fabrik-sandbox install: $*" >&2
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

check_docker() {
	command -v docker >/dev/null 2>&1 ||
		fail "docker is not installed; see https://docs.docker.com/engine/install/"
	docker compose version >/dev/null 2>&1 ||
		fail "Docker Compose v2 is required; 'docker compose version' failed"
}

main() {
	REQUESTED_MODE="${FABRIK_SANDBOX_MODE:-}"
	INSTALL_DIR="${FABRIK_SANDBOX_DIR:-$HOME/.fabrik-sandbox}"
	ENV_FILE="${INSTALL_DIR}/.env"

	# A re-run must keep the mode recorded by the previous install (hostnet stays
	# hostnet) unless the caller passes FABRIK_SANDBOX_MODE explicitly.
	MODE="${REQUESTED_MODE:-tailscale}"
	if [ -z "${REQUESTED_MODE}" ] && [ -f "${ENV_FILE}" ]; then
		SAVED_MODE="$(sed -n 's/^FABRIK_SANDBOX_MODE=//p' "${ENV_FILE}" | tail -n 1 | tr -d '\r')"
		if [ -n "${SAVED_MODE}" ]; then
			MODE="${SAVED_MODE}"
		fi
	fi
	case "${MODE}" in
		tailscale | hostnet) ;;
		*) fail "FABRIK_SANDBOX_MODE must be 'tailscale' or 'hostnet', got '${MODE}'" ;;
	esac

	check_docker

	DIND="${FABRIK_SANDBOX_DIND:-0}"
	DIND_FLAG=""
	if [ "${DIND}" = "1" ]; then
		if [ "${MODE}" = "hostnet" ]; then
			echo "Warning: FABRIK_SANDBOX_DIND=1 is ignored in hostnet mode (dind needs the sidecar's network namespace)" >&2
		else
			DIND_FLAG="--profile dind"
		fi
	fi
	mkdir -p "${INSTALL_DIR}"

	echo "Downloading compose files into ${INSTALL_DIR}"
	fetch "${BASE_URL}/compose.yml" "${INSTALL_DIR}/compose.yml" || fail "download failed: ${BASE_URL}/compose.yml"
	fetch "${BASE_URL}/compose.hostnet.yml" "${INSTALL_DIR}/compose.hostnet.yml" || fail "download failed: ${BASE_URL}/compose.hostnet.yml"
	fetch "${BASE_URL}/compose.persist.yml" "${INSTALL_DIR}/compose.persist.yml" || fail "download failed: ${BASE_URL}/compose.persist.yml"
	fetch "${BASE_URL}/.env.example" "${INSTALL_DIR}/.env.example" || fail "download failed: ${BASE_URL}/.env.example"

	if [ -f "${ENV_FILE}" ]; then
		echo "Keeping existing ${ENV_FILE}"
	else
		{
			echo "TS_AUTHKEY=${TS_AUTHKEY:-}"
			echo "FABRIK_SANDBOX_NAME=${FABRIK_SANDBOX_NAME:-fabrik-vps}"
			echo "FABRIK_SANDBOX_MODE=${MODE}"
			echo "FABRIK_SANDBOX_DIND=${DIND}"
			echo "FABRIK_SANDBOX_TAG=${FABRIK_SANDBOX_TAG:-latest}"
			echo "FABRIK_MEM_LIMIT=${FABRIK_MEM_LIMIT:-8g}"
			echo "FABRIK_CPUS=${FABRIK_CPUS:-4}"
			echo "FABRIK_SHM_SIZE=${FABRIK_SHM_SIZE:-1gb}"
			echo "FABRIK_SANDBOX_DISPLAY=${FABRIK_SANDBOX_DISPLAY:-1}"
			echo "FABRIK_DISPLAY_RES=${FABRIK_DISPLAY_RES:-1440x900x24}"
			echo "FABRIK_SANDBOX_NOVNC=${FABRIK_SANDBOX_NOVNC:-0}"
			echo "FABRIK_SANDBOX_REX=${FABRIK_SANDBOX_REX:-1}"
			echo "FABRIK_SANDBOX_REX_MODE=${FABRIK_SANDBOX_REX_MODE:-tailscale}"
			echo "FABRIK_SANDBOX_REX_ADDR=${FABRIK_SANDBOX_REX_ADDR:-127.0.0.1:7297}"
			echo "REX_TAILSCALE_HOSTNAME=${REX_TAILSCALE_HOSTNAME:-}"
			echo "REX_TAILSCALE_ADVERTISE_TAG=${REX_TAILSCALE_ADVERTISE_TAG:-}"
			echo "REX_TAILSCALE_ALLOW_TAILNET_MEMBERS=${REX_TAILSCALE_ALLOW_TAILNET_MEMBERS:-0}"
			if [ -n "${REX_TAILSCALE_AUTHKEY:-}" ]; then
				echo "REX_TAILSCALE_AUTHKEY=${REX_TAILSCALE_AUTHKEY}"
			fi
			echo "FABRIK_FIRST_START_UPDATE_PROVIDERS=${FABRIK_FIRST_START_UPDATE_PROVIDERS:-1}"
			echo "FABRIK_PERSIST_DIR=${FABRIK_PERSIST_DIR:-/var/lib/fabrik-sandbox}"
			echo "FABRIK_SERVER_ADDR=${FABRIK_SERVER_ADDR:-auto}"
			echo "FABRIK_SERVER_ADVERTISE_ADDR=${FABRIK_SERVER_ADVERTISE_ADDR:-}"
			# DOCKER_HOST in .env reaches the container through `env_file`, so the
			# host shell's own DOCKER_HOST is never inherited.
			if [ -n "${FABRIK_DOCKER_HOST:-}" ]; then
				echo "DOCKER_HOST=${FABRIK_DOCKER_HOST}"
			elif [ -n "${DIND_FLAG}" ]; then
				echo "DOCKER_HOST=tcp://dind:2375"
			fi
		} >"${ENV_FILE}"
		chmod 600 "${ENV_FILE}"
		echo "Wrote ${ENV_FILE}"
	fi

	if [ "${MODE}" = "hostnet" ]; then
		COMPOSE_HINT="docker compose -f compose.yml -f compose.hostnet.yml"
		echo "Mode: hostnet (host Tailscale; the Tailscale sidecar stays off)"
	else
		COMPOSE_HINT="docker compose -f compose.yml"
		echo "Mode: tailscale (sidecar)"
		if ! grep -Eq '^TS_AUTHKEY=.+' "${ENV_FILE}" 2>/dev/null; then
			echo "Warning: TS_AUTHKEY is empty. Authenticate after start with: (cd ${INSTALL_DIR} && ${COMPOSE_HINT} exec tailscale tailscale up)" >&2
		fi
	fi
	if [ -n "${DIND_FLAG}" ]; then
		COMPOSE_HINT="${COMPOSE_HINT} --profile dind"
		echo "Nested Docker: rootless dind sidecar on, DOCKER_HOST=tcp://dind:2375"
	fi

	compose() {
		if [ "${MODE}" = "hostnet" ]; then
			docker compose --env-file "${ENV_FILE}" -f "${INSTALL_DIR}/compose.yml" -f "${INSTALL_DIR}/compose.hostnet.yml" ${DIND_FLAG} "$@"
		else
			docker compose --env-file "${ENV_FILE}" -f "${INSTALL_DIR}/compose.yml" ${DIND_FLAG} "$@"
		fi
	}

	echo "Pulling the sandbox image"
	compose pull --quiet || echo "Warning: image pull failed; starting with any local image" >&2

	echo "Starting the sandbox"
	compose up -d --no-build

	echo "Waiting for fabrik-server"
	waited=0
	while [ "${waited}" -lt 30 ]; do
		# `status` exits 0 even while the engine is "not running", so match the
		# engine line instead of trusting the exit code.
		if compose exec -T fabrik-sandbox fabrik-server status 2>/dev/null | grep -q 'Engine: *running'; then
			break
		fi
		sleep 1
		waited=$((waited + 1))
	done

	echo "Running fabrik-server doctor"
	compose exec -T fabrik-sandbox fabrik-server doctor || echo "Warning: doctor reported a problem; fix the rows above" >&2

	cat <<NEXT

Next steps:
  cd ${INSTALL_DIR}
  1. Log in to the agent providers, one command per provider
     (claude, opencode, cursor, antigravity):
       ${COMPOSE_HINT} exec fabrik-sandbox fabrik-server providers login claude
  2. Check provider status:
       ${COMPOSE_HINT} exec fabrik-sandbox fabrik-server providers status
  3. Create a full-access pair link and open it in the Fabrik GUI:
       ${COMPOSE_HINT} exec fabrik-sandbox fabrik-server pair --preset full
  4. Connect your local Rex client (when FABRIK_SANDBOX_REX=1, tailscale mode):
       ${COMPOSE_HINT} exec fabrik-sandbox rex server status
       ${COMPOSE_HINT} exec fabrik-sandbox rex server tailscale pair
  5. Re-check the sandbox at any time:
       ${COMPOSE_HINT} exec fabrik-sandbox fabrik-server doctor

Stop the stack with:
  cd ${INSTALL_DIR} && ${COMPOSE_HINT} down
NEXT
}

# FABRIK_SANDBOX_SOURCE_ONLY=1 lets tests source the functions without installing.
if [ "${FABRIK_SANDBOX_SOURCE_ONLY:-0}" != "1" ]; then
	main "$@"
fi
