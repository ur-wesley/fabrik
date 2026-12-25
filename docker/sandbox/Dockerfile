# syntax=docker/dockerfile:1.7
#
# Fabrik VPS sandbox: a hardened, non-root Debian container that runs the headless
# fabrik-server with every ACP provider plus the full Go/Node/Bun/Python/Playwright
# toolchain. Built for linux/amd64 and linux/arm64 by .github/workflows/release.yml.
#
# Build from the repository root (the gui module replaces ../cli):
#   docker build -f docker/sandbox/Dockerfile -t fabrik-sandbox .
#
# Version stamping matches the release workflow:
#   --build-arg VERSION=3.0.0
# When no VERSION is supplied the version is read from gui/frontend/package.json,
# so the sandbox binaries always match a locally built GUI (avoids the remote
# "Version mismatch" when the image is built without an explicit VERSION).

# ---------------------------------------------------------------------------
# Stage 1: build the static binaries
#
# Pinned to $BUILDPLATFORM and cross-compiled for $TARGETOS/$TARGETARCH: Go
# builds linux/arm64 natively in seconds instead of emulating the compiler
# under QEMU for the whole module graph.
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS builder

# Empty default: defer to gui/frontend/package.json (see the version step below).
ARG VERSION=
# Build target, injected by buildx for multi-platform builds.
ARG TARGETOS
ARG TARGETARCH

WORKDIR /src

# Copy module files first so dependency downloads stay cached across source edits.
COPY cli/go.mod cli/go.sum ./cli/
COPY gui/go.mod gui/go.sum ./gui/

RUN cd /src/cli && go mod download
RUN cd /src/gui && go mod download

# The gui module replaces github.com/ur-wesley/fabrik/cli => ../cli, so both
# trees must live under the same parent.
COPY cli/ ./cli/
COPY gui/ ./gui/

ENV CGO_ENABLED=0

# Resolve the version once. An explicit release --build-arg VERSION wins (release
# builds pass the tag version); otherwise (empty, latest, edge, main) read the
# version from gui/frontend/package.json, which fabrik-server embeds, so fabrik
# and fabrik-server always agree and match the GUI instead of stamping "latest"
# or a stale "dev".
RUN case "${VERSION}" in \
		""|latest|edge|main) \
			sed -n 's/^[[:space:]]*"version":[[:space:]]*"\([^"]*\)".*/\1/p' gui/frontend/package.json \
				| head -n1 | tr -d '\r\n' > /tmp/version ;; \
		*) \
			printf '%s' "${VERSION}" > /tmp/version ;; \
	esac; \
	test -n "$(cat /tmp/version)" || { echo "could not resolve VERSION" >&2; exit 1; }; \
	echo "building fabrik $(cat /tmp/version)"

# Headless fabrik-server (GUI main.go is excluded by the headless tag). Only
# stamp the version when it resolved to a non-empty value; otherwise the embedded
# frontend/package.json fallback applies.
RUN version="$(cat /tmp/version)" && \
	ldflags="-s -w" && \
	if [ -n "${version}" ]; then ldflags="-s -w -X main.AppVersion=${version}"; fi && \
	cd /src/gui && \
	GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH:-amd64}" \
		go build -tags headless -trimpath -ldflags="${ldflags}" -o /out/fabrik-server .

# fabrik CLI. Stamped with the same resolved version so the CLI and the GUI never
# disagree; when empty the embedded cli/package.json fallback applies.
RUN version="$(cat /tmp/version)" && \
	ldflags="-s -w" && \
	if [ -n "${version}" ]; then ldflags="-s -w -X github.com/ur-wesley/fabrik/cli/internal/version.Version=${version}"; fi && \
	cd /src/cli && \
	GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH:-amd64}" \
		go build -trimpath -ldflags="${ldflags}" -o /out/fabrik ./cmd/fabrik

# ---------------------------------------------------------------------------
# Stage 1b: Go toolchain for the runtime image
#
# This stage keeps the default (target) platform, so Stage 2 always copies a Go
# toolchain matching TARGETARCH. Copying /usr/local/go from the $BUILDPLATFORM
# builder would drop an amd64 Go into an arm64 runtime image.
# ---------------------------------------------------------------------------
FROM golang:1.27-bookworm AS go-runtime

# ---------------------------------------------------------------------------
# Stage 2: runtime image
# ---------------------------------------------------------------------------
FROM debian:bookworm-slim AS sandbox

