#!/usr/bin/env python3
"""Protect shared bootstrap helper ownership and security-sensitive behavior.

The control-pair library is the single owner for helpers whose implementation is
identical in both phases. Phase-specific helpers may intentionally differ in
mode handling, logging, and handoff policy, so this validator only rejects
byte-for-byte duplicates.
"""

from __future__ import annotations

import toolpath  # noqa: F401  (PATH for GUI git clients)

import re
import shlex
import subprocess
import sys
from pathlib import Path


REPOSITORY_ROOT = Path(__file__).resolve().parents[1]
PHASE_40 = REPOSITORY_ROOT / "ansible/ansible-scripts/bootstrap/Phase-40/run-phase40.sh"
PHASE_50 = REPOSITORY_ROOT / "ansible/ansible-scripts/bootstrap/Phase-50/run-phase50.sh"
PHASE_60 = REPOSITORY_ROOT / "ansible/ansible-scripts/bootstrap/Phase-60/run-phase60.sh"
PHASE_70 = REPOSITORY_ROOT / "ansible/ansible-scripts/bootstrap/Phase-70/run-phase70.sh"
PHASE_90 = REPOSITORY_ROOT / "ansible/ansible-scripts/bootstrap/Phase-90/run-phase90.sh"
SHARED_HELPERS = REPOSITORY_ROOT / "ansible/ansible-scripts/bootstrap/control-pair-common.sh"
FUNCTION_START = re.compile(
    r"^(?:(?:function)\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*\(\)\s*\{", re.MULTILINE
)


def functions(path: Path) -> dict[str, str]:
    """Return shell-function source keyed by name.

    Adaetum's bootstrap functions use balanced braces. This small parser also
    ignores braces inside quoted strings, which is enough for this structural
    repository check without executing any shell code.
    """
    source = path.read_text(encoding="utf-8")
    result: dict[str, str] = {}
    for match in FUNCTION_START.finditer(source):
        depth = 0
        quote: str | None = None
        index = match.end() - 1
        while index < len(source):
            character = source[index]
            line_start = source.rfind("\n", 0, index) + 1
            if (
                quote is None
                and character == "#"
                and source[line_start:index].strip() == ""
            ):
                next_line = source.find("\n", index)
                index = len(source) if next_line == -1 else next_line
                continue
            if quote:
                if character == "\\":
                    index += 1
                elif character == quote:
                    quote = None
            elif character in "'\"":
                quote = character
            elif character == "{":
                depth += 1
            elif character == "}":
                depth -= 1
                if depth == 0:
                    result[match.group(1)] = source[match.start() : index + 1]
                    break
            index += 1
        else:
            raise ValueError(f"{path}: could not find the end of {match.group(1)}")
    return result


def validate_service_address_helper() -> list[str]:
    """Reject headless-Service sentinels and use a ready endpoint instead."""
    source_path = shlex.quote(str(SHARED_HELPERS))
    script = rf'''
set -euo pipefail
source {source_path}

MOCK_CLUSTER_IP=10.43.0.12
MOCK_ENDPOINT_IP=10.42.0.8
mock_kubectl() {{
  if [[ " $* " == *" get svc "* ]]; then
    printf '%s' "${{MOCK_CLUSTER_IP}}"
  elif [[ " $* " == *" get endpoints "* ]]; then
    printf '%s' "${{MOCK_ENDPOINT_IP}}"
  else
    return 1
  fi
}}

[[ "$(bootstrap_service_address mock_kubectl gitea gitea-http)" == 10.43.0.12 ]]
MOCK_CLUSTER_IP=None
[[ "$(bootstrap_service_address mock_kubectl gitea gitea-http)" == 10.42.0.8 ]]
MOCK_CLUSTER_IP='<none>'
MOCK_ENDPOINT_IP=None
[[ -z "$(bootstrap_service_address mock_kubectl gitea gitea-http)" ]]
'''
    result = subprocess.run(
        ["bash", "-c", script],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"Service address helper behavior failed: {detail}"]


def validate_gitea_runner_token_mint() -> list[str]:
    """Require Gitea to mint the runner token after its pod is Ready."""
    source_path = shlex.quote(str(SHARED_HELPERS))
    script = rf'''
set -euo pipefail
source {source_path}

BOOTSTRAP_SECRET_DIR="$(mktemp -d)"
trap 'rm -rf "${{BOOTSTRAP_SECRET_DIR}}"' EXIT
kubectl_bin=mock_kubectl
MOCK_MODE=valid
find_ready_gitea_pod() {{ printf '%s' gitea-0; }}
mock_kubectl() {{
  case "${{MOCK_MODE}}" in
    valid) printf '%s\n%s\n' 'registration token:' '0123456789abcdef0123456789abcdef' ;;
    malformed) printf '%s\n' 'short' ;;
    failed) return 1 ;;
  esac
}}

token="$(mint_gitea_actions_runner_token)"
[[ "${{token}}" == 0123456789abcdef0123456789abcdef ]]
[[ "$(cat "${{BOOTSTRAP_SECRET_DIR}}/gitea_runner_token")" == "${{token}}" ]]
MOCK_MODE=malformed
if mint_gitea_actions_runner_token >/dev/null 2>&1; then
  echo 'malformed Gitea runner token was accepted' >&2
  exit 1
fi
MOCK_MODE=failed
if mint_gitea_actions_runner_token >/dev/null 2>&1; then
  echo 'failed Gitea token mint was accepted' >&2
  exit 1
fi
'''
    result = subprocess.run(
        ["bash", "-c", script],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
    )
    failures: list[str] = []
    if result.returncode != 0:
        detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
        failures.append(f"Gitea runner token mint behavior failed: {detail}")

    for path in (PHASE_40, REPOSITORY_ROOT / "ansible/playbooks/platform-bootstrap.yml"):
        if "gitea_runner_token" in path.read_text(encoding="utf-8"):
            failures.append(f"{path.relative_to(REPOSITORY_ROOT)} pre-generates Gitea's runner token")
    phase_50 = PHASE_50.read_text(encoding="utf-8")
    if 'gitea_runner_token_effective="$(mint_gitea_actions_runner_token)"' not in phase_50:
        failures.append("Phase 50 does not mint the runner registration token from Ready Gitea")
    return failures


def validate_push_mirror_helper() -> list[str]:
    """Prove OpenBao wins on rerun and the hook reads only its projection."""
    source_path = shlex.quote(str(SHARED_HELPERS))
    script = rf'''
set -euo pipefail
source {source_path}

openbao_token=bao-token
repo_root={shlex.quote(str(REPOSITORY_ROOT))}
kubectl_bin=mock_kubectl
OPENBAO_NAMESPACE=openbao
OPENBAO_POD=openbao-0
EXEC_VALIDATED=0

read_openbao_app_field() {{
  case "$2" in
    remote_url) printf '%s' 'https://github.com/example/recovery.git' ;;
    username) printf '%s' 'openbao-user' ;;
    token) printf '%s' 'openbao-token-value' ;;
  esac
}}
seed_openbao_app_fields() {{
  echo 'existing OpenBao push-mirror fields were unexpectedly reseeded' >&2
  return 1
}}
repo_url_is_github() {{ return 0; }}
github_token_looks_like_pat() {{ return 0; }}
find_ready_gitea_pod() {{ printf '%s' gitea-0; }}

mock_kubectl() {{
  if [[ " $* " == *" get crd externalsecrets.external-secrets.io "* ]]; then
    return 0
  fi
  if [[ " $* " == *" get deployment external-secrets "* && " $* " == *".status.conditions"* ]]; then
    printf '%s' True
    return 0
  fi
  if [[ " $* " == *" apply -f "*"push-mirror-external-secret.yaml"* ]]; then
    return 0
  fi
  if [[ " $* " == *" exec -i gitea-0 "* ]]; then
    [[ " $* " == *" EXPECTED_REPO_URL=https://github.com/example/recovery.git "* ]]
    [[ " $* " == *" EXPECTED_USERNAME=openbao-user "* ]]
    [[ " $* " != *"openbao-token-value"* ]]
    payload="$(cat)"
    grep -Fq 'credential_dir="/var/run/adaetum/push-mirror"' <<<"${{payload}}"
    grep -Fq 'cat "${{credential_dir}}/token"' <<<"${{payload}}"
    grep -Fq 'rm -f' <<<"${{payload}}"
    grep -Fq '.github-mirror.password' <<<"${{payload}}"
    EXEC_VALIDATED=1
    return 0
  fi
  if [[ " $* " == *" get secret gitea-push-mirror "* ]]; then
    return 0
  fi
  if [[ " $* " == *" get externalsecret gitea-push-mirror "* ]]; then
    if [[ " $* " == *" jsonpath="* ]]; then
      printf 'True\tReady\tOpenBao delivery ready'
    fi
    return 0
  fi
  if [[ " $* " == *" apply -f - "* ]]; then
    cat >/dev/null
    return 0
  fi
  echo "unexpected mock kubectl call: $*" >&2
  return 1
}}

configure_gitea_push_mirror_from_openbao \
  phase-test gitea-admin cluster \
  https://github.com/stale/recovery.git stale-user stale-token
[[ "${{EXEC_VALIDATED}}" == 1 ]]
'''
    result = subprocess.run(
        ["bash", "-c", script],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"Gitea push-mirror helper behavior failed: {detail}"]


