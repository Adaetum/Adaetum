#!/usr/bin/env bash
# Build the host agent from this checkout, for installer media and task dev:push.
#
# Usage: build-dev-agent.sh <amd64|arm64> <output-file>
#
# This is the same build the release workflow does (web page first, because it is
# embedded in the binary), minus signing and publishing. The version is "dev-<commit>"
# so it is never mistaken for a release. tasks/iso.yml says when media carries it.
set -euo pipefail

arch="${1:?architecture (amd64 or arm64) is required}"
output="${2:?output file is required}"
case "${arch}" in amd64|arm64) ;; *) echo "unsupported architecture: ${arch}" >&2; exit 1 ;; esac

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# The build runs from the agent's directory, so a relative output path would land
# there instead of where the caller meant. Resolve it against the caller's directory.
case "${output}" in /*) ;; *) output="$(pwd)/${output}" ;; esac
version="dev-$(git -C "${root}" rev-parse --short HEAD 2>/dev/null || echo unknown)"
if ! git -C "${root}" diff --quiet HEAD -- adaetum/agent 2>/dev/null; then
  version="${version}+local"
fi

echo "[dev-agent] building the web page"
(cd "${root}/adaetum/agent/web" && npm ci --no-audit --no-fund && npm run build)

echo "[dev-agent] building adaetum-agent ${version} for linux/${arch}"
mkdir -p "$(dirname "${output}")"
(cd "${root}/adaetum/agent" && CGO_ENABLED=0 GOOS=linux GOARCH="${arch}" go build -trimpath \
  -ldflags="-s -w -X main.agentVersion=${version}" -o "${output}" ./cmd/adaetum-agent)
chmod 0755 "${output}"
