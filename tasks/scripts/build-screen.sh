#!/usr/bin/env bash
# Build the program that shows the agent's page on a machine's own screen (adaetum/screen),
# for installer media and releases.
#
# Usage: build-screen.sh <amd64|arm64> <output-file>
#
# Needs Docker or Podman. The first build takes several minutes: it compiles the page engine.
set -euo pipefail

arch="${1:?architecture (amd64 or arm64) is required}"
output="${2:?output file is required}"
case "${arch}" in amd64|arm64) ;; *) echo "unsupported architecture: ${arch}" >&2; exit 1 ;; esac

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
runtime="$(command -v docker || command -v podman || true)"
[ -n "${runtime}" ] || { echo "Docker or Podman is required to build the screen program" >&2; exit 1; }

echo "[screen] building adaetum-screen for linux/${arch}"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
"${runtime}" build --platform "linux/${arch}" --output "type=local,dest=${work}" "${root}/adaetum/screen"
mkdir -p "$(dirname "${output}")"
install -m 0755 "${work}/adaetum-screen" "${output}"