def validate_external_secret_timeout() -> list[str]:
    """Prove a controller that never reports status cannot block boot forever."""
    source_path = shlex.quote(str(SHARED_HELPERS))
    script = rf'''
set -euo pipefail
source {source_path}

BOOTSTRAP_EXTERNAL_SECRET_TIMEOUT_SECONDS=1
BOOTSTRAP_EXTERNAL_SECRET_POLL_SECONDS=1
DIAGNOSTICS_CAPTURED=0

bootstrap_capture_external_secret_diagnostics() {{
  [[ "$5" == "secret-sync-timeout" ]]
  DIAGNOSTICS_CAPTURED=1
}}

mock_kubectl() {{
  if [[ " $* " == *" get externalsecret stalled "* ]]; then
    return 0
  fi
  if [[ " $* " == *" get secret stalled-target "* ]]; then
    return 1
  fi
  if [[ " $* " == *" get deployment external-secrets "* ]]; then
    return 0
  fi
  echo "unexpected mock kubectl call: $*" >&2
  return 1
}}

if bootstrap_wait_for_external_secret_delivery \
  mock_kubectl ansible stalled stalled-target stalled-component; then
  echo 'ExternalSecret without controller status unexpectedly passed' >&2
  exit 1
fi
[[ "${{DIAGNOSTICS_CAPTURED}}" == 1 ]]
'''
    result = subprocess.run(
        ["bash", "-c", script],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
        timeout=5,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"ExternalSecret timeout behavior failed: {detail}"]


def validate_external_secret_ready() -> list[str]:
    """Prove a stale source error can settle before delivery becomes ready."""
    source_path = shlex.quote(str(SHARED_HELPERS))
    script = rf'''
set -euo pipefail
source {source_path}

BOOTSTRAP_EXTERNAL_SECRET_TIMEOUT_SECONDS=1
BOOTSTRAP_EXTERNAL_SECRET_POLL_SECONDS=1
STATUS_FILE="$(mktemp)"
printf '%s' 0 >"${{STATUS_FILE}}"

mock_kubectl() {{
  if [[ " $* " == *" get secret ready-target "* ]]; then
    return 0
  fi
  if [[ " $* " == *" get externalsecret ready "* && " $* " == *" -o jsonpath="* ]]; then
    count="$(cat "${{STATUS_FILE}}")"
    count=$((count + 1))
    printf '%s' "${{count}}" >"${{STATUS_FILE}}"
    expected_jsonpath='{{range .status.conditions[?(@.type=="Ready")]}}{{.status}}{{"\t"}}{{.reason}}{{"\t"}}{{.message}}{{end}}'
    if [[ " $* " != *"${{expected_jsonpath}}"* ]]; then
      echo "unexpected Ready-condition JSONPath: $*" >&2
      return 1
    fi
    if [[ "${{count}}" == 1 ]]; then
      printf 'False\tSecretSyncedError\tsource not seeded yet'
    else
      printf 'True\tSecretSynced\tsecret synced'
    fi
    return 0
  fi
  if [[ " $* " == *" get externalsecret ready "* ]]; then
    return 0
  fi
  echo "unexpected mock kubectl call: $*" >&2
  return 1
}}

bootstrap_wait_for_external_secret_delivery \
  mock_kubectl ansible ready ready-target ready-component 2
[[ "$(cat "${{STATUS_FILE}}")" == 2 ]]
rm -f "${{STATUS_FILE}}"
'''
    result = subprocess.run(
        ["bash", "-c", script],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
        timeout=5,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"ExternalSecret ready behavior failed: {detail}"]


def validate_registry_secret_alias() -> list[str]:
    """Prove the bootstrap bridge authenticates pull and in-cluster push hosts."""
    source_path = shlex.quote(str(SHARED_HELPERS))
    script = "source " + source_path + r'''
set -euo pipefail
CAPTURE="$(mktemp)"

mock_kubectl() {
  if [[ " $* " == *" create secret docker-registry "* ]]; then
    printf '%s' '{"data":{".dockerconfigjson":"eyJhdXRocyI6eyJyZWdpc3RyeS5leGFtcGxlIjp7ImF1dGgiOiJkR1Z6ZERwMFpYTjAifX19"}}'
    return 0
  fi
  if [[ " $* " == *" apply -f - "* ]]; then
    cat >"${CAPTURE}"
    return 0
  fi
  echo "unexpected mock kubectl call: $*" >&2
  return 1
}

bootstrap_apply_registry_secret_with_push_alias \
  mock_kubectl ansible creds registry.example \
  gitea-http.gitea.svc.cluster.local:3000 user password

python3 - "${CAPTURE}" <<'PY'
import base64
import json
import pathlib
import sys

document = json.loads(pathlib.Path(sys.argv[1]).read_text())
config = json.loads(base64.b64decode(document["data"][".dockerconfigjson"]))
auths = config["auths"]
assert auths["registry.example"] == auths["gitea-http.gitea.svc.cluster.local:3000"]
PY
rm -f "${CAPTURE}"
'''
    result = subprocess.run(
        ["bash", "-c", script],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"Registry Secret push-host alias behavior failed: {detail}"]


def validate_csi_secret_timeout() -> list[str]:
    """Prove a missing CSI class cannot block the first boot indefinitely."""
    source_path = shlex.quote(str(SHARED_HELPERS))
    script = rf'''
set -euo pipefail
source {source_path}

BOOTSTRAP_CSI_SECRET_TIMEOUT_SECONDS=1
BOOTSTRAP_CSI_SECRET_POLL_SECONDS=1
DIAGNOSTICS_CAPTURED=0

bootstrap_capture_secret_delivery_foundation_diagnostics() {{
  [[ "$3" == "provider-class-missing" ]]
  DIAGNOSTICS_CAPTURED=1
}}

mock_kubectl() {{
  if [[ " $* " == *" get secretproviderclass missing-class "* ]]; then
    return 1
  fi
  echo "unexpected mock kubectl call: $*" >&2
  return 1
}}

if bootstrap_wait_for_csi_secret_delivery \
  mock_kubectl ansible missing-class stalled-component; then
  echo 'missing SecretProviderClass unexpectedly passed' >&2
  exit 1
fi
[[ "${{DIAGNOSTICS_CAPTURED}}" == 1 ]]
'''
    result = subprocess.run(
        ["bash", "-c", script],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
        timeout=5,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"CSI secret timeout behavior failed: {detail}"]


