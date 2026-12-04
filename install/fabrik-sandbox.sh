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
#   FABRIK_VERSION          Sandbox image tag. Default: latest
#   FABRIK_SANDBOX_DIND     Set to 1 to start the rootless DinD sidecar (--profile dind)
#   FABRIK_DOCKER_HOST      Docker endpoint for the sandbox. Default with dind: tcp://dind:2375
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
	MODE="${FABRIK_SANDBOX_MODE:-tailscale}"
	case "${MODE}" in
		tailscale | hostnet) ;;
		*) fail "FABRIK_SANDBOX_MODE must be 'tailscale' or 'hostnet', got '${MODE}'" ;;
	esac

	check_docker

	INSTALL_DIR="${FABRIK_SANDBOX_DIR:-$HOME/.fabrik-sandbox}"
	ENV_FILE="${INSTALL_DIR}/.env"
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
	fetch "${BASE_URL}/.env.example" "${INSTALL_DIR}/.env.example" || fail "download failed: ${BASE_URL}/.env.example"

	if [ -f "${ENV_FILE}" ]; then
		echo "Keeping existing ${ENV_FILE}"
	else
		{
			echo "TS_AUTHKEY=${TS_AUTHKEY:-}"
			echo "FABRIK_SANDBOX_NAME=${FABRIK_SANDBOX_NAME:-fabrik-vps}"
			echo "FABRIK_SANDBOX_MODE=${MODE}"
			echo "FABRIK_SANDBOX_DIND=${DIND}"
			echo "FABRIK_VERSION=${FABRIK_VERSION:-latest}"
			echo "FABRIK_MEM_LIMIT=${FABRIK_MEM_LIMIT:-8g}"
			echo "FABRIK_CPUS=${FABRIK_CPUS:-4}"
			echo "FABRIK_SERVER_ADDR=${FABRIK_SERVER_ADDR:-auto}"
			echo "FABRIK_SERVER_ADVERTISE_ADDR=${FABRIK_SERVER_ADVERTISE_ADDR:-}"
			if [ -n "${FABRIK_DOCKER_HOST:-}" ]; then
				echo "FABRIK_DOCKER_HOST=${FABRIK_DOCKER_HOST}"
			elif [ -n "${DIND_FLAG}" ]; then
				echo "FABRIK_DOCKER_HOST=tcp://dind:2375"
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
		if compose exec -T fabrik-sandbox fabrik-server status >/dev/null 2>&1; then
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
  1. Log in to the agent providers:
       ${COMPOSE_HINT} exec fabrik-sandbox fabrik-server providers login
  2. Check provider status:
       ${COMPOSE_HINT} exec fabrik-sandbox fabrik-server providers status
  3. Create a full-access pair link and open it in the Fabrik GUI:
       ${COMPOSE_HINT} exec fabrik-sandbox fabrik-server pair --preset full
  4. Re-check the sandbox at any time:
       ${COMPOSE_HINT} exec fabrik-sandbox fabrik-server doctor

Stop the stack with:
  cd ${INSTALL_DIR} && ${COMPOSE_HINT} down
NEXT
}

# FABRIK_SANDBOX_SOURCE_ONLY=1 lets tests source the functions without installing.
if [ "${FABRIK_SANDBOX_SOURCE_ONLY:-0}" != "1" ]; then
	main "$@"
fi