ARG TARGETARCH
ARG ALLOW_PARTIAL_PROVIDERS=0

ENV DEBIAN_FRONTEND=noninteractive

# Base tools. iproute2 is needed by the entrypoint to detect the Tailscale
# interface address in the shared network namespace. xvfb/x11vnc/novnc power
# headed Chromium (DISPLAY=:99) and opt-in loopback-only live browser viewing.
RUN apt-get update && apt-get install -y --no-install-recommends \
		tini \
		git \
		curl \
		wget \
		ca-certificates \
		openssh-client \
		build-essential \
		pkg-config \
		ripgrep \
		fd-find \
		jq \
		tmux \
		sqlite3 \
		unzip \
		xz-utils \
		procps \
		gnupg \
		python3 \
		python3-venv \
		python3-pip \
		iproute2 \
		xvfb \
		xauth \
		x11vnc \
		novnc \
		websockify \
	&& ln -sf "$(command -v fdfind)" /usr/local/bin/fd \
	&& rm -rf /var/lib/apt/lists/*

# GitHub CLI and the Docker client CLI. Only the client is installed: the host
# Docker socket is never mounted. Nested containers come from the optional
# rootless dind sidecar (see compose.yml, --profile dind).
RUN install -d -m 0755 /etc/apt/keyrings \
	&& curl -fsSL https://download.docker.com/linux/debian/gpg -o /etc/apt/keyrings/docker.asc \
	&& chmod a+r /etc/apt/keyrings/docker.asc \
	&& echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/debian bookworm stable" \
		> /etc/apt/sources.list.d/docker.list \
	&& curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg \
		-o /etc/apt/keyrings/githubcli-archive-keyring.gpg \
	&& chmod go+r /etc/apt/keyrings/githubcli-archive-keyring.gpg \
	&& echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" \
		> /etc/apt/sources.list.d/github-cli.list \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends docker-ce-cli gh \
	&& rm -rf /var/lib/apt/lists/*

# Node.js 22 LTS (matches .github/workflows/release.yml).
RUN curl -fsSL https://deb.nodesource.com/setup_22.x | bash - \
	&& apt-get install -y --no-install-recommends nodejs \
	&& rm -rf /var/lib/apt/lists/*

# Go 1.27 toolchain from the target-platform stage above, so the runtime matches
# cli/go.mod and the release workflow exactly.
COPY --from=go-runtime /usr/local/go /usr/local/go

# Bun pinned to the version in gui/frontend/package.json (packageManager).
ENV BUN_INSTALL=/usr/local/bun
RUN curl -fsSL https://bun.sh/install | bash -s "bun-v1.4.5" \
	&& ln -sf /usr/local/bun/bin/bun /usr/local/bin/bun \
	&& ln -sf /usr/local/bun/bin/bunx /usr/local/bin/bunx \
	&& bun --version

# uv (Python package/tool runner) from the official installer.
RUN curl -LsSf https://astral.sh/uv/install.sh | env UV_INSTALL_DIR=/usr/local/bin sh \
	&& uv --version

# rtk, pinned and SHA-256-verified against cli/internal/deps/deps.json, the
# repository's source of truth for the version, asset, and digest. Upstream
# checksums.txt is not trusted.
COPY cli/internal/deps/deps.json /tmp/deps.json
RUN set -eux; \
	case "${TARGETARCH:-amd64}" in \
		amd64) key="linux_amd64" ;; \
		arm64) key="linux_arm64" ;; \
		*) echo "unsupported TARGETARCH: ${TARGETARCH}" >&2; exit 1 ;; \
	esac; \
	tag="$(jq -r '.rtk.tag' /tmp/deps.json)"; \
	repo="$(jq -r '.rtk.repo' /tmp/deps.json)"; \
	asset="$(jq -r --arg key "${key}" '.rtk.assets[$key]' /tmp/deps.json)"; \
	expected="$(jq -r --arg key "${key}" '.rtk.sha256[$key]' /tmp/deps.json | tr 'A-F' 'a-f')"; \
	printf '%s' "${expected}" | grep -Eq '^[0-9a-f]{64}$' || { echo "missing or invalid pinned sha256 for rtk ${key}" >&2; exit 1; }; \
	base="https://github.com/${repo}/releases/download/${tag}"; \
	tmp="$(mktemp -d)"; \
	curl -fsSL -o "${tmp}/${asset}" "${base}/${asset}"; \
	actual="$(sha256sum "${tmp}/${asset}" | awk '{print $1}')"; \
	[ "${actual}" = "${expected}" ] || { echo "sha256 mismatch for ${asset}: got ${actual} want ${expected}" >&2; exit 1; }; \
	tar -xzf "${tmp}/${asset}" -C "${tmp}"; \
	install -m 0755 "$(find "${tmp}" -type f -name rtk -print -quit)" /usr/local/bin/rtk; \
	rm -rf "${tmp}" /tmp/deps.json; \
	rtk --version

# Playwright + Chromium, including system libraries. Browsers live in a shared
# path so every project can run browser E2E tests as the non-root user.
# @playwright/mcp is installed alongside playwright so ACP chats/workflows can
# drive headed Chromium (DISPLAY=:99); NODE_PATH exposes the global modules.
ENV PLAYWRIGHT_BROWSERS_PATH=/opt/fabrik/playwright \
	NODE_PATH=/usr/lib/node_modules
RUN npm install -g playwright @playwright/mcp \
	&& mkdir -p "${PLAYWRIGHT_BROWSERS_PATH}" \
	&& node -e "require.resolve('playwright')" \
	&& playwright-mcp --help >/dev/null \
	&& playwright install --with-deps chromium \
	&& rm -rf /var/lib/apt/lists/*

# t3 (t3code) preinstalled with the official installer. T3CODE_HOME must be
# preserved: /opt/fabrik/tools/bin/t3 launches
# /opt/fabrik/t3/runtime/versions/<ver>/t3, so never delete /opt/fabrik/t3.
RUN set -eux; \
	mkdir -p /opt/fabrik/t3 /opt/fabrik/tools/bin; \
	tmp="$(mktemp)"; \
	if curl -fsSL https://t3.codes/install.sh -o "${tmp}" \
		&& T3CODE_HOME=/opt/fabrik/t3 T3CODE_INSTALL_BIN_DIR=/opt/fabrik/tools/bin sh "${tmp}"; then \
		rm -f "${tmp}"; \
		chmod -R a+rX /opt/fabrik/t3 /opt/fabrik/tools; \
		/opt/fabrik/tools/bin/t3 --version; \
	elif [ "${ALLOW_PARTIAL_PROVIDERS}" = "1" ]; then \
		rm -f "${tmp}"; \
		echo "warning: t3 install failed; ALLOW_PARTIAL_PROVIDERS=1 so the build continues" >&2; \
	else \
		rm -f "${tmp}"; \
		echo "error: t3 install failed (set ALLOW_PARTIAL_PROVIDERS=1 to build anyway)" >&2; \
		exit 1; \
	fi

# Superlogical Rex server & CLI, installed as a standalone binary into
# /usr/local/bin/rex (no systemd inside the container).
ARG REX_CHANNEL=stable
RUN set -eux; \
	tmp="$(mktemp)"; \
	if curl -fsSL https://pkgs.superlogical.com/rex/install.sh -o "${tmp}" \
		&& sh "${tmp}" --tarball --channel "${REX_CHANNEL}"; then \
		rm -f "${tmp}"; \
		chmod 0755 /usr/local/bin/rex; \
		/usr/local/bin/rex --help >/dev/null; \
	elif [ "${ALLOW_PARTIAL_PROVIDERS}" = "1" ]; then \
		rm -f "${tmp}"; \
		echo "warning: rex install failed; ALLOW_PARTIAL_PROVIDERS=1 so the build continues" >&2; \
	else \
		rm -f "${tmp}"; \
		echo "error: rex install failed (set ALLOW_PARTIAL_PROVIDERS=1 to build anyway)" >&2; \
		exit 1; \
	fi

# Non-root runtime user and writable directories. Named volumes inherit these
# owners on first use (fabrik-home, fabrik-workspace in compose.yml).
# /opt/fabrik/t3 and /opt/fabrik/tools belong to fabrik so `t3 update` works as
# uid 1000 (it writes into the T3CODE_HOME tree and its bin dir).
RUN groupadd --gid 1000 fabrik \
	&& useradd --uid 1000 --gid 1000 --create-home --home-dir /home/fabrik --shell /bin/bash fabrik \
	&& mkdir -p \
		/workspace \
		/home/fabrik/.local/bin \
		/home/fabrik/.config/io.w4y.fabrik \
		/opt/fabrik/providers/bin \
	&& chown -R fabrik:fabrik /workspace /home/fabrik /opt/fabrik/providers /opt/fabrik/t3 /opt/fabrik/tools \
	&& chmod -R a+rX /opt/fabrik/playwright

# Provider installers run as fabrik; binaries are staged in
# /opt/fabrik/providers/bin and seeded into ~/.local/bin at container start.
ARG PROVIDERS_CACHE_BUST=
COPY docker/sandbox/scripts/install-providers.sh /usr/local/bin/fabrik-install-providers
# HOME is passed explicitly: `su` keeps /root otherwise, and the installers'
# `--version` verification then fails with EACCES on /root.
RUN echo "providers cache bust: ${PROVIDERS_CACHE_BUST:-none}" \
	&& chmod 0755 /usr/local/bin/fabrik-install-providers \
	&& su fabrik -s /bin/bash -c "HOME=/home/fabrik ALLOW_PARTIAL_PROVIDERS=${ALLOW_PARTIAL_PROVIDERS} /usr/local/bin/fabrik-install-providers"

# Fabrik binaries and the entrypoint.
COPY --from=builder /out/fabrik-server /usr/local/bin/fabrik-server
COPY --from=builder /out/fabrik /usr/local/bin/fabrik
COPY docker/sandbox/scripts/entrypoint.sh /usr/local/bin/fabrik-sandbox-entrypoint
RUN chmod 0755 /usr/local/bin/fabrik-server /usr/local/bin/fabrik /usr/local/bin/fabrik-sandbox-entrypoint

# Login shells source /etc/profile, which resets PATH on Debian bookworm and would
# hide the Go, bun, provider and tool directories from every terminal tab
# (TerminalService launches `/bin/bash -l`). This snippet restores the sandbox
# PATH and the Playwright/Node module paths for those shells too.
RUN cat > /etc/profile.d/fabrik-path.sh <<'EOF'
# Fabrik sandbox toolchain. Keep in sync with the image PATH.
case ":${PATH}:" in
	*":/opt/fabrik/tools/bin:"*) ;;
	*)
		PATH="/home/fabrik/.opencode/bin:/home/fabrik/.bun/bin:/home/fabrik/.cursor/bin:/home/fabrik/.antigravity/bin:/home/fabrik/.local/bin:/opt/fabrik/providers/bin:/opt/fabrik/tools/bin:/usr/local/go/bin:/usr/local/bun/bin:${PATH}"
		export PATH
		;;
esac
export PLAYWRIGHT_BROWSERS_PATH=/opt/fabrik/playwright
export NODE_PATH=/usr/lib/node_modules
EOF
RUN chmod 0644 /etc/profile.d/fabrik-path.sh

ENV FABRIK_SANDBOX=1 \
	FABRIK_SANDBOX_PROFILE=full \
	FABRIK_FIRST_START_UPDATE_PROVIDERS=1 \
	FABRIK_DATA_DIR=/home/fabrik/.config/io.w4y.fabrik \
	PLAYWRIGHT_BROWSERS_PATH=/opt/fabrik/playwright \
	NODE_PATH=/usr/lib/node_modules \
	DISPLAY=:99 \
	FABRIK_SANDBOX_DISPLAY=1 \
	FABRIK_DISPLAY_RES=1440x900x24 \
	FABRIK_SANDBOX_NOVNC=0 \
	FABRIK_SANDBOX_REX=1 \
	FABRIK_SANDBOX_REX_MODE=tailscale \
	FABRIK_SANDBOX_REX_ADDR=127.0.0.1:7297 \
	REX_TAILSCALE_HOSTNAME= \
	HOME=/home/fabrik \
	XDG_CONFIG_HOME=/home/fabrik/.config \
	XDG_DATA_HOME=/home/fabrik/.local/share \
	XDG_STATE_HOME=/home/fabrik/.local/state \
	XDG_CACHE_HOME=/home/fabrik/.cache \
	PATH=/home/fabrik/.opencode/bin:/home/fabrik/.bun/bin:/home/fabrik/.cursor/bin:/home/fabrik/.antigravity/bin:/home/fabrik/.local/bin:/opt/fabrik/providers/bin:/opt/fabrik/tools/bin:/usr/local/go/bin:/usr/local/bun/bin:/usr/local/bin:/usr/bin:/bin

USER fabrik
WORKDIR /workspace

ENTRYPOINT ["/usr/bin/tini", "--", "/usr/local/bin/fabrik-sandbox-entrypoint"]