def validate_csi_mounted_status() -> list[str]:
    """Accept only a mounted CSI status for the active replacement pod."""
    source_path = shlex.quote(str(SHARED_HELPERS))
    script = rf'''
set -euo pipefail
source {source_path}

mock_kubectl() {{
  if [[ " $* " == *" get secretproviderclass mounted-class "* ]]; then
    return 0
  fi
  if [[ " $* " == *" get secretproviderclasspodstatus "* ]]; then
    [[ "$*" == *".status.secretProviderClassName"* ]]
    [[ "$*" == *".status.podName"* ]]
    [[ "$*" == *".status.mounted"* ]]
    printf '%s\n' \
      $'old-status\told-pod\ttrue' \
      $'pending-status\tlive-pod\tfalse' \
      $'mounted-status\tlive-pod\ttrue'
    return 0
  fi
  if [[ " $* " == *" get pod live-pod "* ]]; then
    printf '\tRunning'
    return 0
  fi
  if [[ " $* " == *" get pod old-pod "* ]]; then
    return 1
  fi
  echo "unexpected mock kubectl call: $*" >&2
  return 1
}}

result="$(bootstrap_wait_for_csi_secret_delivery \
  mock_kubectl ansible mounted-class mounted-component live-pod)"
[[ "${{result}}" == *$'mounted by mounted-status\tlive-pod'* ]]
[[ "${{result}}" != *"pending-status"* ]]
[[ "${{result}}" != *"old-status"* ]]
'''
    result = subprocess.run(
        ["bash", "-c", script],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
        timeout=5,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"CSI mounted-status behavior failed: {detail}"]


def validate_csi_stale_mount_event() -> list[str]:
    """Do not let an event retained for a replaced pod poison a new mount."""
    source_path = shlex.quote(str(SHARED_HELPERS))
    script = rf'''
set -euo pipefail
source {source_path}

BOOTSTRAP_CSI_SECRET_TIMEOUT_SECONDS=3
BOOTSTRAP_CSI_SECRET_POLL_SECONDS=1
STATUS_FILE="$(mktemp)"
printf '0' >"${{STATUS_FILE}}"

mock_kubectl() {{
  if [[ " $* " == *" get secretproviderclass mounted-class "* ]]; then
    return 0
  fi
  if [[ " $* " == *" get secretproviderclasspodstatus "* ]]; then
    STATUS_CALLS="$(cat "${{STATUS_FILE}}")"
    STATUS_CALLS=$((STATUS_CALLS + 1))
    printf '%s' "${{STATUS_CALLS}}" >"${{STATUS_FILE}}"
    printf 'old-status\told-pod\tfalse\n'
    if (( STATUS_CALLS > 1 )); then
      printf 'live-status\tlive-pod\ttrue\n'
    else
      printf 'live-status\tlive-pod\tfalse\n'
    fi
    return 0
  fi
  if [[ " $* " == *" get pod live-pod "* ]]; then
    printf '\tRunning'
    return 0
  fi
  if [[ " $* " == *" get pod old-pod "* ]]; then
    return 1
  fi
  if [[ " $* " == *" get events "* ]]; then
    printf '%s\n' \
      $'2026-07-21T22:28:21Z\tFailedMount\told-pod\told secret was missing' \
      $'2026-07-21T22:28:22Z\tFailedMount\tlive-pod\tsecret was not written yet'
    return 0
  fi
  echo "unexpected mock kubectl call: $*" >&2
  return 1
}}

result="$(bootstrap_wait_for_csi_secret_delivery \
  mock_kubectl apprise mounted-class apprise)"
[[ "${{result}}" == *$'mounted by live-status\tlive-pod'* ]]
[[ "${{result}}" != *"terminal mount failure"* ]]
rm -f "${{STATUS_FILE}}"
'''
    result = subprocess.run(
        ["bash", "-c", script],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
        timeout=5,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"CSI stale-event behavior failed: {detail}"]


def validate_secret_foundation_ready() -> list[str]:
    """Exercise the successful status contract used by Phases 60 and 70."""
    source_path = shlex.quote(str(SHARED_HELPERS))
    script = rf'''
set -euo pipefail
source {source_path}

mock_kubectl() {{
  if [[ " $* " == *" -n argocd get application "* && " $* " == *".status.sync.status"* ]]; then
    printf '%s' Synced
    return 0
  fi
  if [[ " $* " == *" -n argocd get application "* && " $* " == *".status.health.status"* ]]; then
    printf '%s' Healthy
    return 0
  fi
  if [[ " $* " == *" get crd "* ]]; then
    return 0
  fi
  if [[ " $* " == *" get clustersecretstore openbao "* ]]; then
    printf '%s' True
    return 0
  fi
  echo "unexpected mock kubectl call: $*" >&2
  return 1
}}

bootstrap_wait_for_secret_delivery_foundation mock_kubectl test-foundation
'''
    result = subprocess.run(
        ["bash", "-c", script],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
        timeout=5,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"Secret-delivery foundation readiness behavior failed: {detail}"]


def validate_phase70_realization_gate() -> list[str]:
    """Keep the post-handoff proof strict, bounded, and non-restarting."""
    phase_60 = PHASE_60.read_text(encoding="utf-8")
    phase_70 = PHASE_70.read_text(encoding="utf-8")
    failures: list[str] = []

    for required in (
        "require_gitea_service_contract()",
        'get service "${GITEA_INTERNAL_SERVICE_NAME}"',
        'get endpoints "${GITEA_INTERNAL_SERVICE_NAME}"',
        "Gitea service discovery does not resolve to a ready registry endpoint",
        "ensure_gitea_registry_bootstrap_path()",
        "wait_for_gitea_registry_bootstrap_path()",
        "wait_for_gitea_gitops_settle()",
        "discover_gitea_registry_token_service_host",
        '--resolve "${canonical_host}:80:${bootstrap_ip}"',
        '"http://${canonical_host}/v2/"',
        'ensure_gitea_runtime_host_aliases "${registry_token_service_host}"',
        "registry-token-preflight",
        "backoffLimit: 4",
        '/busybox/wget -q -O /dev/null -T 10 http://${registry_token_service_host}/api/healthz',
        "status.conditions[?(@.type==\"Failed\")].status",
        'if [[ "${failed}" == "True" ]]; then',
        "Kaniko Job is missing the required",
    ):
        if required not in phase_60:
            failures.append(
                f"Phase 60 Gitea service preflight contract missing: {required}"
            )

    realization_start = phase_60.find(
        'echo "[phase60] running realization checks'
    )
    bootstrap_path = phase_60.find(
        '"failed establishing internal Gitea registry bootstrap path"',
        realization_start,
    )
    gitops_settle = phase_60.find(
        '"Gitea GitOps application did not settle after handoff"',
        realization_start,
    )
    golden_path = phase_60.find(
        "require_gitea_golden_path",
        gitops_settle,
    )
    service_contract = phase_60.find(
        '"Gitea service discovery does not resolve to a ready registry endpoint"',
        realization_start,
    )
    image_publish = phase_60.find(
        '"failed publishing ansible-runner image to Gitea registry"',
        realization_start,
    )
    if (
        realization_start < 0
        or gitops_settle < 0
        or golden_path < 0
        or service_contract < 0
        or bootstrap_path < 0
        or image_publish < 0
        or not (
            gitops_settle
            < golden_path
            < service_contract
            < bootstrap_path
            < image_publish
        )
    ):
        failures.append(
            "Phase 60 must wait for the adopted Gitea Application, prove its "
            "rollout and Service, then establish the registry path before "
            "publishing ansible-runner during realization"
        )

    phase_60_functions = functions(PHASE_60)
    gitops_settle_helper = phase_60_functions.get("wait_for_gitea_gitops_settle")
    gitops_fingerprint_helper = phase_60_functions.get("gitops_progress_fingerprint")
    gitea_crashloop_helper = phase_60_functions.get("gitea_crashloop_failure")
    gitea_restart_observation_helper = phase_60_functions.get(
        "gitea_container_restart_observation"
    )
    gitea_deployment_ready_helper = phase_60_functions.get("gitea_deployment_ready")
    registry_wait_helper = phase_60_functions.get(
        "wait_for_gitea_registry_bootstrap_path"
    )
    if gitops_settle_helper and not gitops_fingerprint_helper:
        failures.append("Phase 60 GitOps wait must define gitops_progress_fingerprint")
    if (
        gitops_settle_helper
        and gitops_fingerprint_helper
        and gitea_crashloop_helper
        and gitea_restart_observation_helper
        and gitea_deployment_ready_helper
    ):
        wait_helpers = (
            gitops_fingerprint_helper
            + "\n"
            + gitea_restart_observation_helper
            + "\n"
            + gitea_crashloop_helper
            + "\n"
            + gitea_deployment_ready_helper
            + "\n"
            + gitops_settle_helper
        )
        script = wait_helpers + r'''
set -euo pipefail
kubectl_bin=mock_kubectl
PHASE60_GITEA_GITOPS_SETTLE_TIMEOUT_SECONDS=30
DEBUG_REASON=""
STATE_FILE="$(mktemp)"
printf '%s' 0 >"${STATE_FILE}"

mock_kubectl() {
  local field="${*: -1}"
  if [[ "$*" == *"restartCount"* ]]; then
    return 0
  elif [[ "$*" == *"spec.replicas"* ]]; then
    printf '1/1/1/1/1/1'
    return 0
  elif [[ "$*" == *"get pods"* || "$*" == *"get deployment gitea"* ]]; then
    printf 'steady'
    return 0
  fi
  local call_count=""
  local observation=""
  local state=""
  if [[ "${field}" == "jsonpath={.status.sync.status}/"* ]]; then
    printf 'stable-app-fingerprint'
    return 0
  fi
  call_count="$(cat "${STATE_FILE}")"
  if [[ "${field}" == "jsonpath={.status.sync.status}" ]]; then
    call_count=$((call_count + 1))
    printf '%s' "${call_count}" >"${STATE_FILE}"
  fi
  observation="${call_count}"
  case "${observation}" in
    0) state="Synced Healthy Succeeded" ;;
    1) state="OutOfSync Progressing Running" ;;
    *) state="Synced Healthy Succeeded" ;;
  esac
  if [[ "${field}" == *"sync.status"* ]]; then
    printf '%s' "${state%% *}"
  elif [[ "${field}" == *"health.status"* ]]; then
    state="${state#* }"
    printf '%s' "${state%% *}"
  elif [[ "${field}" == *"operationState.phase"* ]]; then
    printf '%s' "${state##* }"
  else
    return 1
  fi
}

sleep() { :; }
gitea_debug_dump() { DEBUG_REASON="$1"; }

wait_for_gitea_gitops_settle
[[ "$(cat "${STATE_FILE}")" -ge 3 ]]
[[ -z "${DEBUG_REASON}" ]]
rm -f "${STATE_FILE}"
'''
        result = subprocess.run(
            ["bash", "-c", script],
            cwd=REPOSITORY_ROOT,
            text=True,
            capture_output=True,
            check=False,
            timeout=5,
        )
        if result.returncode != 0:
            detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
            failures.append(f"Gitea GitOps settle behavior failed: {detail}")

        # Only Gitea's own rollout milestones should keep a slow install moving.
        stuck = wait_helpers + r'''
set -euo pipefail
kubectl_bin=mock_kubectl
PHASE60_GITEA_GITOPS_SETTLE_TIMEOUT_SECONDS=20
PHASE60_GITEA_GITOPS_MAX_SECONDS=1000
DEBUG_REASON=""
mock_kubectl() {
  local field="${*: -1}"
  if [[ "$*" == *"restartCount"* ]]; then return 0; fi
  if [[ "$*" == *"spec.replicas"* ]]; then printf '1/1/1/1/1/1'; return 0
  elif [[ "$*" == *"get pods"* || "$*" == *"get deployment gitea"* || "${field}" == "jsonpath={.status.sync.status}/"* ]]; then
    printf steady
  elif [[ "${field}" == "jsonpath={.status.sync.status}" ]]; then printf Synced
  elif [[ "${field}" == "jsonpath={.status.health.status}" ]]; then printf Progressing
  elif [[ "${field}" == "jsonpath={.status.operationState.phase}" ]]; then printf Succeeded
  else return 1
  fi
}
sleep() { :; }
gitea_debug_dump() { DEBUG_REASON="$1"; }
if wait_for_gitea_gitops_settle 2>/dev/null; then exit 1; fi
[[ "${DEBUG_REASON}" == "gitops-application-stalled" ]]
'''
        moving = wait_helpers + r'''
set -euo pipefail
kubectl_bin=mock_kubectl
PHASE60_GITEA_GITOPS_SETTLE_TIMEOUT_SECONDS=20
PHASE60_GITEA_GITOPS_MAX_SECONDS=1000
DEBUG_REASON=""
COUNTER="$(mktemp)"
printf 0 >"${COUNTER}"
bump() { printf '%s' $(( $(cat "${COUNTER}") + 1 )) >"${COUNTER}"; cat "${COUNTER}"; }
mock_kubectl() {
  local field="${*: -1}"
  if [[ "$*" == *"restartCount"* ]]; then return 0; fi
  if [[ "$*" == *"spec.replicas"* ]]; then printf '1/1/1/1/1/1'; return 0
  elif [[ "$*" == *"get pods"* ]]; then printf steady
  elif [[ "$*" == *"get deployment gitea"* ]]; then bump
  elif [[ "${field}" == "jsonpath={.status.sync.status}/"* ]]; then printf stable-app-fingerprint
  elif [[ "${field}" == "jsonpath={.status.sync.status}" ]]; then printf Synced
  elif [[ "${field}" == "jsonpath={.status.health.status}" ]]; then
    # The Gitea Deployment state continues changing past the idle window.
    if (( $(cat "${COUNTER}") > 5 )); then printf Healthy; else printf Progressing; fi
  elif [[ "${field}" == "jsonpath={.status.operationState.phase}" ]]; then printf Succeeded
  else return 1
  fi
}
sleep() { :; }
gitea_debug_dump() { DEBUG_REASON="$1"; }
wait_for_gitea_gitops_settle >/dev/null
[[ -z "${DEBUG_REASON}" ]]
'''
        crashloop = wait_helpers + r'''
set -euo pipefail
kubectl_bin=mock_kubectl
PHASE60_GITEA_GITOPS_SETTLE_TIMEOUT_SECONDS=1000
DEBUG_REASON=""
mock_kubectl() {
  local field="${*: -1}"
  if [[ "$*" == *"restartCount"* ]]; then
    printf 'gitea-abc|gitea|3|false|CrashLoopBackOff|Error\n'
  elif [[ "$*" == *"spec.replicas"* ]]; then
    printf '1/1/1/1/1/1'
    return 0
  elif [[ "$*" == *"get pods"* || "$*" == *"get deployment gitea"* || "${field}" == "jsonpath={.status.sync.status}/"* ]]; then
    printf steady
  elif [[ "${field}" == "jsonpath={.status.sync.status}" ]]; then printf Synced
  elif [[ "${field}" == "jsonpath={.status.health.status}" ]]; then printf Progressing
  elif [[ "${field}" == "jsonpath={.status.operationState.phase}" ]]; then printf Succeeded
  else return 1
  fi
}
sleep() { :; }
gitea_debug_dump() { DEBUG_REASON="$1"; }
if wait_for_gitea_gitops_settle >/dev/null 2>&1; then exit 1; fi
[[ "${DEBUG_REASON}" == "gitops-gitea-crashloop" ]]
'''
        unknown = wait_helpers + r'''
set -euo pipefail
kubectl_bin=mock_kubectl
PHASE60_GITEA_GITOPS_SETTLE_TIMEOUT_SECONDS=20
DEBUG_REASON=""
mock_kubectl() {
  local field="${*: -1}"
  if [[ "$*" == *"restartCount"* ]]; then return 0
  elif [[ "$*" == *"spec.replicas"* ]]; then printf '1/1/1/1/1/1'; return 0
  elif [[ "$*" == *"get deployment gitea"* ]]; then return 1
  elif [[ "$*" == *"get pods"* || "${field}" == "jsonpath={.status.sync.status}/"* ]]; then printf steady
  elif [[ "${field}" == "jsonpath={.status.sync.status}" ]]; then printf Synced
  elif [[ "${field}" == "jsonpath={.status.health.status}" ]]; then printf Progressing
  elif [[ "${field}" == "jsonpath={.status.operationState.phase}" ]]; then printf Succeeded
  else return 1
  fi
}
sleep() { :; }
gitea_debug_dump() { DEBUG_REASON="$1"; }
if wait_for_gitea_gitops_settle 2>/dev/null; then exit 1; fi
[[ "${DEBUG_REASON}" == "gitops-observation-unavailable" ]]
'''
        for name, case_script in (
            ("stuck", stuck),
            ("moving", moving),
            ("crashloop", crashloop),
            ("unobservable", unknown),
        ):
            case_result = subprocess.run(
                ["bash", "-c", case_script],
                cwd=REPOSITORY_ROOT,
                text=True,
                capture_output=True,
                check=False,
                timeout=10,
            )
            if case_result.returncode != 0:
                detail = case_result.stderr.strip() or case_result.stdout.strip() or "assertion failed"
                failures.append(f"Gitea GitOps wait ({name} install) behaved wrongly: {detail}")

    if registry_wait_helper:
        script = registry_wait_helper + r'''
set -euo pipefail
PHASE60_GITEA_REGISTRY_ATTEMPTS=3
PHASE60_GITEA_REGISTRY_RETRY_DELAY=0
ATTEMPTS=0
DEBUG_REASON=""

ensure_gitea_registry_bootstrap_path() {
  ATTEMPTS=$((ATTEMPTS + 1))
  [[ "${ATTEMPTS}" -ge 3 ]]
}
sleep() { :; }
gitea_debug_dump() { DEBUG_REASON="$1"; }

wait_for_gitea_registry_bootstrap_path
[[ "${ATTEMPTS}" == 3 ]]
[[ -z "${DEBUG_REASON}" ]]
'''
        result = subprocess.run(
            ["bash", "-c", script],
            cwd=REPOSITORY_ROOT,
            text=True,
            capture_output=True,
            check=False,
            timeout=5,
        )
        if result.returncode != 0:
            detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
            failures.append(f"Gitea registry convergence behavior failed: {detail}")

    for required in (
        "PHASE60_WARNING_ONLY=0",
        'PHASE60_GITEA_ROLLOUT_TIMEOUT="${PHASE70_GITEA_ROLLOUT_TIMEOUT:-120s}"',
        'PHASE60_GITEA_GITOPS_SETTLE_TIMEOUT_SECONDS="${PHASE70_GITEA_GITOPS_SETTLE_TIMEOUT_SECONDS:-180}"',
        'PHASE60_GITEA_GITOPS_MAX_SECONDS="${PHASE70_GITEA_GITOPS_MAX_SECONDS:-1800}"',
        "PHASE60_GITEA_ROLLOUT_ATTEMPTS=1",
        "PHASE60_GITEA_ROLLOUT_RESTART_ON_FAIL=0",
        "GitOps handoff verification failed; stopping before realization checks",
        "verify_secret_delivery_foundation_phase70",
        "secret-delivery foundation failed; stopping before workload realization checks",
        "GitOps realization checks failed; stopping before secret-delivery reconciliation",
        'run_phase70_step "run post-bootstrap healthcheck"',
        'registry_host="${runner_image%%/*}"',
        "ansible-cluster-config does not declare ANSIBLE_RUNNER_IMAGE",
        "capture_ansible_runner_image_diagnostics_phase70",
        "Argo CD ansible-runner source:",
        "ansible-cluster-config ANSIBLE_RUNNER_IMAGE=",
        "live ansible-runner deployment image=",
    ):
        if required not in phase_70:
            failures.append(f"Phase 70 realization gate contract missing: {required}")

    runner_diagnostics = phase_70.find(
        "capture_ansible_runner_image_diagnostics_phase70()"
    )
    runner_rollout_failure = phase_70.find(
        "if (( rollout_rc != 0 )); then",
        runner_diagnostics,
    )
    if (
        runner_diagnostics < 0
        or runner_rollout_failure < 0
        or phase_70.find(
            "capture_ansible_runner_image_diagnostics_phase70",
            runner_rollout_failure,
        )
        < 0
    ):
        failures.append(
            "Phase 70 must capture runner image and Argo CD source state after a failed rollout"
        )

    alpha_host_label = "cluster-" + "duck"
    if alpha_host_label in phase_70:
        failures.append("Phase 70 contains an alpha hostname")

    foundation_gate = phase_70.find(
        'run_phase70_step "verify secret-delivery foundation"'
    )
    realization_gate = phase_70.find(
        'run_phase70_step "run GitOps realization checks"'
    )
    if foundation_gate < 0 or realization_gate < 0 or foundation_gate > realization_gate:
        failures.append(
            "Phase 70 must prove the secret-delivery foundation before workload realization"
        )

    runner_reconcile = phase_70.find(
        'run_phase70_step "reconcile ansible-runner"'
    )
    final_healthcheck = phase_70.find(
        'run_phase70_step "run post-bootstrap healthcheck"'
    )
    if (
        runner_reconcile < 0
        or final_healthcheck < 0
        or runner_reconcile > final_healthcheck
    ):
        failures.append(
            "Phase 70 must run the strict post-bootstrap healthcheck after realization"
        )

    phase_70_functions = functions(PHASE_70)
    # Reproduce a successful build followed by a divergent GitOps rollout.
    # Missing API evidence must not replace the original failure or leak inputs.
    snapshot = phase_70_functions["capture_ansible_runner_image_diagnostics_phase70"]
    result = subprocess.run(
        ["bash", "-c", snapshot + r'''
set -eu
BOOTSTRAP_SECRET_DIR=/unused
PHASE70_LOG_FILE=phase70.log
kubectl_bin=mock_kubectl
read_secret_file() { echo local.invalid/team/ansible-runner:build-1234; }
bootstrap_diag_record() { echo "$@"; }
mock_kubectl() {
  case "$*" in
    *repoURL*|*"get secret "*) echo SENTINEL ;;
    *"get configmap "*) echo git.invalid/team/ansible-runner:build-5678 ;;
    *"get deployment "*) echo local.invalid/team/ansible-runner:build-1234 ;;
    *"get application "*) echo resolved=abcd ;;
    *) return 1 ;;
  esac
}
capture_ansible_runner_image_diagnostics_phase70 before-restart
mock_kubectl() { return 1; }
capture_ansible_runner_image_diagnostics_phase70 rollout-failed
read_secret_file() { echo https://user:SENTINEL@host/team/ansible-runner:build-1234; }
capture_ansible_runner_image_diagnostics_phase70 before-pull-secret
'''],
        text=True, capture_output=True, timeout=5,
    )
    if (result.returncode or "SENTINEL" in result.stdout + result.stderr
            or "checkpoint=before-restart state=mismatch" not in result.stdout
            or "resolved=abcd" not in result.stdout
            or "checkpoint=rollout-failed state=incomplete" not in result.stdout):
        failures.append("Phase 70 runner image drift, unavailable API or redaction regression")
    secret_delivery_gate = phase_70_functions.get(
        "verify_openbao_secret_delivery_phase70"
    )
    if secret_delivery_gate:
        script = secret_delivery_gate + r'''
set -euo pipefail
kubectl_bin=mock_kubectl
CALLS=0

bootstrap_wait_for_csi_secret_delivery() {
  CALLS=$((CALLS + 1))
  return 1
}
bootstrap_wait_for_external_secret_delivery() {
  CALLS=$((CALLS + 1))
  return 0
}

if verify_openbao_secret_delivery_phase70; then
  echo "failed first consumer unexpectedly passed" >&2
  exit 1
fi
[[ "${CALLS}" == 1 ]]
'''
        result = subprocess.run(
            ["bash", "-c", script],
            cwd=REPOSITORY_ROOT,
            text=True,
            capture_output=True,
            check=False,
            timeout=5,
        )
        if result.returncode != 0:
            detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
            failures.append(f"Phase 70 secret-delivery fail-fast behavior failed: {detail}")

    service_check = phase_60_functions.get("require_gitea_service_contract")
    if service_check:
        script = service_check + r'''
set -euo pipefail
kubectl_bin=mock_kubectl
GITEA_INTERNAL_SERVICE_NAME=gitea-http
MOCK_STATE=healthy
DEBUG_REASON=""

gitea_debug_dump() {
  DEBUG_REASON="$1"
}

mock_kubectl() {
  if [[ " $* " == *" get service gitea-http "* ]]; then
    if [[ "${MOCK_STATE}" == "missing" ]]; then
      return 1
    fi
    if [[ "$*" == *".spec.clusterIP"* ]]; then
      # The pinned Gitea chart uses a valid headless Service.
      printf '%s' 'None'
    elif [[ "$*" == *".spec.ports"* ]]; then
      printf '%s' '3000 '
    fi
    return 0
  fi
  if [[ " $* " == *" get endpoints gitea-http "* ]]; then
    if [[ "${MOCK_STATE}" == "no-endpoint" ]]; then
      return 0
    fi
    printf '%s' '10.42.148.10 '
    return 0
  fi
  echo "unexpected mock kubectl call: $*" >&2
  return 1
}

require_gitea_service_contract

MOCK_STATE=missing
if require_gitea_service_contract; then
  echo 'missing Gitea Service unexpectedly passed' >&2
  exit 1
fi
[[ "${DEBUG_REASON}" == "service-missing" ]]

MOCK_STATE=no-endpoint
DEBUG_REASON=""
if require_gitea_service_contract; then
  echo 'Gitea Service without a ready endpoint unexpectedly passed' >&2
  exit 1
fi
[[ "${DEBUG_REASON}" == "service-has-no-ready-endpoint" ]]
'''
        result = subprocess.run(
            ["bash", "-c", script],
            cwd=REPOSITORY_ROOT,
            text=True,
            capture_output=True,
            check=False,
        )
        if result.returncode != 0:
            detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
            failures.append(f"Gitea service preflight behavior failed: {detail}")

    phase_70_path = (
        REPOSITORY_ROOT
        / "ansible/ansible-scripts/bootstrap/Phase-70/run-phase70.sh"
    )
    phase_70_functions = functions(phase_70_path)
    pull_secret_helper = phase_70_functions.get("ensure_ansible_runner_pull_secret_phase70")
    if pull_secret_helper:
        script = pull_secret_helper + r'''
set -euo pipefail
kubectl_bin=mock_kubectl
SEEDED=0
REFRESHED=0

mock_kubectl() {
  if [[ " $* " == *" get configmap ansible-cluster-config "* ]]; then
    printf '%s' 'registry.example.test/gitea-admin/ansible-runner:latest'
    return 0
  fi
  echo "unexpected mock kubectl call: $*" >&2
  return 1
}

read_phase70_bootstrap_field() {
  case "$1" in
    argocd_repo_username) printf '%s' gitea-admin ;;
    gitea_git_token) printf '%s' registry-token ;;
  esac
}

ansible_runner_registry_host_push() {
  printf '%s' gitea-http.gitea.svc.cluster.local:3000
}

seed_openbao_app_fields() {
  [[ " $* " == *" host=registry.example.test "* ]]
  [[ " $* " == *" push_host=gitea-http.gitea.svc.cluster.local:3000 "* ]]
  [[ " $* " != *"cluster-"*"duck"* ]]
  SEEDED=1
}

bootstrap_request_external_secret_refresh() { REFRESHED=1; }
bootstrap_wait_for_external_secret_delivery() { return 0; }

ensure_ansible_runner_pull_secret_phase70 openbao-token
[[ "${SEEDED}" == 1 ]]
[[ "${REFRESHED}" == 1 ]]
'''
        result = subprocess.run(
            ["bash", "-c", script],
            cwd=REPOSITORY_ROOT,
            text=True,
            capture_output=True,
            check=False,
        )
        if result.returncode != 0:
            detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
            failures.append(f"Phase 70 registry host derivation failed: {detail}")

    return failures


def validate_phase50_gitea_postgresql_handoff() -> list[str]:
    """Keep chart credential adoption after Gitea readiness and before exit."""
    phase_50 = PHASE_50.read_text(encoding="utf-8")
    bootstrap_start = phase_50.find(
        'echo "[phase50] bootstrapping Gitea through Argo CD before repo handoff"'
    )
    golden_path = phase_50.find("  require_gitea_golden_path", bootstrap_start)
    adoption = phase_50.find(
        "bootstrap_adopt_gitea_postgresql_credentials", golden_path
    )
    install_exit = phase_50.find(
        'if [[ "${PHASE50_MODE}" == "install" ]]', adoption
    )
    if (
        bootstrap_start < 0
        or golden_path < 0
        or adoption < 0
        or install_exit < 0
        or not bootstrap_start < golden_path < adoption < install_exit
    ):
        return [
            "Phase 50 must adopt chart-generated Gitea PostgreSQL credentials "
            "after proving Gitea ready and before completing install mode"
        ]
    return []


def validate_phase50_gitea_service_probe() -> list[str]:
    """Exercise service-path probing across transient Gitea pod replacement."""
    phase_50_functions = functions(PHASE_50)
    required = (
        "require_gitea_golden_path",
        "fail_local_requirement",
        "run_or_fail",
    )
    if any(name not in phase_50_functions for name in required):
        return ["Phase 50 is missing the Gitea service-probe helpers"]

    implementation = "\n".join(phase_50_functions[name] for name in required)
    fixture = r'''
set -euo pipefail
PHASE50_GITEA_ROLLOUT_TIMEOUT=10s
PHASE50_GITEA_ROLLOUT_ATTEMPTS=1
PHASE50_GITEA_PROGRESS_DEADLINE_SECONDS=30
PHASE50_GITEA_SERVICE_PROBE_TIMEOUT_SECONDS=15
PHASE50_WARNING_ONLY=0
PHASE50_MODE=install
BOOTSTRAP_DIAG_LOG_PATH=/dev/null
# Two different domains, as on a real cluster: the operator's own, and that of Services.
CLUSTER_LOCAL_DOMAIN=operator.local
KUBE_SERVICE_SUFFIX=svc.cluster.local
GITEA_INTERNAL_SERVICE_NAME=gitea-http
kubectl_bin=mock_kubectl
COUNT_FILE="$(mktemp)"
trap 'rm -f "$COUNT_FILE"' EXIT
bootstrap_diag_record() { :; }
bootstrap_diag_step() { :; }
bootstrap_diag_classify_failure_kind() { echo unknown; }
run_or_fail() { shift; "$@"; }
wait_for_gitea_rollout() { return 0; }
mock_kubectl() {
  case "$*" in
    *'get deployment gitea') return 0 ;;
    *'patch deployment gitea'*) return 0 ;;
    *'get endpoints gitea-http'*) echo '10.42.0.9'; return 0 ;;
    *'exec deployment/gitea'*)
      COUNT="$(cat "$COUNT_FILE")"
      COUNT=$((COUNT+1))
      printf '%s' "$COUNT" > "$COUNT_FILE"
      [[ "$*" == *'gitea-http.gitea.svc.cluster.local'* ]] || return 44
      # A reschedule interrupts two exec streams; the next deployment exec
      # resolves against the replacement pod and reaches the stable Service.
      if (( COUNT < 3 )); then echo 'pod replaced during exec'; return 1; fi
      return 0
      ;;
    *'get service gitea-http'*|*'get endpointslices '*|*'get pods '*|*'get events '*)
      return 0
      ;;
    *'get deployment gitea -o wide'*) return 0 ;;
    *) echo "unexpected kubectl call: $*" >&2; return 90 ;;
  esac
}
require_gitea_golden_path
[[ "$(cat "$COUNT_FILE")" == 3 ]]
'''
    result = subprocess.run(
        ["bash", "-c", implementation + fixture],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        timeout=20,
        check=False,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"Phase 50 Gitea service probe did not recover from pod churn: {detail}"]


def validate_gitea_asset_probe() -> list[str]:
    """Keep the UI gate on a stable Gitea asset instead of a built bundle name."""
    failures: list[str] = []
    stable_asset = "/assets/img/logo.svg"
    removed_bundle = "/assets/js/index.js"
    for phase_name, path in (("Phase 50", PHASE_50), ("Phase 60", PHASE_60)):
        source = path.read_text(encoding="utf-8")
        if stable_asset not in source:
            failures.append(f"{phase_name} Gitea UI probe must request {stable_asset}")
        if removed_bundle in source:
            failures.append(
                f"{phase_name} Gitea UI probe must not depend on removed bundle {removed_bundle}"
            )
    return failures


def validate_registry_token_service_discovery() -> list[str]:
    """Prove registry discovery uses canonical identity over the Service bridge."""
    discovery = functions(PHASE_60).get("discover_gitea_registry_token_service_host", "")
    parser_dir = shlex.quote(str(PHASE_60.parent.parent))
    script = rf'''
set -euo pipefail
script_dir={parser_dir}
GITEA_CANONICAL_URL=http://gitea.example.test.local/
GITEA_INTERNAL_SERVICE_HOST=gitea-http.gitea.svc.cluster.local:3000
gitea_service_cluster_ip() {{ printf '%s' '10.43.53.138'; }}
curl() {{
  if [[ " $* " == *" --resolve gitea.example.test.local:80:10.43.53.138 "* ]] && \
     [[ " $* " == *" http://gitea.example.test.local/v2/ "* ]]; then
    printf '%s\r\n' \
      'HTTP/1.1 401 Unauthorized' \
      'Www-Authenticate: Bearer realm="http://gitea.example.test.local/v2/token",service="container_registry"'
  else
    printf '%s\r\n' \
      'HTTP/1.1 401 Unauthorized' \
      'Www-Authenticate: Bearer realm="http://wrong-bootstrap-path.invalid/v2/token",service="container_registry"'
  fi
}}
{discovery}
actual="$(discover_gitea_registry_token_service_host)"
if [[ "${{actual}}" != "gitea.example.test.local" ]]; then
  echo "unexpected discovered host: ${{actual:-<empty>}}" >&2
  exit 1
fi
'''
    result = subprocess.run(
        ["bash", "-c", script],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"Gitea registry token-service discovery failed: {detail}"]


def validate_rancher_origin_settle() -> list[str]:
    """Prove Rancher's origin gate tolerates endpoint handoff propagation."""
    failures: list[str] = []
    for phase, path in (("50", PHASE_50), ("60", PHASE_60)):
        implementation = functions(path).get("require_rancher_origin_ready")
        if not implementation:
            failures.append(f"Phase {phase} is missing require_rancher_origin_ready")
            continue
        fixture = r'''
set -euo pipefail
kubectl_bin=mock_kubectl
__PREFIX___RANCHER_ROLLOUT_TIMEOUT=1s
__PREFIX___RANCHER_ORIGIN_HEALTH_ATTEMPTS=2
__PREFIX___RANCHER_ORIGIN_HEALTH_DELAY=0
STATUS_FILE="$(mktemp)"
printf '%s' 0 >"${STATUS_FILE}"

mock_kubectl() {
  if [[ " $* " == *" get namespace cattle-system "* ]] \
    || [[ " $* " == *" get deployment rancher "* ]] \
    || [[ " $* " == *" rollout status deployment/rancher "* ]]; then
    return 0
  fi
  if [[ " $* " == *" get endpoints rancher "* ]]; then
    printf '%s' 10.42.0.10
    return 0
  fi
  if [[ " $* " == *" get svc rancher "* ]]; then
    printf '%s' 10.43.0.10
    return 0
  fi
  echo "unexpected mock kubectl call: $*" >&2
  return 1
}

tune_rancher_deployment() { return 0; }
rancher_debug_dump() { return 0; }
fail_local_requirement() { echo "$*" >&2; return 1; }
sleep() { return 0; }
curl() {
  count="$(cat "${STATUS_FILE}")"
  count=$((count + 1))
  printf '%s' "${count}" >"${STATUS_FILE}"
  if [[ "${count}" == 1 ]]; then
    printf '%s' 000
  else
    printf '%s' 200
  fi
}

require_rancher_origin_ready
[[ "$(cat "${STATUS_FILE}")" == 2 ]]
rm -f "${STATUS_FILE}"
'''.replace("__PREFIX__", f"PHASE{phase}")
        result = subprocess.run(
            ["bash", "-c", implementation + fixture],
            cwd=REPOSITORY_ROOT,
            text=True,
            capture_output=True,
            check=False,
        )
        if result.returncode != 0:
            detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
            failures.append(f"Phase {phase} Rancher origin settle behavior failed: {detail}")
    return failures


def validate_secret_foundation_handoff() -> list[str]:
    """Keep the named first-boot ApplicationSet until the done boundary."""
    phase_60 = PHASE_60.read_text(encoding="utf-8")
    phase_50 = PHASE_50.read_text(encoding="utf-8")
    phase_40 = PHASE_40.read_text(encoding="utf-8")
    shared_helpers = SHARED_HELPERS.read_text(encoding="utf-8")
    finish = (
        REPOSITORY_ROOT / "ansible/ansible-scripts/bootstrap/finish-first-boot.sh"
    ).read_text(encoding="utf-8")
    failures: list[str] = []
    for required in (
        "applicationset-foundation.yaml",
        "bootstrap_wait_for_secret_delivery_foundation",
        "get applicationset apps",
        "preserving its generator while checking foundation readiness",
    ):
        if required not in phase_60:
            failures.append(f"Phase 60 secret-foundation handoff missing: {required}")
    foundation_apply = phase_60.find(
        'apply_secret_delivery_foundation_bridge "${rendered_dir}/applicationset-foundation.yaml"'
    )
    held_apply = phase_60.find('apply -f "${rendered_dir}/app-of-apps-held.yaml"')
    firstboot_apply = phase_60.find(
        'apply -f "${rendered_dir}/applicationset-firstboot.yaml"'
    )
    if (
        foundation_apply < 0
        or held_apply < 0
        or firstboot_apply < 0
        or foundation_apply > held_apply
        or held_apply > firstboot_apply
    ):
        failures.append(
            "Phase 60 must establish the secret foundation, hold app-of-apps, and apply only the named first-boot set"
        )
    if 'apply -f "${rendered_dir}/applicationset-firstboot.yaml"' not in phase_50:
        failures.append("Phase 50 must apply only the named first-boot ApplicationSet")
    if 'apply -f "${rendered_dir}/app-of-apps-held.yaml"' not in phase_50:
        failures.append("Phase 50 must hold app-of-apps automation until first-boot completion")
    # A marker written before the release would call a machine finished whose applications are
    # still held back, and nothing would run this step again.
    release = finish.find("1|true|yes|on) release_applications ;;")
    marker = finish.find('touch "${done_file}"')
    if release < 0 or marker < release:
        failures.append("first-boot completion must release the full ApplicationSet before its done marker")
    for required in (
        "for manifest in app-of-apps applicationset; do",
        'apply -f "${bootstrap_dir}/${manifest}.yaml"',
        'rm -f -- "${done_file}"',
    ):
        if required not in finish:
            failures.append(f"first-boot full ApplicationSet release missing: {required}")
    firstboot_block = re.search(
        r"(?ms)    firstboot\)\n(.*?)^PATHS$", shared_helpers
    )
    if not firstboot_block:
        failures.append("shared bootstrap helper is missing the first-boot Application allowlist")
    else:
        firstboot_paths = set(
            re.findall(r"^\s*(pods/[^ \n]+\.app\.yaml)\s*$", firstboot_block.group(1), re.MULTILINE)
        )
        all_paths = {
            path.relative_to(REPOSITORY_ROOT).as_posix()
            for path in (REPOSITORY_ROOT / "pods").glob("*/*.app.yaml")
        }
        if len(firstboot_paths) != 23:
            failures.append(
                f"first-boot Application allowlist must contain 23 unique paths, found {len(firstboot_paths)}"
            )
        # Authentik's worker mounts the ConfigMap this one makes and waits for it forever.
        if (
            "pods/authentik/authentik.app.yaml" in firstboot_paths
            and "pods/authentik/authentik-blueprints.app.yaml" not in firstboot_paths
        ):
            failures.append("first boot must install authentik-blueprints together with authentik")
        if firstboot_paths - all_paths:
            failures.append(
                "first-boot Application allowlist references missing definitions: "
                + ", ".join(sorted(firstboot_paths - all_paths))
            )
        if all_paths - firstboot_paths and len(all_paths - firstboot_paths) != 22:
            failures.append(
                "first-boot and deferred Application sets must partition all 45 definitions"
            )
        # A namespace only a held-back app creates does not exist yet, and Argo CD stops retrying.
        def app_namespaces(paths: set[str]) -> set[str]:
            return {
                namespace
                for path in paths & all_paths
                for namespace in re.findall(
                    r"(?m)^destination_namespace: *(\S+)", (REPOSITORY_ROOT / path).read_text(encoding="utf-8")
                )
            }

        # The setup scripts create these two themselves, before any app.
        made_by_setup = {"argocd", "cattle-system"}
        late = app_namespaces(all_paths - firstboot_paths) - app_namespaces(firstboot_paths) - made_by_setup
        for path in sorted((REPOSITORY_ROOT / "pods/ingress").rglob("*.yaml")):
            for namespace in re.findall(r"(?m)^  namespace: *(\S+)", path.read_text(encoding="utf-8")):
                if namespace in late:
                    failures.append(
                        f"{path.relative_to(REPOSITORY_ROOT)} is installed during first boot but its "
                        f"namespace {namespace} is not; keep the route with its own app"
                    )
    image_check = PHASE_70.read_text(encoding="utf-8").partition("ansible_runner_image_exists_phase70() {")[2].partition("\n}\n")[0]
    if "get svc gitea-bootstrap-access" not in image_check:
        failures.append(
            "Phase 70 must ask Gitea's bootstrap Service for the runner image; the public name has no HTTPS yet"
        )
    if 'wait_for_argo_application_crd "180s"' in phase_40:
        failures.append(
            "Phase 40 must not wait for the Argo CRD before the phase that installs Argo CD"
        )
    for phase_name, source in (("Phase 50", phase_50), ("Phase 60", phase_60)):
        required = "get crd externalsecrets.external-secrets.io"
        if required not in source:
            failures.append(f"{phase_name} clean-install deferral missing: {required}")
    return failures


def validate_gitea_seed_branch_tip() -> list[str]:
    """Require the mirrored recovery branch to match its probed source tip."""
    implementation = functions(PHASE_60).get("verify_gitea_seed_branch_tip")
    if not implementation:
        return ["Phase 60 is missing verify_gitea_seed_branch_tip"]
    fixture = r'''
set -euo pipefail
refs=$'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\trefs/heads/main\nbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\trefs/heads/other'
verify_gitea_seed_branch_tip main aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa "${refs}"
if verify_gitea_seed_branch_tip main bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb "${refs}" >/dev/null 2>&1; then
  echo 'mismatched mirrored branch tip was accepted' >&2
  exit 1
fi
if verify_gitea_seed_branch_tip missing aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa "${refs}" >/dev/null 2>&1; then
  echo 'missing mirrored branch was accepted' >&2
  exit 1
fi
'''
    result = subprocess.run(
        ["bash", "-c", implementation + fixture],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
    )
    if result.returncode == 0:
        return []
    detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
    return [f"Gitea seed branch-tip verification failed: {detail}"]


def validate_gitea_default_branch_reconciliation() -> list[str]:
    """Require Gitea repository metadata to follow the configured branch."""
    implementation = functions(SHARED_HELPERS).get("reconcile_gitea_repo_default_branch")
    if not implementation:
        return ["control-pair-common.sh is missing reconcile_gitea_repo_default_branch"]
    fixture = r'''
set -euo pipefail
curl() {
  [[ " $* " == *" -X PATCH "* ]]
  [[ " $* " == *" /api/v1/repos/gitea-admin/cluster "* ]]
  [[ " $* " == *' "default_branch": "main" '* ]]
  printf '%s\n' '{"default_branch":"main"}'
}
reconcile_gitea_repo_default_branch http://gitea.test secret gitea-admin cluster main
if reconcile_gitea_repo_default_branch http://gitea.test secret gitea-admin cluster HEAD >/dev/null 2>&1; then
  echo 'unresolved Gitea default branch was accepted' >&2
  exit 1
fi
curl() { printf '%s\n' '{"default_branch":"streamlining"}'; }
if reconcile_gitea_repo_default_branch http://gitea.test secret gitea-admin cluster main >/dev/null 2>&1; then
  echo 'mismatched Gitea default branch response was accepted' >&2
  exit 1
fi
'''
    result = subprocess.run(
        ["bash", "-c", implementation + fixture],
        cwd=REPOSITORY_ROOT,
        text=True,
        capture_output=True,
        check=False,
    )
    failures: list[str] = []
    if result.returncode != 0:
        detail = result.stderr.strip() or result.stdout.strip() or "unknown failure"
        failures.append(f"Gitea default-branch reconciliation failed: {detail}")
    call = (
        'reconcile_gitea_repo_default_branch \\\n'
        '    "${base_url}" "${admin_token}" "${target_owner}" "${target_repo}" "${source_repo_branch}" || return 1'
    )
    for phase_name, path in (("Phase 50", PHASE_50), ("Phase 60", PHASE_60)):
        if call not in path.read_text(encoding="utf-8"):
            failures.append(f"{phase_name} does not reconcile Gitea's default branch")
    return failures


def main() -> int:
    phase_50_functions = functions(PHASE_50)
    phase_60_functions = functions(PHASE_60)
    duplicates = sorted(
        name
        for name, implementation in phase_50_functions.items()
        if phase_60_functions.get(name) == implementation
    )
    failures = validate_service_address_helper()
    failures.extend(validate_gitea_runner_token_mint())
    failures.extend(validate_push_mirror_helper())
    failures.extend(validate_external_secret_timeout())
    failures.extend(validate_external_secret_ready())
    failures.extend(validate_registry_secret_alias())
    failures.extend(validate_csi_secret_timeout())
    failures.extend(validate_csi_mounted_status())
    failures.extend(validate_csi_stale_mount_event())
    failures.extend(validate_secret_foundation_ready())
    failures.extend(validate_phase70_realization_gate())
    failures.extend(validate_phase50_gitea_postgresql_handoff())
    failures.extend(validate_phase50_gitea_service_probe())
    failures.extend(validate_gitea_asset_probe())
    failures.extend(validate_registry_token_service_discovery())
    failures.extend(validate_rancher_origin_settle())
    failures.extend(validate_secret_foundation_handoff())
    failures.extend(validate_gitea_seed_branch_tip())
    failures.extend(validate_gitea_default_branch_reconciliation())
    if duplicates:
        print("Move exact shared helpers into control-pair-common.sh:", file=sys.stderr)
        print("\n".join(f"- {name}" for name in duplicates), file=sys.stderr)
        failures.append("Phase 50/60 contain byte-identical helper implementations")
    if failures:
        print("\n".join(failures), file=sys.stderr)
        return 1
    print(
        "Control-pair helper ownership ok: "
        f"{len(phase_50_functions)} Phase 50 and {len(phase_60_functions)} Phase 60 helpers; "
        "push-mirror, bounded secret delivery, Rancher origin settling, "
        "and Phase 70 realization behavior passed."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
