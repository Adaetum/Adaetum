#!/usr/bin/env bash
set -euo pipefail

# Phase 60 hands the control pair to steady-state GitOps and burns bootstrap
# authority where the selected mode permits it. It consumes what Phase 50
# created; it must not silently repeat the initial installation path.

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
# shellcheck disable=SC1091
. "${script_dir}/diagnostics.sh"
# shellcheck disable=SC1091
. "${script_dir}/control-pair-common.sh"

# Repo and bootstrap-secret inputs. Public hosts are rendered from platform.yaml
# before this script runs; this phase must not derive a second host contract.
ANSIBLE_INVENTORY="${ANSIBLE_INVENTORY:-ansible/node-inventory.yml}"
ANSIBLE_PLAYBOOK="${ANSIBLE_PLAYBOOK:-ansible/playbooks/argocd.yml}"
BOOTSTRAP_SECRET_DIR="${BOOTSTRAP_SECRET_DIR:-/var/lib/bootstrap-secrets}"
OPENBAO_NAMESPACE="${OPENBAO_NAMESPACE:-openbao}"
OPENBAO_POD="${OPENBAO_POD:-openbao-0}"
INGRESS_INTERNAL_VIP="${INGRESS_INTERNAL_VIP:-${PLATFORM_ROUTING_INTERNAL_VIP:-}}"
INGRESS_EXTERNAL_VIP="${INGRESS_EXTERNAL_VIP:-${PLATFORM_ROUTING_EXTERNAL_VIP:-}}"
phase60_log_root="${BOOTSTRAP_PHASE_LOG_DIR:-/var/log/bootstrap}"
# Phase 60 defaults to handoff. ``realize`` is deliberately warning-only so
# recovery diagnostics can run without turning a failed handoff into mutation.
PHASE60_LOG_FILE="${PHASE60_LOG_FILE:-${phase60_log_root}/phase60.log}"
PHASE60_ARGOCD_DEBUG="${PHASE60_ARGOCD_DEBUG:-1}"
PHASE60_ARGOCD_DEBUG_LOG="${PHASE60_ARGOCD_DEBUG_LOG:-${PHASE60_LOG_FILE}}"
PHASE60_RECONCILE_ONLY="${PHASE60_RECONCILE_ONLY:-0}"
PHASE60_MODE="${PHASE60_MODE:-handoff}"
BOOTSTRAP_GITEA_GOLDEN_PATH_REQUIRED="${BOOTSTRAP_GITEA_GOLDEN_PATH_REQUIRED:-1}"
PHASE60_GITEA_ROLLOUT_TIMEOUT="${PHASE60_GITEA_ROLLOUT_TIMEOUT:-600s}"
PHASE60_GITEA_PROGRESS_DEADLINE_SECONDS="${PHASE60_GITEA_PROGRESS_DEADLINE_SECONDS:-1800}"
PHASE60_GITEA_ROLLOUT_ATTEMPTS="${PHASE60_GITEA_ROLLOUT_ATTEMPTS:-2}"
PHASE60_GITEA_ROLLOUT_RESTART_ON_FAIL="${PHASE60_GITEA_ROLLOUT_RESTART_ON_FAIL:-1}"
PHASE60_GITEA_GITOPS_SETTLE_TIMEOUT_SECONDS="${PHASE60_GITEA_GITOPS_SETTLE_TIMEOUT_SECONDS:-180}"
PHASE60_GITEA_REGISTRY_ATTEMPTS="${PHASE60_GITEA_REGISTRY_ATTEMPTS:-12}"
PHASE60_GITEA_REGISTRY_RETRY_DELAY="${PHASE60_GITEA_REGISTRY_RETRY_DELAY:-5}"
PHASE60_GITEA_DEBUG_LOG="${PHASE60_GITEA_DEBUG_LOG:-${PHASE60_LOG_FILE}}"
PHASE60_SECRET_DELIVERY_FOUNDATION_TIMEOUT_SECONDS="${PHASE60_SECRET_DELIVERY_FOUNDATION_TIMEOUT_SECONDS:-600}"
PHASE60_CLOUDFLARED_ROLLOUT_TIMEOUT="${PHASE60_CLOUDFLARED_ROLLOUT_TIMEOUT:-300s}"
PHASE60_CLOUDFLARED_ROLLOUT_ATTEMPTS="${PHASE60_CLOUDFLARED_ROLLOUT_ATTEMPTS:-2}"
PHASE60_CLOUDFLARED_ROLLOUT_RESTART_ON_FAIL="${PHASE60_CLOUDFLARED_ROLLOUT_RESTART_ON_FAIL:-1}"
PHASE60_CLOUDFLARED_DEBUG_LOG="${PHASE60_CLOUDFLARED_DEBUG_LOG:-${PHASE60_LOG_FILE}}"
PHASE60_RANCHER_ROLLOUT_TIMEOUT="${PHASE60_RANCHER_ROLLOUT_TIMEOUT:-600s}"
PHASE60_RANCHER_DEBUG_LOG="${PHASE60_RANCHER_DEBUG_LOG:-${PHASE60_LOG_FILE}}"
PHASE60_RANCHER_DESIRED_REPLICAS="${PHASE60_RANCHER_DESIRED_REPLICAS:-auto}"
PHASE60_RANCHER_PROGRESS_DEADLINE_SECONDS="${PHASE60_RANCHER_PROGRESS_DEADLINE_SECONDS:-1800}"
PHASE60_RANCHER_STARTUP_FAILURE_THRESHOLD="${PHASE60_RANCHER_STARTUP_FAILURE_THRESHOLD:-60}"
PHASE60_RANCHER_STARTUP_PERIOD_SECONDS="${PHASE60_RANCHER_STARTUP_PERIOD_SECONDS:-5}"
PHASE60_RANCHER_STARTUP_TIMEOUT_SECONDS="${PHASE60_RANCHER_STARTUP_TIMEOUT_SECONDS:-5}"
PHASE60_RANCHER_ORIGIN_HEALTH_ATTEMPTS="${PHASE60_RANCHER_ORIGIN_HEALTH_ATTEMPTS:-12}"
PHASE60_RANCHER_ORIGIN_HEALTH_DELAY="${PHASE60_RANCHER_ORIGIN_HEALTH_DELAY:-5}"
PHASE60_DOMAIN_CHECK_STRICT="${PHASE60_DOMAIN_CHECK_STRICT:-0}"
PHASE60_LOCAL_DOMAIN_CHECK_STRICT="${PHASE60_LOCAL_DOMAIN_CHECK_STRICT:-0}"
PHASE60_DOMAIN_CHECK_RETRIES="${PHASE60_DOMAIN_CHECK_RETRIES:-18}"
PHASE60_DOMAIN_CHECK_DELAY="${PHASE60_DOMAIN_CHECK_DELAY:-10}"
PHASE60_DOMAIN_HTTP_SUCCESS_REGEX="${PHASE60_DOMAIN_HTTP_SUCCESS_REGEX:-^(2[0-9][0-9]|3[0-9][0-9]|401|403)$}"
PHASE60_INGRESS_FRONTDOOR_WAIT_TIMEOUT="${PHASE60_INGRESS_FRONTDOOR_WAIT_TIMEOUT:-300}"
PHASE60_INGRESS_FRONTDOOR_WAIT_DELAY="${PHASE60_INGRESS_FRONTDOOR_WAIT_DELAY:-5}"
# These are generated public values. The fallback only keeps diagnostics useful
# when an incomplete runtime payload reaches the phase script.
CLUSTER_DOMAIN="${CLUSTER_DOMAIN:-example.services}"
CLUSTER_LOCAL_DOMAIN="${CLUSTER_LOCAL_DOMAIN:-}"
KUBE_SERVICE_DOMAIN="${KUBE_SERVICE_DOMAIN:-}"
GITEA_CANONICAL_URL="${GITEA_CANONICAL_URL:-}"
GITEA_INTERNAL_URL="${GITEA_INTERNAL_URL:-}"
GITEA_INTERNAL_SERVICE_NAME="${GITEA_INTERNAL_SERVICE_NAME:-}"
GITEA_CHART_REPO="${GITEA_CHART_REPO:-https://dl.gitea.io/charts/}"

case "${PHASE60_MODE}" in
  handoff|realize|full)
    ;;
  *)
    echo "invalid PHASE60_MODE=${PHASE60_MODE}; expected handoff, realize, or full" >&2
    exit 1
    ;;
esac

# Realize mode is warning-only when run directly for observation. Phase 70
# overrides this to strict because its job is to prove that the handoff works;
# a warning-only subprocess must not make that critical gate report success.
if [[ -z "${PHASE60_WARNING_ONLY+x}" ]]; then
  PHASE60_WARNING_ONLY=0
  if [[ "${PHASE60_MODE}" == "realize" ]]; then
    PHASE60_WARNING_ONLY=1
  fi
fi
case "${PHASE60_WARNING_ONLY}" in
  0|1) ;;
  *)
    echo "invalid PHASE60_WARNING_ONLY=${PHASE60_WARNING_ONLY}; expected 0 or 1" >&2
    exit 1
    ;;
esac
BOOTSTRAP_DIAG_PHASE="phase60"
BOOTSTRAP_DIAG_LOG_PATH="${PHASE60_LOG_FILE:-${BUNDLE_BOOTSTRAP_LOG_FILE:-}}"
bootstrap_diag_init
phase60_start_ts="$(date +%s)"
phase60_last_error_cmd=""
phase60_last_error_line=""

if [[ -z "${BUNDLE_BOOTSTRAP_LOG_FILE:-}" ]]; then
  mkdir -p "$(dirname "${PHASE60_LOG_FILE}")"
  exec >>"${PHASE60_LOG_FILE}" 2>&1
fi

# Resolve the checked-out fork once, then let the shared helper establish the
# Ansible environment used by direct manifest and playbook calls below.
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd -P)"
bootstrap_control_pair_prepare_repo "${repo_root}"

if [[ -z "${KUBECONFIG:-}" ]]; then
  if [[ -f /etc/rancher/rke2/rke2.yaml ]]; then
    export KUBECONFIG=/etc/rancher/rke2/rke2.yaml
  fi
fi

if ! kubectl_bin="$(bootstrap_control_pair_resolve_kubectl)"; then
  echo "kubectl not found; Phase 60 requires kubectl access to the cluster." >&2
  exit 1
fi




github_app_refresh_repo_auth() {
  local token=""

  if [[ -n "${GITEA_SEED_SOURCE_TOKEN:-}" ]] || [[ -n "${ARGOCD_GITHUB_TOKEN:-}" ]]; then
    return 0
  fi

  if [[ -z "${GITHUB_APP_ID:-}" || -z "${GITHUB_APP_INSTALLATION_ID:-}" || -z "${GITHUB_APP_PRIVATE_KEY_B64:-}" ]]; then
    return 0
  fi

  echo "[phase60] minting GitHub App installation token for source repo access"
  token="$(github_app_mint_token || true)"
  if [[ -z "${token}" ]]; then
    echo "[phase60] WARNING: GitHub App token mint failed; source repo auth will rely on explicit seed token envs" >&2
    return 0
  fi

  export ARGOCD_GITHUB_TOKEN="${token}"
  export ARGOCD_GITHUB_USERNAME="x-access-token"
  if [[ -z "${GITEA_SEED_SOURCE_USERNAME:-}" ]]; then
    export GITEA_SEED_SOURCE_USERNAME="${ARGOCD_GITHUB_USERNAME}"
  fi
}



infer_github_login_from_token() {
  python3 - <<'PY' "${1:-}"
import json, sys, urllib.request
token = (sys.argv[1] if len(sys.argv) > 1 else "").strip()
if not token:
    raise SystemExit(1)
req = urllib.request.Request(
    "https://api.github.com/user",
    headers={
        "Authorization": f"Bearer {token}",
        "Accept": "application/vnd.github+json",
        "User-Agent": "cluster-phase60",
    },
)
try:
    with urllib.request.urlopen(req, timeout=10) as resp:
        data = json.load(resp)
except Exception:
    raise SystemExit(1)
login = (data.get("login") or "").strip()
if not login:
    raise SystemExit(1)
print(login)
PY
}


phase60_log_source_repo_auth() {
  local source_repo_url="${1:-}"
  local source_repo_username="${2:-}"
  local source_repo_token="${3:-}"
  local token_source="${4:-unknown}"
  local username_source="${5:-unknown}"
  local token_kind=""
  local token_present="no"
  local token_length="0"

  if [[ -n "${source_repo_token}" ]]; then
    token_present="yes"
    token_length="${#source_repo_token}"
  fi
  token_kind="$(token_debug_kind "${source_repo_token}")"

  echo "[phase60] source repo auth summary:"
  echo "[phase60]   url=${source_repo_url:-<empty>}"
  echo "[phase60]   username=${source_repo_username:-<empty>} (source=${username_source})"
  echo "[phase60]   token_present=${token_present} kind=${token_kind} length=${token_length} source=${token_source}"
}

rehydrate_ingress_vip_config() {
  local config_ns="ingress"
  local config_name="ingress-vip-config"
  local internal_vip=""
  local external_vip=""

  if ! "${kubectl_bin}" -n "${config_ns}" get configmap "${config_name}" >/dev/null 2>&1; then
    return 0
  fi

  # Only hydrate when the operator hasn't explicitly provided overrides.
  if [[ -n "${INGRESS_INTERNAL_VIP:-}" || -n "${INGRESS_EXTERNAL_VIP:-}" ]]; then
    return 0
  fi

  internal_vip="$(read_configmap_key_plain "${config_ns}" "${config_name}" ingress_internal_vip)"
  external_vip="$(read_configmap_key_plain "${config_ns}" "${config_name}" ingress_external_vip)"

  if [[ -n "${internal_vip}" ]]; then
    INGRESS_INTERNAL_VIP="${internal_vip}"
  fi
  if [[ -n "${external_vip}" ]]; then
    INGRESS_EXTERNAL_VIP="${external_vip}"
  fi

  if [[ -n "${INGRESS_INTERNAL_VIP:-}" || -n "${INGRESS_EXTERNAL_VIP:-}" ]]; then
    echo "[phase60] hydrated ingress VIP config from ${config_ns}/${config_name}"
  fi
}


echo "[phase60] repo: ${repo_root}"
echo "[phase60] checking cluster connectivity"
bootstrap_diag_record \
  "phase=phase60" \
  "step=${PHASE60_MODE}" \
  "component=phase60" \
  "operation=run-start" \
  "severity=info" \
  "summary=phase60 ${PHASE60_MODE} starting" \
  "log_path=${BOOTSTRAP_DIAG_LOG_PATH}" \
  "realization=$([[ "${PHASE60_MODE}" == "realize" ]] && echo true || echo false)"
"${kubectl_bin}" version --client >/dev/null
"${kubectl_bin}" get ns >/dev/null

rehydrate_ingress_vip_config

if [[ -z "${KUBE_SERVICE_DOMAIN}" ]]; then
  KUBE_SERVICE_DOMAIN="$(detect_kube_service_domain)"
fi
KUBE_SERVICE_DOMAIN="${KUBE_SERVICE_DOMAIN:-cluster.local}"
KUBE_SERVICE_SUFFIX="svc.${KUBE_SERVICE_DOMAIN}"
if [[ -z "${GITEA_INTERNAL_SERVICE_NAME}" ]]; then
  GITEA_INTERNAL_SERVICE_NAME="gitea-http"
fi
GITEA_INTERNAL_SERVICE_HOST="${GITEA_INTERNAL_SERVICE_NAME}.gitea.${KUBE_SERVICE_SUFFIX}:3000"
if [[ -z "${GITEA_INTERNAL_URL}" ]]; then
  GITEA_INTERNAL_URL="http://${GITEA_INTERNAL_SERVICE_HOST}/"
fi
echo "[phase60] kube service domain: ${KUBE_SERVICE_DOMAIN}"




ensure_authentik_secret() {
  local secret_key="${1:-}"
  local postgresql_password="${2:-}"
  local bootstrap_password="${3:-}"
  local bootstrap_token="${4:-}"
  if [[ -z "${secret_key}" || -z "${postgresql_password}" || -z "${bootstrap_password}" || -z "${bootstrap_token}" ]]; then
    echo "[phase60] Authentik bootstrap credentials are incomplete" >&2
    return 1
  fi
  "${kubectl_bin}" create namespace authentik --dry-run=client -o yaml | "${kubectl_bin}" apply -f - >/dev/null
  # Runtime values belong to OpenBao after Phase 40. CSI creates application
  # copies during pod setup and the database coordinator owns the active chart
  # Secret. Phase 60 must never overwrite either from bootstrap inputs.
  seed_openbao_app_fields authentik/encryption "${openbao_token:-}" \
    "secret_key=${secret_key}"
  seed_openbao_app_fields authentik/postgresql "${openbao_token:-}" \
    "postgresql_password=${postgresql_password}" \
    "password=${postgresql_password}" \
    "postgres-password=${postgresql_password}"
  seed_openbao_app_fields authentik/admin "${openbao_token:-}" \
    admin_username=akadmin \
    "bootstrap_password=${bootstrap_password}" \
    "bootstrap_token=${bootstrap_token}"
  if ! "${kubectl_bin}" get crd externalsecrets.external-secrets.io >/dev/null 2>&1 || \
     [[ "$("${kubectl_bin}" -n external-secrets get deployment external-secrets \
       -o jsonpath='{range .status.conditions[?(@.type=="Available")]}{.status}{end}' 2>/dev/null || true)" != "True" ]]; then
    echo "[phase60] External Secrets is not ready yet; deferring Authentik delivery until the pre-handoff foundation is ready"
    return 0
  fi
  "${kubectl_bin}" apply -f "${repo_root}/pods/authentik/authentik-secret-sync/external-secret.yaml"
  bootstrap_wait_for_external_secret_delivery \
    "${kubectl_bin}" authentik authentik-postgresql-desired authentik-postgresql-desired authentik-postgresql
  if ! "${kubectl_bin}" -n authentik get secret authentik-postgresql >/dev/null 2>&1; then
    echo "[phase60] Authentik active PostgreSQL Secret is absent after OpenBao handoff; refusing bootstrap fallback" >&2
    return 1
  fi
}




ensure_gitea_runtime_host_aliases() {
  local gitea_ip=""
  local hosts_path="/etc/hosts"
  local begin_marker="# BEGIN ansible-runner bootstrap hosts"
  local end_marker="# END ansible-runner bootstrap hosts"
  local canonical_host=""
  local local_host=""
  local registry_host=""
  local rendered=""
  local current=""
  local trimmed=""
  local tmp=""

  gitea_ip="$(gitea_service_cluster_ip)"
  if [[ -z "${gitea_ip}" ]]; then
    echo "[phase60] warning: unable to determine Gitea service IP for runtime host aliases" >&2
    return 0
  fi

  canonical_host="$(python3 - <<'PY' "${GITEA_CANONICAL_URL:-}"
import sys, urllib.parse
value = (sys.argv[1] if len(sys.argv) > 1 else "").strip()
if not value:
    print("")
    raise SystemExit(0)
parsed = urllib.parse.urlparse(value)
print((parsed.hostname or "").strip())
PY
)"
  local_host="${gitea_local_host:-}"
  registry_host="$(ansible_runner_registry_host_pull)"

  rendered="$(python3 - <<'PY' "${begin_marker}" "${end_marker}" "${gitea_ip}" "${canonical_host}" "${local_host}" "${registry_host}" "$@"
import sys
begin_marker, end_marker, ip = sys.argv[1], sys.argv[2], sys.argv[3]
hosts = []
for raw in sys.argv[4:]:
    host = (raw or "").strip()
    if not host or ":" in host:
        continue
    if host not in hosts:
        hosts.append(host)
print(begin_marker)
for host in hosts:
    print(f"{ip} {host}")
print(end_marker)
PY
)"

  current="$(cat "${hosts_path}" 2>/dev/null || true)"
  trimmed="$(python3 - <<'PY' "${current}" "${begin_marker}" "${end_marker}"
import sys
text = sys.argv[1] if len(sys.argv) > 1 else ""
begin_marker = sys.argv[2]
end_marker = sys.argv[3]
lines = text.splitlines()
out = []
skip = False
for line in lines:
    if line.strip() == begin_marker:
        skip = True
        continue
    if skip and line.strip() == end_marker:
        skip = False
        continue
    if not skip:
        out.append(line)
print("\n".join(out).rstrip("\n"))
PY
)"

  tmp="$(mktemp "${hosts_path}.XXXXXX")"
  if [[ -n "${trimmed}" ]]; then
    printf '%s\n' "${trimmed}" > "${tmp}"
  fi
  printf '%s\n' "${rendered}" >> "${tmp}"
  chmod 0644 "${tmp}" 2>/dev/null || true
  mv "${tmp}" "${hosts_path}"
  echo "[phase60] ensured runtime host aliases for ${canonical_host:-<none>} ${local_host:-<none>} via ${gitea_ip}"
}


discover_gitea_registry_token_service_host() {
  local bootstrap_ip=""
  local canonical_host=""
  local headers=""
  local http_status=""
  local token_service_host=""
  local curl_error_file=""
  local curl_error=""

  # The live challenge is authoritative. Gitea derives this hostname from its
  # canonical ROOT_URL, and bootstrap must bridge that identity without waiting
  # for operator-managed DNS to exist. Send the canonical Host header through
  # the port-80 bootstrap Service: probing the chart's internal service name can
  # bypass Gitea's canonical registry route and omit the Bearer challenge.
  bootstrap_ip="$(gitea_service_cluster_ip)"
  canonical_host="$(python3 - <<'PY' "${GITEA_CANONICAL_URL:-}"
import sys
from urllib.parse import urlparse

value = (sys.argv[1] if len(sys.argv) > 1 else "").strip()
print((urlparse(value).hostname or "").strip() if value else "")
PY
  )"
  curl_error_file="$(mktemp /tmp/gitea-registry-challenge.XXXXXX.log)"
  if [[ -n "${bootstrap_ip}" && -n "${canonical_host}" ]]; then
    if ! headers="$(
      curl -sS -D - -o /dev/null --noproxy '*' --max-time 10 \
        --resolve "${canonical_host}:80:${bootstrap_ip}" \
        "http://${canonical_host}/v2/" 2>"${curl_error_file}"
    )"; then
      headers=""
    fi
  else
    if ! headers="$(
      curl -sS -D - -o /dev/null --noproxy '*' --max-time 10 \
        "http://${GITEA_INTERNAL_SERVICE_HOST}/v2/" 2>"${curl_error_file}"
    )"; then
      headers=""
    fi
  fi
  token_service_host="$(
    printf '%s' "${headers}" \
      | python3 "${script_dir}/registry-token-service-host.py" 2>/dev/null || true
  )"
  if [[ -z "${token_service_host}" ]]; then
    http_status="$(printf '%s\n' "${headers}" | awk 'toupper($1) ~ /^HTTP\// {status=$2} END {print status}')"
    curl_error="$(tail -n 1 "${curl_error_file}" 2>/dev/null || true)"
    echo "[phase60] Gitea registry challenge is not ready (http=${http_status:-none}, curl=${curl_error:-none})" >&2
  fi
  rm -f "${curl_error_file}" >/dev/null 2>&1 || true
  printf '%s' "${token_service_host}"
}


ensure_gitea_registry_bootstrap_path() {
  local bootstrap_ip=""
  local registry_token_service_host=""
  local health_code=""

  # Phase 70 invokes Phase 60 in reconcile-only mode, so none of the state from
  # the initial handoff may be assumed. Recreate the internal transport bridge
  # immediately before publishing or pulling the runner image.
  refresh_gitea_internal_service_url
  bootstrap_ip="$(gitea_service_cluster_ip)"
  if [[ -z "${bootstrap_ip}" ]]; then
    echo "[phase60] unable to determine the bootstrap Gitea Service IP" >&2
    return 1
  fi

  registry_token_service_host="$(discover_gitea_registry_token_service_host)"
  if [[ -z "${registry_token_service_host}" ]]; then
    echo "[phase60] Gitea registry did not advertise a usable token-service hostname through canonical URL ${GITEA_CANONICAL_URL:-<empty>}" >&2
    return 1
  fi

  ensure_gitea_runtime_host_aliases "${registry_token_service_host}"
  ensure_ansible_runner_registry_runtime

  # --resolve proves the canonical token host reaches the bootstrap Service
  # without consulting external DNS. The Kaniko init container repeats this
  # proof inside the exact pod network used for the image publication.
  health_code="$(
    curl -sS -o /dev/null -w '%{http_code}' --noproxy '*' --max-time 10 \
      --resolve "${registry_token_service_host}:80:${bootstrap_ip}" \
      "http://${registry_token_service_host}/api/healthz" 2>/dev/null || true
  )"
  if [[ ! "${health_code}" =~ ^2[0-9][0-9]$ ]]; then
    echo "[phase60] internal Gitea token-service preflight failed for ${registry_token_service_host} via ${bootstrap_ip} (http=${health_code:-none})" >&2
    return 1
  fi

  GITEA_REGISTRY_TOKEN_SERVICE_HOST="${registry_token_service_host}"
  export GITEA_REGISTRY_TOKEN_SERVICE_HOST
  echo "[phase60] internal Gitea registry path ready: token_host=${registry_token_service_host} service_ip=${bootstrap_ip}"
}


wait_for_gitea_registry_bootstrap_path() {
  local attempts="${PHASE60_GITEA_REGISTRY_ATTEMPTS}"
  local delay="${PHASE60_GITEA_REGISTRY_RETRY_DELAY}"
  local attempt=1

  [[ "${attempts}" =~ ^[0-9]+$ ]] && (( attempts > 0 )) || attempts=1
  [[ "${delay}" =~ ^[0-9]+$ ]] || delay=5

  while (( attempt <= attempts )); do
    if ensure_gitea_registry_bootstrap_path; then
      return 0
    fi
    if (( attempt < attempts )); then
      echo "[phase60] Gitea registry path still converging; retry ${attempt}/${attempts} in ${delay}s" >&2
      sleep "${delay}"
    fi
    attempt=$((attempt + 1))
  done

  gitea_debug_dump "registry-bootstrap-path-timeout"
  return 1
}


ensure_ansible_runner_registry_runtime() {
  local runner_image=""
  local registry_host=""
  local mirror_endpoint=""
  local bootstrap_registry_ip=""
  local registries_path="/etc/rancher/rke2/registries.yaml"
  local managed_marker="# ansible-runner bootstrap registry"
  local desired=""
  local current=""
  local tmp=""

  runner_image="$(ansible_runner_image_effective)"
  mapfile -t image_parts < <(ansible_runner_image_parts "${runner_image}")
  registry_host="${image_parts[0]}"
  bootstrap_registry_ip="$(gitea_service_cluster_ip)"

  case "${registry_host}" in
    ""|*".svc"|*".svc."*|*".cluster.local"*)
      mirror_endpoint="http://${registry_host}"
      ;;
    *:3000)
      mirror_endpoint="http://${registry_host}"
      ;;
    *)
      if [[ -n "${bootstrap_registry_ip}" ]]; then
        mirror_endpoint="http://${bootstrap_registry_ip}:3000"
      else
        echo "[phase60] warning: unable to resolve bootstrap Gitea registry endpoint for ${registry_host}; leaving runtime registry config unchanged" >&2
        return 0
      fi
      ;;
  esac

  current=""
  if [[ -f "${registries_path}" ]]; then
    current="$(cat "${registries_path}" 2>/dev/null || true)"
    if [[ -n "${current}" && "${current}" != *"${managed_marker}"* && "${current}" != *"\"${registry_host}\""* ]]; then
      echo "[phase60] warning: existing ${registries_path} is unmanaged; not overwriting it automatically" >&2
      return 0
    fi
  fi

  desired="$(cat <<EOF
${managed_marker}
mirrors:
  "${registry_host}":
    endpoint:
      - "${mirror_endpoint}"
configs:
  "${registry_host}":
    tls:
      insecure_skip_verify: true
EOF
)"

  if [[ "${current}" == "${desired}" ]]; then
  echo "[phase60] ansible-runner registry runtime config already present for ${registry_host}"
  return 0
  fi

  mkdir -p "$(dirname "${registries_path}")"
  tmp="$(mktemp "${registries_path}.XXXXXX")"
  printf '%s\n' "${desired}" > "${tmp}"
  chmod 0600 "${tmp}" 2>/dev/null || true
  mv "${tmp}" "${registries_path}"
  echo "[phase60] wrote ${registries_path} for bootstrap registry ${registry_host} via ${mirror_endpoint}"

  if command -v systemctl >/dev/null 2>&1; then
    echo "[phase60] restarting rke2-server to pick up registry config"
    systemctl restart rke2-server
    if ! wait_for_kube_api_ready 60 5; then
      echo "[phase60] Kubernetes API did not return after restarting rke2-server" >&2
      return 1
    fi
    echo "[phase60] rke2-server restarted and Kubernetes API is reachable again"
  else
    echo "[phase60] warning: systemctl not found; restart rke2-server manually to apply ${registries_path}" >&2
  fi
}


ensure_gitea_bootstrap_access_service() {
  local selector_yaml=""

  selector_yaml="$(python3 - <<'PY' "${kubectl_bin}" "${GITEA_INTERNAL_SERVICE_NAME}"
import json, subprocess, sys
kubectl = sys.argv[1]
svc_name = sys.argv[2]
try:
    out = subprocess.check_output([kubectl, "-n", "gitea", "get", "svc", svc_name, "-o", "json"], text=True)
    data = json.loads(out)
except Exception:
    print("")
    raise SystemExit(0)
selector = ((data.get("spec") or {}).get("selector") or {})
if not selector:
    print("")
    raise SystemExit(0)
for key, value in selector.items():
    print(f"    {key}: {value}")
PY
)"

  if [[ -z "${selector_yaml}" ]]; then
    echo "[phase60] WARNING: unable to derive selector for bootstrap Gitea access service from ${GITEA_INTERNAL_SERVICE_NAME}" >&2
    return 1
  fi

  cat <<EOF | "${kubectl_bin}" -n gitea apply -f - >/dev/null
apiVersion: v1
kind: Service
metadata:
  name: gitea-bootstrap-access
  namespace: gitea
spec:
  type: ClusterIP
  selector:
${selector_yaml}
  ports:
    - name: http
      port: 80
      protocol: TCP
      targetPort: 3000
    - name: http-alt
      port: 3000
      protocol: TCP
      targetPort: 3000
EOF
  echo "[phase60] ensured bootstrap Gitea access service gitea-bootstrap-access"
}

refresh_gitea_internal_service_url() {
  local detected=""
  local service_host=""
  local bootstrap_host=""
  detected="$(detect_gitea_internal_service_name)"
  if [[ -n "${detected}" ]]; then
    GITEA_INTERNAL_SERVICE_NAME="${detected}"
    ensure_gitea_bootstrap_access_service >/dev/null 2>&1 || true
    service_host="${GITEA_INTERNAL_SERVICE_NAME}.gitea.${KUBE_SERVICE_SUFFIX}"
    bootstrap_host="$(gitea_service_cluster_ip)"
    GITEA_INTERNAL_SERVICE_HOST="${service_host}:3000"
    GITEA_INTERNAL_URL="http://${GITEA_INTERNAL_SERVICE_HOST}/"
    if [[ -n "${bootstrap_host}" ]]; then
      echo "[phase60] detected Gitea internal service -> ${GITEA_INTERNAL_SERVICE_NAME} (${GITEA_INTERNAL_SERVICE_HOST}); bootstrap registry endpoint ${bootstrap_host}:3000"
    else
      echo "[phase60] detected Gitea internal service -> ${GITEA_INTERNAL_SERVICE_NAME} (${GITEA_INTERNAL_SERVICE_HOST})"
    fi
  else
    echo "[phase60] WARNING: unable to detect Gitea internal HTTP service; keeping ${GITEA_INTERNAL_SERVICE_NAME}" >&2
  fi
}





ensure_ansible_runner_pull_secret() {
  local registry_host=""
  local push_host=""
  local registry_username=""
  local registry_token=""
  local secret_name=""

  registry_host="$(ansible_runner_registry_host_effective)"
  push_host="$(ansible_runner_registry_host_push)"
  registry_username="${ANSIBLE_RUNNER_REGISTRY_USERNAME:-${gitea_repo_username_effective:-gitea-admin}}"
  registry_token="$(gitea_registry_token_effective)"
  secret_name="$(ansible_runner_pull_secret_name)"

  if [[ -z "${registry_token}" ]]; then
    echo "[phase60] failed to determine Gitea registry token for ansible-runner pulls" >&2
    return 1
  fi

  write_secret_file gitea_registry_host "${registry_host}"
  write_secret_file gitea_registry_username "${registry_username}"

  seed_openbao_app_fields gitea/registry "${openbao_token:-}" \
    "host=${registry_host}" \
    "push_host=${push_host}" \
    "username=${registry_username}" \
    "token=${registry_token}"
  if "${kubectl_bin}" -n ansible get externalsecret gitea-registry-creds >/dev/null 2>&1; then
    bootstrap_request_external_secret_refresh "${kubectl_bin}" ansible gitea-registry-creds
    if ! bootstrap_wait_for_external_secret_delivery \
      "${kubectl_bin}" ansible gitea-registry-creds "${secret_name}" ansible-runner 30; then
      return 1
    fi
  else
    # BOOTSTRAP-ONLY structural bridge: the runner image cannot pull until
    # GitOps has installed the ESO adapter that owns this copy thereafter.
    "${kubectl_bin}" create namespace ansible --dry-run=client -o yaml | "${kubectl_bin}" apply -f - >/dev/null
    bootstrap_apply_registry_secret_with_push_alias \
      "${kubectl_bin}" ansible "${secret_name}" "${registry_host}" "${push_host}" \
      "${registry_username}" "${registry_token}"
  fi

  if [[ "${push_host}" != "${registry_host}" ]]; then
    echo "[phase60] ensured ansible-runner imagePullSecret ${secret_name} for ${registry_host} and internal push host ${push_host}"
  else
    echo "[phase60] ensured ansible-runner imagePullSecret ${secret_name} for ${registry_host}"
  fi
}



publish_ansible_runner_image() {
  local runner_image=""
  local push_image=""
  local secret_name=""
  local job_name="ansible-runner-image-build"
  local manifest=""
  local timeout_secs="${PHASE60_ANSIBLE_RUNNER_BUILD_TIMEOUT_SECONDS:-900}"
  local wait_rc=0
  local elapsed=0
  local wait_step="${PHASE60_ANSIBLE_RUNNER_BUILD_STATUS_DELAY_SECONDS:-15}"
  local succeeded=""
  local failed=""
  local active=""
  local gitea_service_ip=""
  local host_alias_block=""
  local registry_token_service_host=""
  local host_aliases=()

  runner_image="$(ansible_runner_image_effective)"
  push_image="$(ansible_runner_image_push_effective)"
  secret_name="$(ansible_runner_pull_secret_name)"

  if [[ "${push_image}" != "${runner_image}" ]] && container_registry_image_exists "${push_image}"; then
    echo "[phase60] ansible-runner image already present on internal registry push host: ${push_image}"
    return 0
  fi
  if [[ "${push_image}" == "${runner_image}" ]] && container_registry_image_exists "${runner_image}"; then
    echo "[phase60] ansible-runner image already present: ${runner_image}"
    return 0
  fi

  if [[ ! -f "${repo_root}/ansible/Dockerfile" ]]; then
    echo "[phase60] missing ${repo_root}/ansible/Dockerfile; cannot publish ansible-runner image" >&2
    return 1
  fi

  "${kubectl_bin}" -n ansible delete job "${job_name}" --ignore-not-found >/dev/null 2>&1 || true
  if [[ "${push_image}" != "${runner_image}" ]]; then
    echo "[phase60] kaniko will push ansible-runner to internal registry endpoint ${push_image} while the deployment continues to use ${runner_image}"
  fi

  gitea_service_ip="$(gitea_service_cluster_ip)"
  registry_token_service_host="${GITEA_REGISTRY_TOKEN_SERVICE_HOST:-}"
  if [[ -z "${gitea_service_ip}" || -z "${registry_token_service_host}" ]]; then
    echo "[phase60] internal Gitea registry path was not prepared before the Kaniko build" >&2
    return 1
  fi

  host_aliases+=("${registry_token_service_host}")
  if [[ -n "${CLUSTER_LOCAL_DOMAIN}" ]]; then
    host_aliases+=("gitea.${CLUSTER_LOCAL_DOMAIN}")
  fi
  if [[ -n "${CLUSTER_DOMAIN}" && "${CLUSTER_DOMAIN}" != "example.services" ]]; then
    host_aliases+=("gitea.${CLUSTER_DOMAIN}")
  fi
  host_alias_block="$(python3 - <<'PY' "${gitea_service_ip}" "${host_aliases[@]}"
import sys
ip = (sys.argv[1] if len(sys.argv) > 1 else "").strip()
hosts = [h.strip() for h in sys.argv[2:] if h.strip()]
seen = []
for host in hosts:
    if host not in seen:
        seen.append(host)
if not ip or not seen:
    raise SystemExit(0)
print("      hostAliases:")
print(f"        - ip: {ip}")
print("          hostnames:")
for host in seen:
    print(f"            - {host}")
PY
)"
  if [[ -z "${host_alias_block}" ]]; then
    echo "[phase60] failed rendering Kaniko host aliases for ${registry_token_service_host}" >&2
    return 1
  fi
  echo "[phase60] kaniko will resolve Gitea token-service hostnames via service IP ${gitea_service_ip}"

  manifest="$(cat <<EOF
apiVersion: batch/v1
kind: Job
metadata:
  name: ${job_name}
  namespace: ansible
spec:
  # Gitea can briefly lose ready Service endpoints while GitOps and secret
  # delivery finish their post-handoff reconciliation. Retry the pod-level
  # registry preflight, but keep publication bounded and strictly gated.
  backoffLimit: 4
  ttlSecondsAfterFinished: 3600
  template:
    spec:
      restartPolicy: Never
${host_alias_block}
      imagePullSecrets:
        - name: ${secret_name}
      initContainers:
        - name: registry-token-preflight
          image: gcr.io/kaniko-project/executor:v1.23.2-debug
          command:
            - /busybox/sh
            - -ec
          args:
            - |
              grep -Eq '^[^#]*[[:space:]]${registry_token_service_host}([[:space:]]|$)' /etc/hosts
              /busybox/wget -q -O /dev/null -T 10 http://${registry_token_service_host}/api/healthz
      containers:
        - name: kaniko
          image: gcr.io/kaniko-project/executor:v1.23.2-debug
          args:
            - --context=dir:///workspace
            - --dockerfile=/workspace/ansible/Dockerfile
            - --destination=${push_image}
            - --snapshot-mode=redo
            - --use-new-run
          volumeMounts:
            - name: workspace
              mountPath: /workspace
            - name: docker-config
              mountPath: /kaniko/.docker
      volumes:
        - name: workspace
          hostPath:
            path: /opt/ansible-runner
            type: Directory
        - name: docker-config
          secret:
            secretName: ${secret_name}
            items:
              - key: .dockerconfigjson
                path: config.json
EOF
)"

  printf '%s\n' "${manifest}" | "${kubectl_bin}" apply -f - >/dev/null
  if ! "${kubectl_bin}" -n ansible get job "${job_name}" -o json \
    | python3 -c '
import json, sys
expected_ip, expected_host = sys.argv[1], sys.argv[2]
job = json.load(sys.stdin)
aliases = ((job.get("spec") or {}).get("template") or {}).get("spec", {}).get("hostAliases", []) or []
if not any(item.get("ip") == expected_ip and expected_host in (item.get("hostnames") or []) for item in aliases):
    raise SystemExit(1)
' "${gitea_service_ip}" "${registry_token_service_host}"; then
    echo "[phase60] Kaniko Job is missing the required ${registry_token_service_host} -> ${gitea_service_ip} host alias" >&2
    "${kubectl_bin}" -n ansible delete job "${job_name}" --ignore-not-found >/dev/null 2>&1 || true
    return 1
  fi
  echo "[phase60] building ansible-runner image with kaniko job ${job_name}"
  echo "[phase60] waiting up to ${timeout_secs}s for kaniko build/push to ${push_image}"

  while (( elapsed < timeout_secs )); do
    succeeded="$("${kubectl_bin}" -n ansible get job "${job_name}" -o jsonpath='{.status.succeeded}' 2>/dev/null || true)"
    # A failed pod is only an attempt while the Job still has backoff budget.
    # Stop only when the controller declares the Job itself terminally Failed.
    failed="$("${kubectl_bin}" -n ansible get job "${job_name}" -o jsonpath='{.status.conditions[?(@.type=="Failed")].status}' 2>/dev/null || true)"
    active="$("${kubectl_bin}" -n ansible get job "${job_name}" -o jsonpath='{.status.active}' 2>/dev/null || true)"

    if [[ "${succeeded}" =~ ^[1-9][0-9]*$ ]]; then
      wait_rc=0
      break
    fi
    if [[ "${failed}" == "True" ]]; then
      wait_rc=1
      break
    fi
    if (( elapsed > 0 )) && (( elapsed % 60 == 0 )); then
      echo "[phase60] waiting for ${job_name}: elapsed=${elapsed}s active=${active:-0} succeeded=${succeeded:-0} failed=${failed:-0}"
    fi
    sleep "${wait_step}"
    elapsed=$(( elapsed + wait_step ))
  done

  if (( elapsed >= timeout_secs )) && [[ "${wait_rc}" == "0" ]]; then
    wait_rc=1
  fi

  if [[ "${wait_rc}" != "0" ]] && container_registry_image_exists "${push_image}"; then
    echo "[phase60] kaniko job no longer visible, but ansible-runner image is now present on the internal push host: ${push_image}"
    wait_rc=0
  fi

  if [[ "${wait_rc}" != "0" ]]; then
    if [[ "${failed}" == "True" ]]; then
      echo "[phase60] Kaniko Job ${job_name} ended by terminal Job failure; logs follow" >&2
    else
      echo "[phase60] Kaniko Job ${job_name} timed out; logs follow" >&2
    fi
    "${kubectl_bin}" -n ansible get job "${job_name}" -o wide >&2 || true
    "${kubectl_bin}" -n ansible get pods -l "job-name=${job_name}" -o wide >&2 || true
    "${kubectl_bin}" -n ansible logs "job/${job_name}" -c registry-token-preflight --tail=100 >&2 || true
    "${kubectl_bin}" -n ansible logs "job/${job_name}" --tail=200 >&2 || true
    return 1
  fi

  "${kubectl_bin}" -n ansible logs "job/${job_name}" --tail=50 || true

  if ! container_registry_image_exists "${push_image}"; then
    echo "[phase60] ansible-runner image still missing after build: ${push_image}" >&2
    return 1
  fi

  if [[ "${push_image}" != "${runner_image}" ]] && ! container_registry_image_exists "${runner_image}"; then
    echo "[phase60] published ansible-runner image to internal registry endpoint ${push_image}; canonical registry hostname ${runner_image} is not readable yet (expected during ingress/DNS convergence)"
    return 0
  fi

  echo "[phase60] published ansible-runner image ${runner_image}"
}

ensure_external_dns_cloudflare_secret() {
  local token=""
  local token_source=""

  token="$(read_openbao_app_field ingress/external-dns api_token "${openbao_token:-}" || true)"
  if [[ -n "${token}" ]]; then
    token_source="OpenBao apps/ingress/external-dns"
  elif token="$(read_k8s_secret_key ingress external-dns-cloudflare api-token)" && [[ -n "${token}" ]]; then
    token_source="existing OpenBao delivery Secret"
  elif [[ -n "${CLOUDFLARE_ZONE_API_TOKEN:-}" ]]; then
    token="${CLOUDFLARE_ZONE_API_TOKEN}"
    token_source="CLOUDFLARE_ZONE_API_TOKEN"
  elif [[ -n "${CLOUDFLARE_API_TOKEN:-}" ]]; then
    token="${CLOUDFLARE_API_TOKEN}"
    token_source="CLOUDFLARE_API_TOKEN"
  fi

  if [[ -z "${token}" ]]; then
    return 1
  fi

  # CSI owns the Kubernetes delivery Secret. Phase 60 may seed OpenBao during
  # the handoff, but must never recreate a workload credential from bootstrap.
  echo "[phase60] seeding OpenBao ingress/external-dns from ${token_source}"
  seed_openbao_app_fields ingress/external-dns "${openbao_token:-}" "api_token=${token}"
  write_secret_file external_dns_cloudflare_token_source "${token_source}"
  return 0
}

pin_ansible_runner_gitops_image() {
  local runner_image=""
  local new_tag=""
  local repo_url=""
  local token=""
  local tmp_dir=""
  local askpass=""
  local push_rc=0
  local pod=""
  local selector=""
  local pf_port=""
  local pf_log=""
  local pf_pid=""
  local clone_log=""
  local pf_ready=0
  local owner="${GITEA_SEED_TARGET_OWNER:-gitea-admin}"
  local repo="${GITEA_SEED_TARGET_REPO:-cluster}"
  local old_tag=""
  local file=""
  local -a pin_files=(
    "pods/ansible/ansible/ansible-runner-deployment.yaml"
    "pods/ansible/ansible/ansible-cluster-config.yaml"
    "pods/ansible/ansible/kustomization.yaml"
    "pods/cluster-config/cluster-config.env"
  )

  runner_image="$(ansible_runner_image_effective)"
  new_tag="${runner_image##*:}"
  if [[ ! "${new_tag}" =~ ^build-[[:xdigit:]]+$ ]]; then
    echo "[phase60] cannot update GitOps runner pin: effective image has invalid build tag" >&2
    return 1
  fi
  token="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_repo_token")"
  if [[ -z "${token}" ]]; then
    echo "[phase60] cannot update GitOps runner pin: saved Gitea repo credential is missing; Argo will keep the old tag and the runner will not start" >&2
    return 1
  fi

  # The host cannot resolve the in-cluster Gitea service name, so reach Gitea the
  # way the repo seed does: through a short-lived port-forward to its pod.
  for selector in \
    'app.kubernetes.io/instance=gitea,app.kubernetes.io/name=gitea' \
    'app=gitea'
  do
    pod="$("${kubectl_bin}" -n gitea get pod -l "${selector}" --field-selector=status.phase=Running \
      -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{range .status.conditions[?(@.type=="Ready")]}{.status}{"\n"}{end}{end}' 2>/dev/null \
      | awk '$2 == "True" {print $1; exit}' || true)"
    [[ -n "${pod}" ]] && break
  done
  if [[ -z "${pod}" ]]; then
    echo "[phase60] cannot update GitOps runner pin: no ready Gitea pod; Argo will keep the old tag and the runner will not start" >&2
    return 1
  fi

  tmp_dir="$(mktemp -d)"
  pf_log="${tmp_dir}/portforward.log"
  clone_log="${tmp_dir}/clone.log"
  pf_port="$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
  "${kubectl_bin}" -n gitea port-forward "pod/${pod}" "${pf_port}:3000" >"${pf_log}" 2>&1 &
  pf_pid=$!
  # Install cleanup before probing: an early port-forward or curl failure must not
  # leave a background kubectl process behind during first-boot retries.
  trap 'kill "${pf_pid:-}" >/dev/null 2>&1 || true; wait "${pf_pid:-}" >/dev/null 2>&1 || true; rm -rf "${tmp_dir:-}"; trap - RETURN' RETURN
  repo_url="http://127.0.0.1:${pf_port}/${owner}/${repo}.git"
  for attempt in $(seq 1 15); do
    if curl -fsS --connect-timeout 1 --max-time 2 "http://127.0.0.1:${pf_port}/api/v1/version" >/dev/null 2>&1; then
      pf_ready=1
      break
    fi
    if (( attempt < 15 )); then sleep 1; fi
  done
  if [[ "${pf_ready}" != "1" ]]; then
    echo "[phase60] Gitea port-forward to pod/${pod} did not become ready on 127.0.0.1:${pf_port}; log follows" >&2
    tail -n 10 "${pf_log}" 2>/dev/null | sed 's/^/[phase60]   /' >&2 || true
    return 1
  fi
  askpass="${tmp_dir}/askpass.sh"
  cat >"${askpass}" <<'SH'
#!/bin/sh
case "$1" in
  *sername*) printf '%s\n' "${GIT_ASKPASS_USERNAME:-}" ;;
  *) printf '%s\n' "${GIT_ASKPASS_PASSWORD:-}" ;;
esac
SH
  chmod 0700 "${askpass}"
  # This short-lived checkout is the only place the moving bundle pin is
  # committed; keeping it separate avoids mutating the ISO's own checkout.
  if ! GIT_ASKPASS="${askpass}" GIT_ASKPASS_USERNAME="gitea-admin" \
    GIT_ASKPASS_PASSWORD="${token}" GIT_TERMINAL_PROMPT=0 \
    retry_cmd 3 2 git clone --single-branch --branch main "${repo_url}" "${tmp_dir}/repo" >"${clone_log}" 2>&1; then
    echo "[phase60] failed to clone Gitea main for the runner image pin; Argo will keep the old tag and the runner will not start" >&2
    tail -n 5 "${clone_log}" "${pf_log}" 2>/dev/null | sed 's/^/[phase60]   /' >&2
    return 1
  fi

  # Change only content-hash refs on the ansible-runner image path, retaining
  # each GitOps file's registry and owner values.
  echo "[phase60] event=runner-pin source_revision=$(git -C "${tmp_dir}/repo" rev-parse HEAD || echo unknown) requested_tag=${new_tag} registry_policy=preserve"
  for file in "${pin_files[@]}"; do
    file="${tmp_dir}/repo/${file}"
    [[ -f "${file}" ]] || continue
    python3 - "${file}" "${new_tag}" <<'PY'
from pathlib import Path
import re
import sys

path = Path(sys.argv[1])
new_tag = sys.argv[2]
pattern = re.compile(r"(/ansible-runner:)build-[0-9a-fA-F]+")
text = path.read_text()
path.write_text(pattern.sub(lambda match: match.group(1) + new_tag, text))
PY
  done

  if git -C "${tmp_dir}/repo" diff --quiet -- "${pin_files[@]}"; then
    echo "[phase60] ansible-runner GitOps pin already matches ${new_tag}"
    return 0
  fi
  old_tag="$(git -C "${tmp_dir}/repo" diff -- "${pin_files[@]}" | sed -nE 's/^-.*\/ansible-runner:(build-[[:xdigit:]]+).*/\1/p' | head -n 1)"
  git -C "${tmp_dir}/repo" config user.name "Adaetum Bootstrap"
  git -C "${tmp_dir}/repo" config user.email "bootstrap@adaetum.invalid"
  git -C "${tmp_dir}/repo" add -- "${pin_files[@]}"
  git -C "${tmp_dir}/repo" commit -m "Pin ansible-runner to the image built from this bundle" >/dev/null
  GIT_ASKPASS="${askpass}" GIT_ASKPASS_USERNAME="gitea-admin" \
    GIT_ASKPASS_PASSWORD="${token}" GIT_TERMINAL_PROMPT=0 \
    retry_cmd 3 2 git -C "${tmp_dir}/repo" push origin HEAD:main >/dev/null 2>&1 || push_rc=$?
  if [[ "${push_rc}" -ne 0 ]]; then
    echo "[phase60] failed to push the runner image pin to Gitea main; Argo will keep the old tag and the runner will not start" >&2
    return 1
  fi
  echo "[phase60] updated ansible-runner GitOps pin ${old_tag:-previous build tag} -> ${new_tag} pushed_revision=$(git -C "${tmp_dir}/repo" rev-parse HEAD || echo unknown)"
}

apply_ansible_runner_deployment() {
  local manifest_path="${repo_root}/pods/ansible/ansible/ansible-runner-deployment.yaml"
  local runner_image=""
  local rendered=""
  local pull_secret=""

  if [[ ! -f "${manifest_path}" ]]; then
    echo "[phase60] skip: missing ${manifest_path}"
    return 0
  fi

  runner_image="$(ansible_runner_image_effective)"
  pull_secret="$(ansible_runner_pull_secret_name)"
  write_secret_file ansible_runner_image "${runner_image}"

  rendered="$(python3 - <<'PY' "${manifest_path}" "${runner_image}" "${pull_secret}"
import pathlib, re, sys
path = pathlib.Path(sys.argv[1])
image = sys.argv[2]
pull_secret = sys.argv[3]
text = path.read_text(encoding="utf-8")
text = re.sub(r"(?m)^(\s+image:)\s+\S+$", rf"\1 {image}", text, count=1)
text = text.replace("name: gitea-registry-creds", f"name: {pull_secret}")
print(text, end="")
PY
)"

  "${kubectl_bin}" create namespace ansible --dry-run=client -o yaml | "${kubectl_bin}" apply -f - >/dev/null 2>&1 || true
  printf '%s' "${rendered}" | "${kubectl_bin}" apply -f -
  echo "[phase60] applied ansible-runner deployment with image ${runner_image}"
}

apply_external_dns_manifests() {
  local base_dir="${repo_root}/pods/ingress/external-dns"
  local deployment_path="${base_dir}/deployment.yaml"
  local rbac_path="${base_dir}/rbac.yaml"
  local rendered_deployment=""

  if [[ ! -f "${deployment_path}" || ! -f "${rbac_path}" ]]; then
    echo "[phase60] missing external-dns manifest inputs under ${base_dir}" >&2
    return 1
  fi

  write_secret_file external_dns_domain_filter "${CLUSTER_DOMAIN}"

  # Clean up the old bootstrap deployment that was incorrectly created in default.
  "${kubectl_bin}" -n default delete deployment external-dns --ignore-not-found >/dev/null 2>&1 || true
  "${kubectl_bin}" -n ingress apply -f "${rbac_path}" >/dev/null 2>&1
  rendered_deployment="$(python3 - <<'PY' "${deployment_path}" "${CLUSTER_DOMAIN}"
import pathlib, sys
path = pathlib.Path(sys.argv[1])
domain = sys.argv[2]
text = path.read_text(encoding="utf-8")
text = text.replace("--domain-filter=example.services", f"--domain-filter={domain}")
print(text, end="")
PY
)"
  printf '%s' "${rendered_deployment}" | "${kubectl_bin}" -n ingress apply -f -
  echo "[phase60] applied external-dns manifests with domain filter ${CLUSTER_DOMAIN}"
}





apply_kube_vip_manifests() {
  local kube_vip_dir="${repo_root}/pods/ingress/kube-vip"
  local ingress_vip_dir="${repo_root}/pods/ingress/ingress-vip"

  if [[ ! -d "${kube_vip_dir}" ]]; then
    fail_local_requirement "missing ${kube_vip_dir}"
  fi
  if [[ ! -d "${ingress_vip_dir}" ]]; then
    fail_local_requirement "missing ${ingress_vip_dir}"
  fi

  echo "[phase60] applying pods/ingress/kube-vip"
  run_or_fail \
    "failed applying pods/ingress/kube-vip" \
    "${kubectl_bin}" -n kube-system apply -k "${kube_vip_dir}"

  echo "[phase60] waiting for kube-vip daemonset rollout"
  run_or_fail \
    "kube-vip daemonset did not become ready" \
    "${kubectl_bin}" -n kube-system rollout status daemonset/kube-vip-ds --timeout="${PHASE60_KUBE_VIP_ROLLOUT_TIMEOUT:-180s}"

  echo "[phase60] applying pods/ingress/ingress-vip"
  run_or_fail \
    "failed applying pods/ingress/ingress-vip" \
    "${kubectl_bin}" -n ingress apply -k "${ingress_vip_dir}"

  echo "[phase60] ensuring ingress-vip cronjob exists"
  run_or_fail \
    "ingress-vip cronjob missing after apply" \
    "${kubectl_bin}" -n ingress get cronjob ingress-vip
}

ensure_routing_frontdoor_vip() {
  local external_dns_hosts="${1:-}"
  local desired_vip=""
  local desired_service_type="LoadBalancer"
  local existing_lb_class=""
  local concrete_vip=""
  local vip_job_name=""
  local effective_pair=""
  local vip_eff=""
  local status_vip_eff=""

  if ! "${kubectl_bin}" create namespace ingress --dry-run=client -o yaml | "${kubectl_bin}" apply -f - >/dev/null; then
    fail_local_requirement "failed to ensure ingress namespace exists"
  fi

  run_or_fail \
    "failed applying kube-vip manifests" \
    apply_kube_vip_manifests

  routing_service_ref="$(wait_for_routing_frontdoor_service || true)"
  if [[ -z "${routing_service_ref}" ]]; then
    fail_local_requirement "missing authoritative ingress front-door Service after wait (expected kube-system/rke2-ingress-nginx-controller or ingress-nginx/ingress-nginx-controller)"
  fi

  routing_service_ns="${routing_service_ref%%/*}"
  routing_service_name="${routing_service_ref##*/}"
  desired_vip="${INGRESS_EXTERNAL_VIP:-${INGRESS_INTERNAL_VIP:-}}"
  existing_lb_class="$(extract_ingress_lb_class "${routing_service_ns}" "${routing_service_name}")"

  echo "[phase60] setting ${routing_service_ref} type=${desired_service_type}"
  run_or_fail \
    "failed setting service type on ${routing_service_ref}" \
    "${kubectl_bin}" -n "${routing_service_ns}" patch svc "${routing_service_name}" --type=merge \
      -p "{\"spec\":{\"type\":\"${desired_service_type}\"}}"

  existing_lb_class="$(extract_ingress_lb_class "${routing_service_ns}" "${routing_service_name}")"
  if [[ -n "${existing_lb_class}" ]]; then
    echo "[phase60] warning: ${routing_service_ref} already has loadBalancerClass=${existing_lb_class}; Phase 50 will not mutate it" >&2
  fi

  if [[ -n "${desired_vip}" ]]; then
    echo "[phase60] pinning ${routing_service_ref} vip=${desired_vip}"
    run_or_fail \
      "failed pinning VIP on ${routing_service_ref}" \
      "${kubectl_bin}" -n "${routing_service_ns}" patch svc "${routing_service_name}" --type=merge \
        -p "{\"spec\":{\"loadBalancerIP\":\"${desired_vip}\"},\"metadata\":{\"annotations\":{\"kube-vip.io/loadbalancerIP\":null,\"kube-vip.io/loadbalancerIPs\":\"${desired_vip}\"}}}"
  else
    echo "[phase60] requesting ${routing_service_ref} vip via DHCP (0.0.0.0)"
    run_or_fail \
      "failed requesting DHCP VIP on ${routing_service_ref}" \
      "${kubectl_bin}" -n "${routing_service_ns}" patch svc "${routing_service_name}" --type=merge \
        -p "{\"spec\":{\"loadBalancerIP\":\"0.0.0.0\"},\"metadata\":{\"annotations\":{\"kube-vip.io/loadbalancerIP\":\"0.0.0.0\",\"kube-vip.io/loadbalancerIPs\":null}}}"

    # The CronJob's five-minute cadence is for ongoing reconciliation. First
    # bootstrap cannot wait for that schedule inside its shorter VIP deadline,
    # so create one job from the same template immediately after requesting DHCP.
    vip_job_name="ingress-vip-bootstrap-$(date +%s)"
    echo "[phase60] starting immediate ingress VIP assignment job ${vip_job_name}"
    run_or_fail \
      "failed starting immediate ingress VIP assignment job" \
      "${kubectl_bin}" -n ingress create job "${vip_job_name}" --from=cronjob/ingress-vip

    concrete_vip="$(wait_for_concrete_ingress_vip "${routing_service_ns}" "${routing_service_name}" "${PHASE60_INGRESS_VIP_WAIT_TIMEOUT:-180}" "${PHASE60_INGRESS_VIP_WAIT_DELAY:-5}" || true)"
    if [[ -z "${concrete_vip}" ]]; then
      fail_local_requirement "failed waiting for concrete ingress VIP assignment on ${routing_service_ref}"
    fi
    echo "[phase60] ${routing_service_ref} assigned vip=${concrete_vip}"
    desired_vip="${concrete_vip}"
    run_or_fail \
      "failed persisting assigned VIP on ${routing_service_ref}" \
      "${kubectl_bin}" -n "${routing_service_ns}" patch svc "${routing_service_name}" --type=merge \
        -p "{\"spec\":{\"loadBalancerIP\":\"${desired_vip}\"},\"metadata\":{\"annotations\":{\"kube-vip.io/loadbalancerIP\":null,\"kube-vip.io/loadbalancerIPs\":\"${desired_vip}\"}}}"
  fi

  if [[ -n "${external_dns_hosts}" ]]; then
    "${kubectl_bin}" -n "${routing_service_ns}" patch svc "${routing_service_name}" --type=merge \
      -p "{\"metadata\":{\"annotations\":{\"external-dns.alpha.kubernetes.io/hostname\":\"${external_dns_hosts}\"}}}" >/dev/null 2>&1 || true
  fi

  effective_pair="$(extract_ingress_lb_settings "${routing_service_ns}" "${routing_service_name}")"
  vip_eff="${effective_pair%%|*}"
  status_vip_eff="${effective_pair#*|}"

  if [[ -z "${vip_eff}" && -n "${status_vip_eff}" ]]; then
    vip_eff="${status_vip_eff}"
  fi
  if [[ -z "${vip_eff}" ]]; then
    echo "[phase60] warning: unable to determine ingress VIP from ${routing_service_ref}; skipping strict VIP/DNS IP match for local domains"
    local_domain_expected_vip=""
  else
    internal_vip_eff="${vip_eff}"
    external_vip_eff="${vip_eff}"
    local_domain_expected_vip="${vip_eff}"
    emit_dns_update_window_notice \
      "${vip_eff}" \
      "$(gitea_local_domain_retry_count)" \
      "${PHASE60_DOMAIN_CHECK_DELAY}"
  fi
  if [[ -z "${internal_vip_eff:-}" ]]; then
    internal_vip_eff="${INGRESS_INTERNAL_VIP:-}"
  fi
  if [[ -z "${external_vip_eff:-}" ]]; then
    external_vip_eff="${INGRESS_EXTERNAL_VIP:-}"
  fi

  write_secret_file ingress_internal_vip "${internal_vip_eff}"
  write_secret_file ingress_external_vip "${external_vip_eff}"

  cat <<EOF | "${kubectl_bin}" -n ingress apply -f - >/dev/null 2>&1 || true
apiVersion: v1
kind: ConfigMap
metadata:
  name: ingress-vip-config
data:
  ingress_internal_vip: "${internal_vip_eff}"
  ingress_external_vip: "${external_vip_eff}"
  ingress_controller_service: "${routing_service_ref}"
EOF
}

apply_secret_delivery_foundation_bridge() {
  local foundation_appset="${1:?foundation ApplicationSet manifest}"

  # BOOTSTRAP-ONLY structural bridge: start the real ApplicationSet with its
  # Git generator narrowed to the four secret-delivery definitions. The same
  # ApplicationSet owns those Applications when its full generator is applied
  # below, avoiding a second chart-values or ownership contract.
  echo "[phase60] installing secret-delivery foundation before ApplicationSet handoff"
  bootstrap_diag_record \
    "phase=phase60" \
    "step=handoff" \
    "component=secret-delivery-foundation" \
    "operation=foundation-start" \
    "severity=info" \
    "summary=installing CSI driver, OpenBao provider, External Secrets, and OpenBao store before ApplicationSet handoff" \
    "log_path=${BOOTSTRAP_DIAG_LOG_PATH}"
  if "${kubectl_bin}" -n argocd get applicationset apps >/dev/null 2>&1; then
    # Never contract an existing steady-state set: removing generator entries
    # can delete its Applications. An interrupted first run already has the
    # narrowed set, while a rerun has the full set; both can be observed safely.
    echo "[phase60] ApplicationSet/apps already exists; preserving its generator while checking foundation readiness"
  else
    "${kubectl_bin}" -n argocd apply -f "${foundation_appset}"
  fi

  BOOTSTRAP_SECRET_DELIVERY_FOUNDATION_TIMEOUT_SECONDS="${PHASE60_SECRET_DELIVERY_FOUNDATION_TIMEOUT_SECONDS}" \
    bootstrap_wait_for_secret_delivery_foundation \
      "${kubectl_bin}" "secret-delivery-foundation"
  # The first-boot ApplicationSet applied after this bridge adds Gitea's
  # projected credential volume and intentionally recreates its single-writer
  # pod. The realization gate installs the hook only after that rollout is healthy.
  bootstrap_diag_record \
    "phase=phase60" \
    "step=handoff" \
    "component=secret-delivery-foundation" \
    "operation=foundation-ready" \
    "severity=info" \
    "summary=secret-delivery foundation ready before ApplicationSet handoff" \
    "log_path=${BOOTSTRAP_DIAG_LOG_PATH}"
}

reconcile_argocd_bootstrap_repo() {
  local repo_url="${1:-}"
  local repo_username="${2:-}"
  local repo_token="${3:-}"
  local repo_branch="${4:-HEAD}"
  local repo_path="${5:-pods/argocd}"
  local bootstrap_dir="${repo_root}/pods/argocd/bootstrap"
  local rendered_dir=""

  if [[ -z "${repo_url}" ]]; then
    echo "[phase60] Argo CD bootstrap repo URL is empty; refusing reconciliation" >&2
    return 1
  fi

  echo "[phase60] reconciling Argo CD bootstrap repo -> ${repo_url}"

  if [[ -n "${repo_token}" ]]; then
    seed_openbao_app_fields argocd/repository "${openbao_token:-}" \
      "url=${repo_url}" \
      "username=${repo_username}" \
      "password=${repo_token}" \
      "branch=${repo_branch}"
    if "${kubectl_bin}" -n argocd get externalsecret argocd-repo-https >/dev/null 2>&1; then
      bootstrap_wait_for_external_secret_delivery \
        "${kubectl_bin}" argocd argocd-repo-https argocd-repo-https argocd
      bootstrap_wait_for_external_secret_delivery \
        "${kubectl_bin}" argocd argocd-repository-bootstrap argocd-repository-bootstrap argocd
    else
      # BOOTSTRAP-ONLY structural bridge: Argo needs this repository before it
      # can apply the ESO Applications that will own it on every later run.
      cat <<EOF | "${kubectl_bin}" -n argocd apply -f -
apiVersion: v1
kind: Secret
metadata:
  name: argocd-repo-https
  namespace: argocd
  labels:
    argocd.argoproj.io/secret-type: repo-creds
type: Opaque
stringData:
  url: ${repo_url}
  username: ${repo_username}
  password: ${repo_token}
  type: git
---
apiVersion: v1
kind: Secret
metadata:
  name: argocd-repository-bootstrap
  namespace: argocd
  labels:
    argocd.argoproj.io/secret-type: repository
type: Opaque
stringData:
  url: ${repo_url}
  username: ${repo_username}
  password: ${repo_token}
  type: git
  name: bootstrap-gitea
EOF
    fi
  fi

  "${kubectl_bin}" -n argocd delete application argocd --ignore-not-found >/dev/null 2>&1 || true

  if [[ ! -f "${bootstrap_dir}/app-of-apps.yaml" || ! -f "${bootstrap_dir}/applicationset.yaml" ]]; then
    echo "[phase60] bootstrap Argo CD manifests missing under ${bootstrap_dir}" >&2
    return 1
  fi

  rendered_dir="$(mktemp -d)"
  bootstrap_control_pair_render_gitops_manifests \
    "${repo_root}" "${rendered_dir}" "${repo_url}" "${repo_branch}"

  apply_secret_delivery_foundation_bridge "${rendered_dir}/applicationset-foundation.yaml"
  # The complete allowlist includes the secret foundation above plus the named
  # Phase 50-70 workloads. Everything else remains ungenerated until firstboot
  # writes its success marker and restores the full root Application.
  "${kubectl_bin}" -n argocd apply -f "${rendered_dir}/app-of-apps-held.yaml"
  "${kubectl_bin}" -n argocd apply -f "${rendered_dir}/applicationset-firstboot.yaml"
  rm -rf "${rendered_dir}"
}

reconcile_pre_openbao_application_repo() {
  local repo_url="${1:-}"
  local repo_branch="${2:-HEAD}"
  local repo_path="${3:-pods/argocd/platform/pre-openbao}"

  if [[ -z "${repo_url}" ]]; then
    echo "[phase60] pre-openbao repo reconciliation skipped: repo URL missing" >&2
    return 1
  fi

  if ! "${kubectl_bin}" -n argocd get application platform-pre-openbao >/dev/null 2>&1; then
    echo "[phase60] pre-openbao application not present yet; skipping repo handoff"
    return 0
  fi

  cat <<EOF | "${kubectl_bin}" -n argocd apply -f -
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: platform-pre-openbao
  namespace: argocd
spec:
  source:
    repoURL: ${repo_url}
    targetRevision: ${repo_branch}
    path: ${repo_path}
EOF
}

verify_gitea_gitops_handoff() {
  local repo_url="${1:-}"
  local repo_username="${2:-}"
  local repo_token="${3:-}"
  local repo_branch="${4:-HEAD}"
  local pre_openbao_path="${5:-pods/argocd/platform/pre-openbao}"
  local app_repo_url=""
  local set_repo_url=""
  local secret_repo_url=""
  local pre_openbao_repo_url=""
  local pre_openbao_repo_path=""
  local askpass=""
  local refs_output=""

  if [[ -z "${repo_url}" ]]; then
    echo "[phase60] GitOps handoff verification failed: repo URL missing" >&2
    return 1
  fi

  app_repo_url="$("${kubectl_bin}" -n argocd get application app-of-apps -o jsonpath='{.spec.source.repoURL}' 2>/dev/null || true)"
  set_repo_url="$("${kubectl_bin}" -n argocd get applicationset apps -o jsonpath='{.spec.generators[0].git.repoURL}' 2>/dev/null || true)"
  secret_repo_url="$("${kubectl_bin}" -n argocd get secret argocd-repository-bootstrap -o jsonpath='{.stringData.url}' 2>/dev/null || true)"
  if [[ -z "${secret_repo_url}" ]]; then
    secret_repo_url="$("${kubectl_bin}" -n argocd get secret argocd-repository-bootstrap -o jsonpath='{.data.url}' 2>/dev/null | base64 -d 2>/dev/null || true)"
  fi
  pre_openbao_repo_url="$("${kubectl_bin}" -n argocd get application platform-pre-openbao -o jsonpath='{.spec.source.repoURL}' 2>/dev/null || true)"
  pre_openbao_repo_path="$("${kubectl_bin}" -n argocd get application platform-pre-openbao -o jsonpath='{.spec.source.path}' 2>/dev/null || true)"

  if [[ "${app_repo_url}" != "${repo_url}" ]]; then
    echo "[phase60] GitOps handoff verification failed: app-of-apps repoURL=${app_repo_url:-<empty>} expected=${repo_url}" >&2
    return 1
  fi
  if [[ "${set_repo_url}" != "${repo_url}" ]]; then
    echo "[phase60] GitOps handoff verification failed: applicationset repoURL=${set_repo_url:-<empty>} expected=${repo_url}" >&2
    return 1
  fi
  if [[ "${secret_repo_url}" != "${repo_url}" ]]; then
    echo "[phase60] GitOps handoff verification failed: argocd-repository-bootstrap url=${secret_repo_url:-<empty>} expected=${repo_url}" >&2
    return 1
  fi
  if [[ -n "${pre_openbao_repo_url}" && "${pre_openbao_repo_url}" != "${repo_url}" ]]; then
    echo "[phase60] GitOps handoff verification failed: platform-pre-openbao repoURL=${pre_openbao_repo_url} expected=${repo_url}" >&2
    return 1
  fi
  if [[ -n "${pre_openbao_repo_path}" && "${pre_openbao_repo_path}" != "${pre_openbao_path}" ]]; then
    echo "[phase60] GitOps handoff verification failed: platform-pre-openbao path=${pre_openbao_repo_path} expected=${pre_openbao_path}" >&2
    return 1
  fi

  if [[ -n "${repo_token}" && -n "${repo_username}" ]] && printf '%s' "${repo_url}" | grep -qE '^https?://'; then
    if ! gitea_repo_has_readable_refs_via_local_portforward "${repo_url}" "${repo_username}" "${repo_token}"; then
      echo "[phase60] GitOps handoff verification failed: gitea repo has no readable refs via local Gitea path for ${repo_url}" >&2
      return 1
    fi
    askpass="$(mktemp /tmp/gitea-gitops-askpass.XXXXXX)"
    cat >"${askpass}" <<'SH'
#!/bin/sh
case "$1" in
  *sername*) printf '%s\n' "${GIT_ASKPASS_USERNAME:-}" ;;
  *) printf '%s\n' "${GIT_ASKPASS_PASSWORD:-}" ;;
esac
SH
    chmod 0700 "${askpass}"
    refs_output="$(
      GIT_ASKPASS="${askpass}" \
      GIT_ASKPASS_USERNAME="${repo_username}" \
      GIT_ASKPASS_PASSWORD="${repo_token}" \
      GIT_TERMINAL_PROMPT=0 \
      git ls-remote "${repo_url}" "refs/heads/*" 2>/dev/null || true
    )"
    rm -f "${askpass}" >/dev/null 2>&1 || true
    if [[ -z "${refs_output}" ]]; then
      echo "[phase60] WARNING: gitea repo refs are readable via local Gitea path but not yet via canonical repo URL ${repo_url}; continuing (likely DNS/ingress convergence)" >&2
    fi
  fi

  echo "[phase60] verified GitOps handoff: Gitea repo is seeded and Argo CD points at ${repo_url} (${repo_branch})"
}



ensure_gitea_admin_secret() {
  local admin_password="${1:-}"
  if [[ -z "${admin_password}" ]]; then
    echo "[phase60] Gitea admin password missing; cannot bootstrap Gitea via Argo" >&2
    return 1
  fi

  # Gitea mounts its CSI class before chart init containers run. Seed OpenBao
  # first and let CSI create the admin delivery copy rather than writing it
  # directly after the handoff.
  seed_openbao_app_fields gitea/admin "${openbao_token:-}" \
    username=gitea-admin \
    "password=${admin_password}" \
    email=gitea-admin@example.com
}

configure_gitea_push_mirror() {
  configure_gitea_push_mirror_from_openbao "phase60" "$@"
}
ensure_gitea_actions_runner() {
  local runner_token="${1:-}"
  local instance_url="${2:-${GITEA_INTERNAL_URL:-}}"
  local runner_name="${3:-bootstrap-runner}"
  local runner_image="${GITEA_RUNNER_IMAGE:-gitea/runner:2.2.0@sha256:968b93c034b6231be037b8abce159dedbf7eb16adbc79ee2b1555c0eea31a4d3}"
  local dind_image="${GITEA_RUNNER_DIND_IMAGE:-docker:29.6.2-dind@sha256:bfec1f5159c63a81ca6fdedbd81404d2c0e16378ed0feec3bb3fbf3998847659}"
  local runner_labels="${GITEA_RUNNER_LABELS:-ubuntu-latest:docker://gitea/runner-images:ubuntu-latest,ubuntu-24.04:docker://gitea/runner-images:ubuntu-24.04,ubuntu-22.04:docker://gitea/runner-images:ubuntu-22.04}"

  if [[ -z "${runner_token}" ]]; then
    echo "[phase60] Gitea runner token missing; cannot deploy actions runner" >&2
    return 1
  fi
  if [[ -z "${instance_url}" ]]; then
    echo "[phase60] Gitea instance URL missing; cannot deploy actions runner" >&2
    return 1
  fi

  "${kubectl_bin}" create namespace gitea --dry-run=client -o yaml | "${kubectl_bin}" apply -f - >/dev/null
  seed_openbao_app_fields gitea/actions-runner "${openbao_token:-}" "token=${runner_token}"
  if "${kubectl_bin}" -n gitea get externalsecret gitea-actions-runner >/dev/null 2>&1; then
    bootstrap_wait_for_external_secret_delivery \
      "${kubectl_bin}" gitea gitea-actions-runner gitea-actions-runner gitea-actions-runner
  else
    # BOOTSTRAP-ONLY structural bridge until the post-OpenBao GitOps app
    # applies runner-external-secret.yaml. ESO owns every later delivery.
    "${kubectl_bin}" -n gitea create secret generic gitea-actions-runner \
      --from-literal=token="${runner_token}" --dry-run=client -o yaml \
      | "${kubectl_bin}" -n gitea apply -f - >/dev/null
  fi

  cat <<EOF | "${kubectl_bin}" -n gitea apply -f -
apiVersion: apps/v1
kind: Deployment
metadata:
  name: gitea-actions-runner
  namespace: gitea
  annotations:
    secret.reloader.stakater.com/reload: gitea-actions-runner
    # CI jobs run inside the docker container and use far more memory than the runner idles at,
    # so a limit well above the request is deliberate, not a sizing mistake.
    adaetum.io/accepted: memory-ratio,over-provisioned
spec:
  replicas: 1
  selector:
    matchLabels:
      app: gitea-actions-runner
  template:
    metadata:
      labels:
        app: gitea-actions-runner
    spec:
      restartPolicy: Always
      volumes:
        - name: runner-data
          emptyDir: {}
        - name: docker-run
          emptyDir: {}
        - name: docker-lib
          emptyDir: {}
      containers:
        - name: docker
          image: ${dind_image}
          securityContext:
            privileged: true
          # Idle it uses ~55Mi; builds are what size the limit. No CPU limit (builds should not throttle).
          resources:
            requests:
              cpu: 50m
              memory: 128Mi
            limits:
              memory: 2Gi
          env:
            - name: DOCKER_TLS_CERTDIR
              value: ""
          volumeMounts:
            - name: docker-run
              mountPath: /var/run
            - name: docker-lib
              mountPath: /var/lib/docker
        - name: runner
          image: ${runner_image}
          resources:
            requests:
              cpu: 20m
              memory: 64Mi
            limits:
              memory: 256Mi
          env:
            - name: DOCKER_HOST
              value: unix:///var/run/docker.sock
            - name: GITEA_INSTANCE_URL
              value: ${instance_url}
            - name: GITEA_RUNNER_NAME
              value: ${runner_name}
            - name: GITEA_RUNNER_LABELS
              value: ${runner_labels}
            - name: GITEA_RUNNER_REGISTRATION_TOKEN
              valueFrom:
                secretKeyRef:
                  name: gitea-actions-runner
                  key: token
          volumeMounts:
            - name: runner-data
              mountPath: /data
            - name: docker-run
              mountPath: /var/run
EOF

  "${kubectl_bin}" -n gitea rollout status deployment/gitea-actions-runner --timeout=300s >/dev/null
  echo "[phase60] ensured Gitea actions runner deployment with labels ${runner_labels}"
}



verify_gitea_seed_branch_tip() {
  local repo_branch="${1:-}"
  local expected_tip="${2:-}"
  local pushed_refs="${3:-}"
  local actual_tip=""

  if [[ -z "${repo_branch}" || "${repo_branch}" == "HEAD" || -z "${expected_tip}" ]]; then
    echo "[phase60] cannot verify an unresolved Gitea seed branch tip" >&2
    return 1
  fi
  actual_tip="$(
    awk -v ref="refs/heads/${repo_branch}" '$2 == ref { print $1; exit }' <<<"${pushed_refs}"
  )"
  if [[ -z "${actual_tip}" ]]; then
    echo "[phase60] mirrored Gitea repo is missing refs/heads/${repo_branch}" >&2
    return 1
  fi
  if [[ "${actual_tip}" != "${expected_tip}" ]]; then
    echo "[phase60] mirrored Gitea branch tip mismatch for ${repo_branch}: source=${expected_tip} target=${actual_tip}" >&2
    return 1
  fi
  echo "[phase60] verified mirrored Gitea branch tip ${repo_branch}@${actual_tip:0:12}"
}


seed_gitea_bootstrap_repo() {
  local admin_password="${1:-}"
  local canonical_url="${2:-}"
  local source_repo_url="${3:-}"
  local source_repo_branch="${4:-}"
  local source_repo_token="${5:-}"
  local target_owner="${6:-gitea-admin}"
  local target_repo="${7:-cluster}"

  if [[ -z "${admin_password}" || -z "${canonical_url}" ]]; then
    echo "[phase60] missing inputs for Gitea seed helper" >&2
    return 1
  fi

  local pod=""
  local pf_port=""
  local pf_log=""
  local pf_pid=""
  local base_url=""
  local admin_token=""
  local tmp_dir=""
  local clone_url=""
  local detected_branch=""
  local askpass=""
  local source_askpass=""
  local source_repo_username=""
  local gitea_git_url=""
  local argocd_git_url=""
  local gitea_git_token=""
  local gitea_repo_username_for_git=""
  local seeded_from_remote="0"
  local cloned_remote_repo="0"
  local repo_exists="0"
  local repo_has_refs="0"
  local repo_meta=""
  local skip_remote_when_present="${GITEA_SEED_SKIP_REMOTE_IF_PRESENT:-1}"
  local trust_gitea_repo="${GITEA_SEED_TRUST_EXISTING_GITEA:-0}"
  local render_branch=""
  local source_repo_token_source="none"
  local source_repo_username_source="none"
  local github_app_token=""
  local expected_branch_tip=""

  github_app_refresh_repo_auth || true
  if [[ -z "${source_repo_token}" ]]; then
    if [[ -n "${GITEA_SEED_SOURCE_TOKEN:-}" ]]; then
      source_repo_token="${GITEA_SEED_SOURCE_TOKEN}"
      source_repo_token_source="GITEA_SEED_SOURCE_TOKEN"
    elif [[ -n "${ARGOCD_GITHUB_TOKEN:-}" ]]; then
      source_repo_token="${ARGOCD_GITHUB_TOKEN}"
      source_repo_token_source="ARGOCD_GITHUB_TOKEN"
    fi
  fi
  if [[ -n "${GITEA_SEED_SOURCE_USERNAME:-}" ]]; then
    source_repo_username="${GITEA_SEED_SOURCE_USERNAME}"
    source_repo_username_source="GITEA_SEED_SOURCE_USERNAME"
  elif [[ -n "${ARGOCD_GITHUB_USERNAME:-}" ]]; then
    source_repo_username="${ARGOCD_GITHUB_USERNAME}"
    source_repo_username_source="ARGOCD_GITHUB_USERNAME"
  fi

  if [[ -n "${source_repo_url}" ]] && printf '%s' "${source_repo_url}" | grep -qE '^https://github.com/'; then
    if [[ -n "${GITHUB_APP_ID:-}" && -n "${GITHUB_APP_INSTALLATION_ID:-}" && -n "${GITHUB_APP_PRIVATE_KEY_B64:-}" ]]; then
      if [[ -z "${source_repo_token}" ]]; then
        github_app_token="$(github_app_mint_token || true)"
      elif ! github_token_looks_like_pat "${source_repo_token}"; then
        github_app_token="$(github_app_mint_token || true)"
      fi
      if [[ -n "${github_app_token}" ]]; then
        source_repo_token="${github_app_token}"
        source_repo_token_source="github-app-installation-token"
        source_repo_username="x-access-token"
        source_repo_username_source="github-app-installation-token"
      fi
    fi
  fi

  cleanup_seed() {
    if [[ -n "${pf_pid:-}" ]]; then
      kill "${pf_pid}" >/dev/null 2>&1 || true
      wait "${pf_pid}" >/dev/null 2>&1 || true
    fi
    if [[ -n "${pf_log:-}" ]]; then
      rm -f "${pf_log}" >/dev/null 2>&1 || true
    fi
    if [[ -n "${tmp_dir:-}" ]]; then
      rm -rf "${tmp_dir}" >/dev/null 2>&1 || true
    fi
  }
  trap cleanup_seed RETURN

  for selector in \
    'app.kubernetes.io/instance=gitea,app.kubernetes.io/name=gitea' \
    'app=gitea'
  do
    pod="$("${kubectl_bin}" -n gitea get pod -l "${selector}" --field-selector=status.phase=Running \
      -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{range .status.conditions[?(@.type=="Ready")]}{.status}{"\n"}{end}{end}' 2>/dev/null \
      | awk '$2 == "True" {print $1; exit}' || true)"
    if [[ -n "${pod}" ]]; then
      break
    fi
  done
  if [[ -z "${pod}" ]]; then
    echo "[phase60] no ready Gitea pod found for repo seed" >&2
    return 1
  fi

  pf_port="$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
  pf_log="$(mktemp /tmp/gitea-seed-portforward.XXXXXX.log)"
  "${kubectl_bin}" -n gitea port-forward "pod/${pod}" "${pf_port}:3000" >"${pf_log}" 2>&1 &
  pf_pid=$!
  base_url="http://127.0.0.1:${pf_port}"
  pf_ready=0
  for _ in $(seq 1 60); do
    if curl -fsS --connect-timeout 2 --max-time 5 "${base_url}/api/v1/version" >/dev/null 2>&1; then
      pf_ready=1
      break
    fi
    sleep 2
  done
  if [[ "${pf_ready}" != "1" ]] && ! curl -fsS --connect-timeout 3 --max-time 10 "${base_url}/api/v1/version" >/dev/null 2>&1; then
    echo "[phase60] Gitea seed port-forward did not become ready; log follows" >&2
    cat "${pf_log}" >&2
    return 1
  fi

  "${kubectl_bin}" -n gitea exec "${pod}" -c gitea -- gitea admin user change-password \
    --username gitea-admin \
    --password "${admin_password}" >/dev/null 2>&1 || { echo "[phase60] Gitea admin password change failed; target password may already be set, but this was not verified" >&2; return 1; }
  "${kubectl_bin}" -n gitea exec "${pod}" -c gitea -- gitea admin user must-change-password --unset gitea-admin \
    >/dev/null 2>&1 || { echo "[phase60] Gitea must-change-password clearing failed" >&2; return 1; }

  admin_token="$("${kubectl_bin}" -n gitea exec "${pod}" -c gitea -- sh -lc '
    gitea admin user generate-access-token --username "gitea-admin" --token-name "argocd" --scopes "all" --raw 2>/dev/null \
      | awk "NF{line=\$0} END{print line}"
  ' 2>/dev/null | tr -d '\r\n' || true)"
  if [[ -z "${admin_token}" ]]; then
    admin_token="$("${kubectl_bin}" -n gitea exec "${pod}" -c gitea -- sh -lc '
      gitea admin user generate-access-token --username "gitea-admin" --token-name "argocd-$(date +%s)" --scopes "all" --raw 2>/dev/null \
        | awk "NF{line=\$0} END{print line}"
    ' 2>/dev/null | tr -d '\r\n' || true)"
  fi
  if [[ -z "${admin_token}" ]]; then
    echo "[phase60] failed to mint bootstrap Gitea API token" >&2
    return 1
  fi

  repo_status="$(curl -sS -o /dev/null -w '%{http_code}' --connect-timeout 3 --max-time 10 -H "Authorization: token ${admin_token}" "${base_url}/api/v1/repos/${target_owner}/${target_repo}" || true)"
  if [[ "${repo_status}" == "200" ]]; then
    repo_exists="1"
  elif [[ "${repo_status}" == "404" ]]; then
    curl -fsS -H "Authorization: token ${admin_token}" -X POST "${base_url}/api/v1/user/repos" \
      -H "Content-Type: application/json" \
      -d "{\"name\":\"${target_repo}\",\"private\":true}" >/dev/null
  else
    echo "[phase60] Gitea repo lookup failed with HTTP status ${repo_status:-unknown}" >&2
    return 1
  fi

  tmp_dir="$(mktemp -d)"
  gitea_git_url="${canonical_url}${target_owner}/${target_repo}.git"
  argocd_git_url="$(argocd_gitea_repo_url "${target_owner}" "${target_repo}")"
  clone_url=""
  if [[ "${repo_exists}" == "1" ]]; then
    repo_meta="$(curl -fsS -H "Authorization: token ${admin_token}" "${base_url}/api/v1/repos/${target_owner}/${target_repo}" 2>/dev/null || true)"
    if [[ -n "${repo_meta}" ]]; then
      repo_has_refs="$(
        printf '%s' "${repo_meta}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin)
except Exception:
  print("0")
  raise SystemExit(0)
empty=data.get("empty")
size=data.get("size")
default_branch=(data.get("default_branch") or "").strip()
has_refs=(empty is False) or (isinstance(size,int) and size > 0) or bool(default_branch)
print("1" if has_refs else "0")
PY
      )"
      if [[ "${repo_has_refs}" == "1" && ( -z "${source_repo_branch}" || "${source_repo_branch}" == "HEAD" ) ]]; then
        source_repo_branch="$(
          printf '%s' "${repo_meta}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin)
  print((data.get("default_branch") or "").strip())
except Exception:
  print("")
PY
        )"
      fi
    fi
    case "${skip_remote_when_present}" in
      0|false|FALSE|no|NO|off|OFF) ;;
      *)
        if [[ "${repo_has_refs}" == "1" ]]; then
          echo "[phase60] target repo already exists in Gitea with refs; skipping remote reseed"
          seeded_from_remote="1"
        fi
      ;;
    esac
  fi
  if [[ "${seeded_from_remote}" != "1" && "${trust_gitea_repo}" != "0" && "${trust_gitea_repo}" != "false" && "${trust_gitea_repo}" != "FALSE" && "${trust_gitea_repo}" != "no" && "${trust_gitea_repo}" != "NO" && "${trust_gitea_repo}" != "off" && "${trust_gitea_repo}" != "OFF" ]]; then
    if [[ "${repo_exists}" == "1" && "${repo_has_refs}" == "1" ]]; then
      echo "[phase60] trusting existing Gitea bootstrap repo with refs; skipping remote reseed"
      seeded_from_remote="1"
      source_repo_branch="${source_repo_branch:-${ARGOCD_REPO_BRANCH:-HEAD}}"
    fi
  fi
  if [[ -n "${source_repo_url}" ]]; then
    clone_url="${source_repo_url}"
    if [[ -n "${source_repo_token}" ]] && printf '%s' "${source_repo_url}" | grep -qE '^https://github.com/'; then
      if [[ -z "${source_repo_username}" || "${source_repo_username}" == "oauth2" ]]; then
        if github_token_looks_like_pat "${source_repo_token}"; then
          source_repo_username="$(infer_github_login_from_token "${source_repo_token}" || true)"
          [[ -n "${source_repo_username}" ]] || source_repo_username="$(infer_repo_owner_from_url "${source_repo_url}")"
          [[ -n "${source_repo_username}" ]] || source_repo_username="${GITEA_SEED_SOURCE_USERNAME:-${ARGOCD_GITHUB_USERNAME:-github-user}}"
          source_repo_username_source="${source_repo_username_source:-auto-inferred-pat-login}"
        else
          source_repo_username="x-access-token"
          source_repo_username_source="auto-x-access-token"
        fi
      fi
    elif [[ -z "${source_repo_token}" ]] && printf '%s' "${source_repo_url}" | grep -qE '^https://github.com/'; then
      phase60_log_source_repo_auth "${source_repo_url}" "${source_repo_username}" "${source_repo_token}" "${source_repo_token_source}" "${source_repo_username_source}"
      echo "[phase60] ERROR: GitHub source repo auth missing for ${source_repo_url}" >&2
      echo "[phase60] set GITEA_SEED_SOURCE_TOKEN or provide GITHUB_APP_ID, GITHUB_APP_INSTALLATION_ID, and GITHUB_APP_PRIVATE_KEY_B64 in the runtime payload" >&2
      return 1
    fi
  fi

  phase60_log_source_repo_auth "${source_repo_url}" "${source_repo_username}" "${source_repo_token}" "${source_repo_token_source}" "${source_repo_username_source}"

  if [[ "${seeded_from_remote}" != "1" && -n "${clone_url}" ]]; then
    git_ls_remote_rc=0
    git_clone_rc=0
    if [[ -n "${source_repo_token}" && -n "${source_repo_username}" ]] && printf '%s' "${clone_url}" | grep -qE '^https://'; then
      source_askpass="${tmp_dir}/source-askpass.sh"
      cat >"${source_askpass}" <<'SH'
#!/bin/sh
case "$1" in
  *sername*) printf '%s\n' "${GIT_ASKPASS_USERNAME:-}" ;;
  *) printf '%s\n' "${GIT_ASKPASS_PASSWORD:-}" ;;
esac
SH
      chmod 0700 "${source_askpass}"
      GIT_ASKPASS="${source_askpass}" \
        GIT_ASKPASS_USERNAME="${source_repo_username}" \
        GIT_ASKPASS_PASSWORD="${source_repo_token}" \
        GIT_TERMINAL_PROMPT=0 \
        git ls-remote --symref "${clone_url}" HEAD >/tmp/gitea-seed-head.txt 2>/tmp/gitea-seed-lsremote.err || git_ls_remote_rc=$?
    else
      git ls-remote --symref "${clone_url}" HEAD >/tmp/gitea-seed-head.txt 2>/tmp/gitea-seed-lsremote.err || git_ls_remote_rc=$?
    fi
    if [[ "${git_ls_remote_rc}" == "0" ]]; then
      detected_branch="$(awk '/^ref:/ {sub("^refs/heads/","",$2); print $2; exit}' /tmp/gitea-seed-head.txt)"
      rm -f /tmp/gitea-seed-head.txt /tmp/gitea-seed-lsremote.err
      if [[ -z "${source_repo_branch}" || "${source_repo_branch}" == "HEAD" ]]; then
        source_repo_branch="${detected_branch:-HEAD}"
      fi

      echo "[phase60] seeding Gitea repo from remote source ${source_repo_url}"
      if [[ -n "${source_repo_token}" && -n "${source_repo_username}" ]] && printf '%s' "${clone_url}" | grep -qE '^https://'; then
        GIT_ASKPASS="${source_askpass}" \
          GIT_ASKPASS_USERNAME="${source_repo_username}" \
          GIT_ASKPASS_PASSWORD="${source_repo_token}" \
          GIT_TERMINAL_PROMPT=0 \
          git clone --mirror "${clone_url}" "${tmp_dir}/repo.git" >/dev/null 2>&1 || git_clone_rc=$?
      else
        git clone --mirror "${clone_url}" "${tmp_dir}/repo.git" >/dev/null 2>&1 || git_clone_rc=$?
      fi
      if [[ "${git_clone_rc}" == "0" ]]; then
        cloned_remote_repo="1"
        seeded_from_remote="1"
        expected_branch_tip="$(
          git -C "${tmp_dir}/repo.git" rev-parse --verify "refs/heads/${source_repo_branch}^{commit}" 2>/dev/null || true
        )"
        if [[ -z "${expected_branch_tip}" ]]; then
          echo "[phase60] ERROR: source repo does not contain refs/heads/${source_repo_branch}" >&2
          return 1
        fi
      else
        echo "[phase60] ERROR: remote repo clone failed for ${source_repo_url}" >&2
        return 1
      fi
    else
      echo "[phase60] ERROR: remote repo probe failed for ${source_repo_url}" >&2
      cat /tmp/gitea-seed-lsremote.err >&2 || true
      rm -f /tmp/gitea-seed-head.txt /tmp/gitea-seed-lsremote.err
      return 1
    fi
  fi

  if [[ "${seeded_from_remote}" != "1" ]]; then
    echo "[phase60] no usable Gitea repo or remote source repo for seed; offline fallback is disabled" >&2
    return 1
  fi

  if [[ -n "${clone_url}" && "${cloned_remote_repo}" == "1" ]]; then
    local git_push_rc=0
    local pushed_refs=""
    askpass="${tmp_dir}/askpass.sh"
    cat >"${askpass}" <<'SH'
#!/bin/sh
case "$1" in
  *sername*) printf '%s\n' "${GIT_ASKPASS_USERNAME:-}" ;;
  *) printf '%s\n' "${GIT_ASKPASS_PASSWORD:-}" ;;
esac
SH
    chmod 0700 "${askpass}"
    (
      cd "${tmp_dir}/repo.git"
      git remote remove gitea >/dev/null 2>&1 || true
      git remote add gitea "${base_url}/${target_owner}/${target_repo}.git"
      GIT_ASKPASS="${askpass}" \
        GIT_ASKPASS_USERNAME="gitea-admin" \
        GIT_ASKPASS_PASSWORD="${admin_token}" \
        GIT_TERMINAL_PROMPT=0 \
        git push --mirror gitea >/dev/null 2>&1
    ) || git_push_rc=$?
    if [[ "${git_push_rc}" != "0" ]]; then
      echo "[phase60] ERROR: failed to mirror-push seeded repo into Gitea" >&2
      return 1
    fi
    pushed_refs="$(
      GIT_ASKPASS="${askpass}" \
        GIT_ASKPASS_USERNAME="gitea-admin" \
        GIT_ASKPASS_PASSWORD="${admin_token}" \
        GIT_TERMINAL_PROMPT=0 \
        git ls-remote "${base_url}/${target_owner}/${target_repo}.git" "refs/heads/*" 2>/dev/null || true
    )"
    if [[ -z "${pushed_refs}" ]]; then
      echo "[phase60] ERROR: mirrored repo push completed but Gitea still exposes no readable refs" >&2
      return 1
    fi
    verify_gitea_seed_branch_tip \
      "${source_repo_branch}" "${expected_branch_tip}" "${pushed_refs}" || return 1
  fi

  reconcile_gitea_repo_default_branch \
    "${base_url}" "${admin_token}" "${target_owner}" "${target_repo}" "${source_repo_branch}" || return 1

  echo "[phase60] bootstrap repo auto-render disabled; using seeded repo state as-is"

  write_secret_file argocd_repo_url "${argocd_git_url}"
  gitea_git_token="$(gitea_git_token_effective || true)"
  gitea_repo_username_for_git="${gitea_repo_username_effective:-gitea-admin}"
  write_secret_file argocd_repo_username "${gitea_repo_username_for_git}"
  write_secret_file argocd_repo_token "${gitea_git_token:-${admin_token}}"
  write_secret_file argocd_repo_branch "${source_repo_branch:-HEAD}"
  if [[ -n "${clone_url}" && "${seeded_from_remote}" == "1" ]]; then
    echo "[phase60] Gitea repo seeded -> ${gitea_git_url}"
  else
    echo "[phase60] Gitea repo selected -> ${gitea_git_url}"
  fi
  echo "[phase60] Argo CD repo source -> ${argocd_git_url}"
}

fail_local_requirement() {
  if [[ "${PHASE60_WARNING_ONLY}" == "1" ]]; then
    echo "[phase60] WARNING: $*" >&2
    bootstrap_diag_record \
      "phase=phase60" \
      "step=${PHASE60_CURRENT_STEP:-phase60}" \
      "component=${PHASE60_CURRENT_COMPONENT:-phase60}" \
      "operation=requirement-warning" \
      "severity=warning" \
      "failure_kind=$(bootstrap_diag_classify_failure_kind "$*")" \
      "summary=$*" \
      "log_path=${BOOTSTRAP_DIAG_LOG_PATH}" \
      "realization=$([[ "${PHASE60_MODE}" == "realize" ]] && echo true || echo false)"
    return 0
  fi
  phase60_last_error_line="${BASH_LINENO[0]:-unknown}"
  phase60_last_error_cmd="$*"
  echo "[phase60] ERROR: $*" >&2
  bootstrap_diag_record \
    "phase=phase60" \
    "step=${PHASE60_CURRENT_STEP:-phase60}" \
    "component=${PHASE60_CURRENT_COMPONENT:-phase60}" \
    "operation=requirement-failed" \
    "severity=error" \
    "failure_kind=$(bootstrap_diag_classify_failure_kind "$*")" \
    "summary=$*" \
    "log_path=${BOOTSTRAP_DIAG_LOG_PATH}" \
    "realization=$([[ "${PHASE60_MODE}" == "realize" ]] && echo true || echo false)"
  exit 1
}

run_or_fail() {
  local desc="${1:?description}"
  shift
  PHASE60_CURRENT_STEP="${desc}"
  local started=$SECONDS
  bootstrap_diag_step step-start "${desc#failed }" "${started}"
  if "$@"; then
    bootstrap_diag_step step-complete "${desc#failed }" "${started}" 0
  else
    bootstrap_diag_step step-failed "${desc#failed }" "${started}" "$?" error
    fail_local_requirement "${desc}"
  fi
}

phase60_component_debug_dump() {
  local component="${1:?component}"
  local reason="${2:-unknown}"
  local log_path="${3:?log_path}"
  local evidence_path=""
  shift 3

  evidence_path="$(bootstrap_diag_capture_evidence_path "${component}" "${reason}")"
  mkdir -p "$(dirname "${log_path}")" 2>/dev/null || true
  {
    "$@"
  } >>"${log_path}" 2>&1
  cat "${log_path}" >/dev/null 2>&1 || true
  if [[ -f "${log_path}" ]]; then
    tail -n 400 "${log_path}" >"${evidence_path}" 2>/dev/null || cp -f "${log_path}" "${evidence_path}" 2>/dev/null || true
  fi
  bootstrap_diag_record_file_event \
    "${component}" \
    "${component}-${reason}" \
    "captured ${component} diagnostics (${reason})" \
    "${evidence_path}:${log_path}" \
    "warning" \
    "kubernetes-api"
}

phase60_run_start_recorded=0
phase60_exit_trap() {
  local rc=$?
  local end_ts duration
  end_ts="$(date +%s)"
  duration="$((end_ts - phase60_start_ts))"
  if [[ "${rc}" -eq 0 ]]; then
    bootstrap_diag_record \
      "phase=phase60" \
      "step=${PHASE60_MODE}" \
      "component=phase60" \
      "operation=run-complete" \
      "severity=info" \
      "exit_code=0" \
      "duration_seconds=${duration}" \
      "summary=phase60 ${PHASE60_MODE} complete" \
      "log_path=${BOOTSTRAP_DIAG_LOG_PATH}" \
      "realization=$([[ "${PHASE60_MODE}" == "realize" ]] && echo true || echo false)"
  else
    bootstrap_diag_record \
      "phase=phase60" \
      "step=${PHASE60_CURRENT_STEP:-${PHASE60_MODE}}" \
      "component=${PHASE60_CURRENT_COMPONENT:-phase60}" \
      "operation=run-failed" \
      "severity=error" \
      "exit_code=${rc}" \
      "duration_seconds=${duration}" \
      "failure_kind=$(bootstrap_diag_classify_failure_kind "${phase60_last_error_cmd}")" \
      "summary=phase60 ${PHASE60_MODE} failed at line ${phase60_last_error_line:-unknown}: ${phase60_last_error_cmd:-unknown}" \
      "log_path=${BOOTSTRAP_DIAG_LOG_PATH}" \
      "realization=$([[ "${PHASE60_MODE}" == "realize" ]] && echo true || echo false)"
  fi
  exit "${rc}"
}
trap 'phase60_exit_trap' EXIT
trap 'phase60_last_error_line=$LINENO; phase60_last_error_cmd="${FUNCNAME[0]:-main}"' ERR

gitea_debug_dump() {
  local reason="${1:-unknown}"
  local ts=""
  local pod=""
  local cdesc=""
  local cname=""
  ts="$(date -u +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || date)"

  mkdir -p "$(dirname "${PHASE60_GITEA_DEBUG_LOG}")" 2>/dev/null || true
  {
    echo ""
    echo "===== phase60 gitea debug @ ${ts} (${reason}) ====="
    echo "[kubectl] gitea resources"
    "${kubectl_bin}" -n gitea get deploy gitea -o wide 2>/dev/null || true
    "${kubectl_bin}" -n gitea get rs -o wide 2>/dev/null || true
    "${kubectl_bin}" -n gitea get pods -o wide 2>/dev/null || true
    "${kubectl_bin}" -n gitea get svc "${GITEA_INTERNAL_SERVICE_NAME}" -o wide 2>/dev/null || true
    "${kubectl_bin}" -n gitea get endpoints "${GITEA_INTERNAL_SERVICE_NAME}" -o yaml 2>/dev/null || true
    echo "[kubectl] describe deployment"
    "${kubectl_bin}" -n gitea describe deploy gitea 2>/dev/null || true
    echo "[kubectl] recent events"
    "${kubectl_bin}" -n gitea get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 80 || true
    echo "[kubectl] secret-delivery foundation status"
    for app in csi-secrets-store openbao-csi-provider external-secrets openbao-secret-sync; do
      "${kubectl_bin}" -n argocd get application "${app}" -o wide 2>/dev/null || true
      "${kubectl_bin}" -n argocd get application "${app}" \
        -o jsonpath='{range .status.conditions[*]}{.type}{"\t"}{.message}{"\n"}{end}' 2>/dev/null || true
    done
    "${kubectl_bin}" -n kube-system get daemonset,pod -o wide 2>/dev/null | \
      grep -E 'NAME|secrets-store|openbao.*csi' || true
    "${kubectl_bin}" -n kube-system get events --sort-by=.lastTimestamp 2>/dev/null | \
      grep -E 'secrets-store|openbao.*csi|FailedMount|MountVolume' | tail -n 80 || true
    for pod in $("${kubectl_bin}" -n gitea get pods -o name 2>/dev/null); do
      echo "[kubectl] describe ${pod}"
      "${kubectl_bin}" -n gitea describe "${pod}" 2>/dev/null || true
      echo "[kubectl] logs ${pod} (all containers, tail=200)"
      "${kubectl_bin}" -n gitea logs "${pod}" --all-containers --tail=200 2>/dev/null || true
      echo "[kubectl] logs ${pod} (per-container current+previous, tail=200)"
      while IFS= read -r cdesc; do
        [[ -n "${cdesc}" ]] || continue
        cname="${cdesc#*:}"
        [[ -n "${cname}" ]] || continue
        echo "  [container=${cname}] current"
        "${kubectl_bin}" -n gitea logs "${pod}" -c "${cname}" --tail=200 2>/dev/null || true
        echo "  [container=${cname}] previous"
        "${kubectl_bin}" -n gitea logs "${pod}" -c "${cname}" --previous --tail=200 2>/dev/null || true
      done < <(
        "${kubectl_bin}" -n gitea get "${pod}" \
          -o jsonpath='{range .spec.initContainers[*]}init:{.name}{"\n"}{end}{range .spec.containers[*]}main:{.name}{"\n"}{end}' 2>/dev/null || true
      )
    done
    echo "[kubectl] coredns resources"
    "${kubectl_bin}" -n kube-system get deploy,svc 2>/dev/null | grep -E 'coredns|kube-dns' || true
    "${kubectl_bin}" -n kube-system get pods -o wide 2>/dev/null | grep -E 'coredns|kube-dns' || true
    echo "[kubectl] coredns recent events"
    "${kubectl_bin}" -n kube-system get events --sort-by=.lastTimestamp 2>/dev/null | grep -E 'coredns|kube-dns|dns' | tail -n 80 || true
    for pod in $("${kubectl_bin}" -n kube-system get pods -o name 2>/dev/null | grep -E 'coredns|kube-dns' || true); do
      echo "[kubectl] logs ${pod} (tail=200)"
      "${kubectl_bin}" -n kube-system logs "${pod}" --all-containers --tail=200 2>/dev/null || true
      echo "[kubectl] logs ${pod} previous (tail=200)"
      "${kubectl_bin}" -n kube-system logs "${pod}" --all-containers --previous --tail=200 2>/dev/null || true
    done
    echo "===== end phase60 gitea debug ====="
  } >>"${PHASE60_GITEA_DEBUG_LOG}" 2>&1
  bootstrap_diag_record_file_event \
    "gitea" \
    "gitea-debug" \
    "captured gitea diagnostics (${reason})" \
    "${PHASE60_GITEA_DEBUG_LOG}" \
    "warning" \
    "rollout"
}

require_gitea_service_contract() {
  local service_ip=""
  local service_ports=""
  local ready_endpoints=""

  if ! "${kubectl_bin}" -n gitea get service "${GITEA_INTERNAL_SERVICE_NAME}" >/dev/null 2>&1; then
    gitea_debug_dump "service-missing"
    echo "[phase60] Gitea service discovery contract failed: service/gitea/${GITEA_INTERNAL_SERVICE_NAME} is missing" >&2
    return 1
  fi

  service_ip="$("${kubectl_bin}" -n gitea get service "${GITEA_INTERNAL_SERVICE_NAME}" \
    -o jsonpath='{.spec.clusterIP}' 2>/dev/null || true)"
  service_ports="$("${kubectl_bin}" -n gitea get service "${GITEA_INTERNAL_SERVICE_NAME}" \
    -o jsonpath='{range .spec.ports[*]}{.port}{" "}{end}' 2>/dev/null || true)"
  # The Gitea chart intentionally publishes gitea-http as a headless Service.
  # DNS still resolves its ready Endpoint addresses, so clusterIP=None is valid;
  # the endpoint check below is the actual reachability contract for Kaniko.
  if [[ -z "${service_ip}" || " ${service_ports} " != *" 3000 "* ]]; then
    gitea_debug_dump "service-contract-invalid"
    echo "[phase60] Gitea service discovery contract failed: service/gitea/${GITEA_INTERNAL_SERVICE_NAME} must publish port 3000 (cluster_ip=${service_ip:-<empty>} ports=${service_ports:-<empty>})" >&2
    return 1
  fi

  # A Service DNS name can exist without ready backends, but Kaniko cannot use
  # it in that state. Check the endpoint before creating a doomed build Job so
  # the captured evidence points at Gitea rather than a downstream DNS error.
  ready_endpoints="$("${kubectl_bin}" -n gitea get endpoints "${GITEA_INTERNAL_SERVICE_NAME}" \
    -o jsonpath='{range .subsets[*].addresses[*]}{.ip}{" "}{end}' 2>/dev/null || true)"
  if [[ -z "${ready_endpoints//[[:space:]]/}" ]]; then
    gitea_debug_dump "service-has-no-ready-endpoint"
    echo "[phase60] Gitea service discovery contract failed: service/gitea/${GITEA_INTERNAL_SERVICE_NAME} has no ready endpoint" >&2
    return 1
  fi

  echo "[phase60] Gitea service discovery contract passed (service_ip=${service_ip}, ready_endpoints=${ready_endpoints% })"
}

cloudflared_debug_dump() {
  local reason="${1:-unknown}"
  local ts=""
  local pod=""
  ts="$(date -u +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || date)"

  mkdir -p "$(dirname "${PHASE60_CLOUDFLARED_DEBUG_LOG}")" 2>/dev/null || true
  {
    echo ""
    echo "===== phase60 cloudflared debug @ ${ts} (${reason}) ====="
    "${kubectl_bin}" -n cloudflared get deploy,pods,svc -o wide 2>/dev/null || true
    "${kubectl_bin}" -n cloudflared get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 80 || true
    "${kubectl_bin}" -n cloudflared describe deploy cloudflared 2>/dev/null || true
    for pod in $("${kubectl_bin}" -n cloudflared get pods -o name 2>/dev/null); do
      echo "[kubectl] describe ${pod}"
      "${kubectl_bin}" -n cloudflared describe "${pod}" 2>/dev/null || true
      echo "[kubectl] logs ${pod}"
      "${kubectl_bin}" -n cloudflared logs "${pod}" --all-containers --tail=200 2>/dev/null || true
      echo "[kubectl] logs ${pod} previous"
      "${kubectl_bin}" -n cloudflared logs "${pod}" --all-containers --previous --tail=200 2>/dev/null || true
    done
    echo "===== end phase60 cloudflared debug ====="
  } >>"${PHASE60_CLOUDFLARED_DEBUG_LOG}" 2>&1
  bootstrap_diag_record_file_event \
    "cloudflared" \
    "cloudflared-debug" \
    "captured cloudflared diagnostics (${reason})" \
    "${PHASE60_CLOUDFLARED_DEBUG_LOG}" \
    "warning" \
    "rollout"
}

rancher_debug_dump() {
  local reason="${1:-unknown}"
  local ts=""
  local pod=""
  ts="$(date -u +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || date)"

  mkdir -p "$(dirname "${PHASE60_RANCHER_DEBUG_LOG}")" 2>/dev/null || true
  {
    echo ""
    echo "===== phase60 rancher debug @ ${ts} (${reason}) ====="
    "${kubectl_bin}" -n cattle-system get deploy,svc,endpoints,pods,ingress -o wide 2>/dev/null || true
    "${kubectl_bin}" -n cattle-system get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 80 || true
    "${kubectl_bin}" -n cattle-system describe deploy rancher 2>/dev/null || true
    for pod in $("${kubectl_bin}" -n cattle-system get pods -l app=rancher -o name 2>/dev/null); do
      echo "[kubectl] describe ${pod}"
      "${kubectl_bin}" -n cattle-system describe "${pod}" 2>/dev/null || true
      echo "[kubectl] logs ${pod}"
      "${kubectl_bin}" -n cattle-system logs "${pod}" --all-containers --tail=200 2>/dev/null || true
      echo "[kubectl] logs ${pod} previous"
      "${kubectl_bin}" -n cattle-system logs "${pod}" --all-containers --previous --tail=200 2>/dev/null || true
    done
    echo "===== end phase60 rancher debug ====="
  } >>"${PHASE60_RANCHER_DEBUG_LOG}" 2>&1
  bootstrap_diag_record_file_event \
    "rancher" \
    "rancher-debug" \
    "captured rancher diagnostics (${reason})" \
    "${PHASE60_RANCHER_DEBUG_LOG}" \
    "warning" \
    "rollout"
}

wait_for_gitea_rollout() {
  local attempts="${PHASE60_GITEA_ROLLOUT_ATTEMPTS}"
  local attempt=1
  local last_rollout_rc=0
  while (( attempt <= attempts )); do
    if "${kubectl_bin}" -n gitea rollout status deployment/gitea --timeout="${PHASE60_GITEA_ROLLOUT_TIMEOUT}"; then
      return 0
    else
      last_rollout_rc=$?
    fi

    echo "[phase60] warning: gitea rollout attempt ${attempt}/${attempts} failed"
    gitea_debug_dump "rollout-attempt-${attempt}-failed"

    if (( attempt < attempts )); then
      if [[ "${PHASE60_GITEA_ROLLOUT_RESTART_ON_FAIL}" == "1" || "${PHASE60_GITEA_ROLLOUT_RESTART_ON_FAIL}" == "true" ]]; then
        echo "[phase60] warning: restarting deployment/gitea before retry"
        "${kubectl_bin}" -n gitea rollout restart deployment/gitea >/dev/null 2>&1 || true
      fi
      sleep 10
    fi

    attempt=$((attempt + 1))
  done

  echo "[phase60] Gitea rollout exhausted ${attempts} attempts (last rollout status exit=${last_rollout_rc})" >&2
  return 1
}


# Watch only Gitea's handoff state. Cluster-wide pod counts let unrelated apps
# disguise a stalled Gitea rollout, while restart counts alone are churn, not
# progress. The idle limit is a short backstop; forward movement in the Gitea
# Application, Deployment, or pod readiness resets it.
gitops_progress_fingerprint() {
  local application deployment pods
  application="$("${kubectl_bin}" -n argocd get application gitea \
    -o jsonpath='{.status.sync.status}/{.status.health.status}/{.status.operationState.phase}/{.status.sync.revision}/{.status.operationState.startedAt}/{.status.operationState.finishedAt}' \
    2>/dev/null)" || return 1
  deployment="$("${kubectl_bin}" -n gitea get deployment gitea \
    -o jsonpath='{.metadata.generation}/{.status.observedGeneration}/{.status.updatedReplicas}/{.status.readyReplicas}/{.status.availableReplicas}/{.status.unavailableReplicas}/{range .status.conditions[*]}{.type}={.status}:{.reason};{end}' \
    2>/dev/null)" || return 1
  pods="$("${kubectl_bin}" -n gitea get pods -l app.kubernetes.io/name=gitea \
    -o jsonpath='{range .items[*]}{.status.phase}/{range .status.containerStatuses[*]}{.ready}:{.state.waiting.reason};{end};{end}' \
    2>/dev/null)" || return 1
  printf '%s\n%s\n%s\n' "${application}" "${deployment}" "${pods}" | cksum
}

gitea_container_restart_observation() {
  "${kubectl_bin}" -n gitea get pods -l app.kubernetes.io/name=gitea \
    -o jsonpath='{range .items[*]}{.metadata.name}{"|"}{range .status.containerStatuses[*]}{.name}{"|"}{.restartCount}{"|"}{.ready}{"|"}{.state.waiting.reason}{"|"}{.lastState.terminated.reason}{"\n"}{end}{end}' \
    2>/dev/null
}

gitea_crashloop_failure() {
  local observations="${1:-}"
  local pod_name="" container_name="" restarts="" ready="" waiting="" previous_exit=""

  while IFS='|' read -r pod_name container_name restarts ready waiting previous_exit; do
    [[ "${restarts}" =~ ^[0-9]+$ ]] || continue
    if [[ "${waiting}" == "CrashLoopBackOff" && "${restarts}" -ge 3 ]]; then
      printf '%s/%s is in CrashLoopBackOff after %s restarts (previous exit=%s, ready=%s)' \
        "${pod_name}" "${container_name}" "${restarts}" "${previous_exit:-unknown}" "${ready:-false}"
      return 0
    fi
  done <<<"${observations}"
  return 1
}

gitea_deployment_ready() {
  local observed=""
  local generation="" observed_generation="" desired="" updated="" ready="" available=""
  observed="$("${kubectl_bin}" -n gitea get deployment gitea \
    -o jsonpath='{.metadata.generation}/{.status.observedGeneration}/{.spec.replicas}/{.status.updatedReplicas}/{.status.readyReplicas}/{.status.availableReplicas}' \
    2>/dev/null)" || return 1
  IFS='/' read -r generation observed_generation desired updated ready available <<<"${observed}"
  [[ "${generation}" =~ ^[0-9]+$ ]] || return 1
  [[ "${observed_generation}" =~ ^[0-9]+$ ]] || return 1
  [[ "${desired}" =~ ^[0-9]+$ ]] || desired=1
  [[ "${updated}" =~ ^[0-9]+$ ]] || updated=0
  [[ "${ready}" =~ ^[0-9]+$ ]] || ready=0
  [[ "${available}" =~ ^[0-9]+$ ]] || available=0
  (( observed_generation >= generation && updated >= desired && ready >= desired && available >= desired ))
}

wait_for_gitea_gitops_settle() {
  local stall_seconds="${PHASE60_GITEA_GITOPS_SETTLE_TIMEOUT_SECONDS}"
  local max_seconds="${PHASE60_GITEA_GITOPS_MAX_SECONDS:-1800}"
  local poll_seconds=5
  local elapsed=0
  local stalled=0
  local unknown_seconds=0
  local heartbeat_seconds=30
  local stable_observations=0
  local sync_status=""
  local health_status=""
  local operation_phase=""
  local fingerprint=""
  local last_fingerprint=""
  local restart_failure=""
  local restart_observation=""
  local last_restart_observation=""
  local observation_known=0

  [[ "${stall_seconds}" =~ ^[0-9]+$ ]] && (( stall_seconds > 0 )) || stall_seconds=180
  [[ "${max_seconds}" =~ ^[0-9]+$ ]] && (( max_seconds > 0 )) || max_seconds=1800

  # Argo can briefly retain the previous Healthy status while it observes the
  # ApplicationSet takeover. Require two consecutive settled observations so
  # Deployment readiness and container stability are checked against the
  # adopted desired state, rather than trusting a stale Argo health snapshot.
  while (( elapsed < max_seconds )); do
    restart_observation=""
    if restart_observation="$(gitea_container_restart_observation)"; then
      if [[ -n "${restart_observation}" && "${restart_observation}" != "${last_restart_observation}" ]]; then
        echo "[phase60] Gitea container state changed: $(printf '%s' "${restart_observation}" | tr '\n' ';' | cut -c1-240) (restart churn is not forward progress)"
        last_restart_observation="${restart_observation}"
      fi
    fi
    if restart_failure="$(gitea_crashloop_failure "${restart_observation}")"; then
      echo "[phase60] Gitea is not progressing: ${restart_failure}" >&2
      gitea_debug_dump "gitops-gitea-crashloop"
      return 1
    fi

    sync_status="$("${kubectl_bin}" -n argocd get application gitea -o jsonpath='{.status.sync.status}' 2>/dev/null || true)"
    health_status="$("${kubectl_bin}" -n argocd get application gitea -o jsonpath='{.status.health.status}' 2>/dev/null || true)"
    operation_phase="$("${kubectl_bin}" -n argocd get application gitea -o jsonpath='{.status.operationState.phase}' 2>/dev/null || true)"

    if [[ "${sync_status}" == "Synced" && "${health_status}" == "Healthy" && "${operation_phase}" != "Running" ]] \
      && gitea_deployment_ready; then
      stable_observations=$((stable_observations + 1))
      if (( stable_observations >= 2 )); then
        echo "[phase60] Gitea GitOps application settled (sync=${sync_status}, health=${health_status})"
        return 0
      fi
    else
      stable_observations=0
      observation_known=0
      if fingerprint="$(gitops_progress_fingerprint)"; then
        observation_known=1
        unknown_seconds=0
      else
        fingerprint=""
        unknown_seconds=$((unknown_seconds + poll_seconds))
        echo "[phase60] warning: Gitea progress observation failed; state is unknown, not unchanged" >&2
      fi
      if (( observation_known )) && [[ "${fingerprint}" != "${last_fingerprint}" ]]; then
        last_fingerprint="${fingerprint}"
        stalled=0
        echo "[phase60] Gitea progress observed (sync=${sync_status:-missing}, health=${health_status:-missing}, operation=${operation_phase:-none})"
      fi
      if (( stalled >= stall_seconds )); then
        echo "[phase60] Gitea GitOps handoff made no forward progress for ${stall_seconds}s (sync=${sync_status:-missing}, health=${health_status:-missing}, operation=${operation_phase:-none})" >&2
        gitea_debug_dump "gitops-application-stalled"
        return 1
      fi
      if (( unknown_seconds >= stall_seconds )); then
        echo "[phase60] Gitea handoff state could not be observed for ${unknown_seconds}s; refusing to treat missing telemetry as progress" >&2
        gitea_debug_dump "gitops-observation-unavailable"
        return 1
      fi
      if (( elapsed % heartbeat_seconds == 0 )); then
        echo "[phase60] Gitea handoff still settling (sync=${sync_status:-missing}, health=${health_status:-missing}, operation=${operation_phase:-none}, no forward progress for ${stalled}s/${stall_seconds}s, unobservable=${unknown_seconds}s)"
      fi
    fi

    sleep "${poll_seconds}"
    elapsed=$((elapsed + poll_seconds))
    if (( observation_known )); then
      stalled=$((stalled + poll_seconds))
    fi
  done

  echo "[phase60] Gitea GitOps handoff exceeded its ${max_seconds}s safety ceiling (sync=${sync_status:-missing}, health=${health_status:-missing}, operation=${operation_phase:-none})" >&2
  gitea_debug_dump "gitops-application-not-settled"
  return 1
}

wait_for_cloudflared_rollout() {
  local attempts="${PHASE60_CLOUDFLARED_ROLLOUT_ATTEMPTS}"
  local attempt=1
  while (( attempt <= attempts )); do
    if "${kubectl_bin}" -n cloudflared rollout status deployment/cloudflared --timeout="${PHASE60_CLOUDFLARED_ROLLOUT_TIMEOUT}"; then
      return 0
    fi

    echo "[phase60] warning: cloudflared rollout attempt ${attempt}/${attempts} failed"
    cloudflared_debug_dump "rollout-attempt-${attempt}-failed"

    if (( attempt < attempts )); then
      if [[ "${PHASE60_CLOUDFLARED_ROLLOUT_RESTART_ON_FAIL}" == "1" || "${PHASE60_CLOUDFLARED_ROLLOUT_RESTART_ON_FAIL}" == "true" ]]; then
        echo "[phase60] warning: restarting deployment/cloudflared before retry"
        "${kubectl_bin}" -n cloudflared rollout restart deployment/cloudflared >/dev/null 2>&1 || true
      fi
      sleep 10
    fi

    attempt=$((attempt + 1))
  done

  return 1
}

require_cloudflared_ready() {
  if ! "${kubectl_bin}" get namespace cloudflared >/dev/null 2>&1; then
    return 0
  fi
  if ! "${kubectl_bin}" -n cloudflared get deployment cloudflared >/dev/null 2>&1; then
    return 0
  fi
  if ! wait_for_cloudflared_rollout; then
    fail_local_requirement \
      "cloudflared deployment did not become ready within ${PHASE60_CLOUDFLARED_ROLLOUT_TIMEOUT} (attempts=${PHASE60_CLOUDFLARED_ROLLOUT_ATTEMPTS}); see ${PHASE60_CLOUDFLARED_DEBUG_LOG}"
  fi
  echo "[phase60] cloudflared rollout checks passed"
}

detect_rancher_desired_replicas() {
  local requested="${PHASE60_RANCHER_DESIRED_REPLICAS}"
  local ready_count=""

  if printf '%s' "${requested}" | grep -Eq '^[0-9]+$' && [[ "${requested}" -ge 1 ]]; then
    printf '%s' "${requested}"
    return 0
  fi

  ready_count="$("${kubectl_bin}" get nodes --no-headers 2>/dev/null | awk '$2 ~ /^Ready/ {c++} END{print c+0}' || true)"
  if ! printf '%s' "${ready_count}" | grep -Eq '^[0-9]+$'; then
    ready_count=1
  fi
  if [[ "${ready_count}" -lt 1 ]]; then
    ready_count=1
  fi
  if [[ "${ready_count}" -gt 3 ]]; then
    ready_count=3
  fi
  printf '%s' "${ready_count}"
}

tune_rancher_deployment() {
  local replicas=""
  if ! "${kubectl_bin}" get namespace cattle-system >/dev/null 2>&1; then
    return 0
  fi
  if ! "${kubectl_bin}" -n cattle-system get deployment rancher >/dev/null 2>&1; then
    return 0
  fi

  replicas="$(detect_rancher_desired_replicas)"
  echo "[phase60] tuning rancher deployment (replicas=${replicas}, startupFailureThreshold=${PHASE60_RANCHER_STARTUP_FAILURE_THRESHOLD})"
  "${kubectl_bin}" -n cattle-system patch deployment rancher --type=strategic -p "{
    \"spec\": {
      \"replicas\": ${replicas},
      \"progressDeadlineSeconds\": ${PHASE60_RANCHER_PROGRESS_DEADLINE_SECONDS},
      \"template\": {
        \"spec\": {
          \"containers\": [
            {
              \"name\": \"rancher\",
              \"startupProbe\": {
                \"httpGet\": {\"path\": \"/healthz\", \"port\": 80, \"scheme\": \"HTTP\"},
                \"timeoutSeconds\": ${PHASE60_RANCHER_STARTUP_TIMEOUT_SECONDS},
                \"periodSeconds\": ${PHASE60_RANCHER_STARTUP_PERIOD_SECONDS},
                \"failureThreshold\": ${PHASE60_RANCHER_STARTUP_FAILURE_THRESHOLD},
                \"successThreshold\": 1
              }
            }
          ]
        }
      }
    }
  }" >/dev/null
}

require_rancher_origin_ready() {
  local attempt=0
  local eps_ips=""
  local svc_ip=""
  local probe_host=""
  local health_code=""

  if ! "${kubectl_bin}" get namespace cattle-system >/dev/null 2>&1; then
    return 0
  fi
  if ! "${kubectl_bin}" -n cattle-system get deployment rancher >/dev/null 2>&1; then
    return 0
  fi

  tune_rancher_deployment

  if ! "${kubectl_bin}" -n cattle-system rollout status deployment/rancher --timeout="${PHASE60_RANCHER_ROLLOUT_TIMEOUT}"; then
    rancher_debug_dump "rollout-timeout"
    fail_local_requirement \
      "rancher deployment did not become ready within ${PHASE60_RANCHER_ROLLOUT_TIMEOUT}; see ${PHASE60_RANCHER_DEBUG_LOG}"
  fi

  eps_ips="$("${kubectl_bin}" -n cattle-system get endpoints rancher -o jsonpath='{.subsets[*].addresses[*].ip}' 2>/dev/null || true)"
  if [[ -z "${eps_ips}" ]]; then
    rancher_debug_dump "no-endpoints"
    fail_local_requirement "rancher service has no ready endpoints (service=rancher namespace=cattle-system)"
  fi

  svc_ip="$("${kubectl_bin}" -n cattle-system get svc rancher -o jsonpath='{.spec.clusterIP}' 2>/dev/null || true)"
  if [[ -n "${svc_ip}" && "${svc_ip}" != "None" ]]; then
    probe_host="${svc_ip}"
  else
    probe_host="$(printf '%s' "${eps_ips}" | awk '{print $1}')"
  fi
  if [[ -z "${probe_host}" ]]; then
    rancher_debug_dump "probe-host-missing"
    fail_local_requirement "unable to determine probe host for rancher origin health check"
  fi

  for ((attempt = 1; attempt <= PHASE60_RANCHER_ORIGIN_HEALTH_ATTEMPTS; attempt++)); do
    health_code="$(curl -k -sS -o /dev/null -w '%{http_code}' --connect-timeout 5 --max-time 20 \
      "https://${probe_host}/healthz" || true)"
    if [[ "${health_code}" == "200" || "${health_code}" == "301" || "${health_code}" == "302" ]]; then
      break
    fi
    if (( attempt < PHASE60_RANCHER_ORIGIN_HEALTH_ATTEMPTS )); then
      echo "[phase60] rancher origin is still settling (attempt ${attempt}/${PHASE60_RANCHER_ORIGIN_HEALTH_ATTEMPTS}, http=${health_code:-<empty>}); retrying in ${PHASE60_RANCHER_ORIGIN_HEALTH_DELAY}s"
      sleep "${PHASE60_RANCHER_ORIGIN_HEALTH_DELAY}"
    fi
  done
  if [[ "${health_code}" != "200" && "${health_code}" != "301" && "${health_code}" != "302" ]]; then
    rancher_debug_dump "healthz-http-${health_code:-empty}"
    fail_local_requirement \
      "rancher origin health check failed via ${probe_host} (http=${health_code:-<empty>}, expected 200/301/302)"
  fi

  echo "[phase60] rancher origin checks passed"
}

require_gitea_golden_path() {
  local health_code=""
  local asset_code=""
  local pod_name=""
  local pf_pid=""
  local pf_port=""
  local pf_log=""
  local available_replicas="0"
  local ready_replicas="0"

  run_or_fail \
    "gitea deployment not found (namespace gitea, deployment/gitea)" \
    "${kubectl_bin}" -n gitea get deployment gitea

  # Phase 50 frequently lands while image pulls / PV attach are still converging.
  # Extend deployment progress deadline so rollout status does not fail prematurely.
  "${kubectl_bin}" -n gitea patch deployment gitea --type merge \
    -p "{\"spec\":{\"progressDeadlineSeconds\":${PHASE60_GITEA_PROGRESS_DEADLINE_SECONDS}}}" >/dev/null 2>&1 || true

  if ! wait_for_gitea_rollout; then
    available_replicas="$("${kubectl_bin}" -n gitea get deployment gitea -o jsonpath='{.status.availableReplicas}' 2>/dev/null || true)"
    ready_replicas="$("${kubectl_bin}" -n gitea get deployment gitea -o jsonpath='{.status.readyReplicas}' 2>/dev/null || true)"
    available_replicas="${available_replicas:-0}"
    ready_replicas="${ready_replicas:-0}"
    if [[ "${available_replicas}" -lt 1 || "${ready_replicas}" -lt 1 ]]; then
      fail_local_requirement \
        "gitea deployment did not become ready within ${PHASE60_GITEA_ROLLOUT_TIMEOUT} (attempts=${PHASE60_GITEA_ROLLOUT_ATTEMPTS}); see ${PHASE60_GITEA_DEBUG_LOG}"
    fi
    echo "[phase60] warning: gitea rollout did not fully settle, but deployment has ready replicas (ready=${ready_replicas} available=${available_replicas}); continuing with API health checks"
  fi

  for selector in \
    'app.kubernetes.io/instance=gitea,app.kubernetes.io/name=gitea' \
    'app=gitea'
  do
    pod_name="$("${kubectl_bin}" -n gitea get pod -l "${selector}" --field-selector=status.phase=Running \
      -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{range .status.conditions[?(@.type=="Ready")]}{.status}{"\n"}{end}{end}' 2>/dev/null \
      | awk '$2 == "True" {print $1; exit}' || true)"
    if [[ -n "${pod_name}" ]]; then
      break
    fi
  done
  if [[ -z "${pod_name}" ]]; then
    fail_local_requirement "could not find a ready Gitea pod for API health checks"
  fi

  pf_port="$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
  pf_log="$(mktemp /tmp/gitea-portforward.XXXXXX.log)"
  "${kubectl_bin}" -n gitea port-forward "pod/${pod_name}" "${pf_port}:3000" >"${pf_log}" 2>&1 &
  pf_pid=$!
  for _ in $(seq 1 15); do
    if curl -sS -o /dev/null --connect-timeout 1 --max-time 2 "http://127.0.0.1:${pf_port}/api/v1/version" 2>/dev/null; then break; fi
    sleep 1
  done
  health_code="$(curl -sS -o /dev/null -w '%{http_code}' --connect-timeout 5 --max-time 15 \
    "http://127.0.0.1:${pf_port}/api/v1/version" || true)"
  asset_code="$(curl -sS -o /dev/null -w '%{http_code}' --connect-timeout 5 --max-time 15 \
    "http://127.0.0.1:${pf_port}/assets/img/logo.svg" || true)"
  kill "${pf_pid}" >/dev/null 2>&1 || true
  wait "${pf_pid}" >/dev/null 2>&1 || true
  if [[ "${health_code}" != "200" || "${asset_code}" != "200" ]]; then cat "${pf_log}" >&2; fi
  rm -f "${pf_log}" >/dev/null 2>&1 || true
  if [[ "${health_code}" != "200" ]]; then
    fail_local_requirement "gitea API probe failed via pod/${pod_name} (http=${health_code:-<empty>}, expected 200)"
  fi

  echo "[phase60] gitea golden-path health checks passed"
  if [[ "${asset_code}" != "200" ]]; then
    fail_local_requirement "gitea asset probe failed via pod/${pod_name} (http=${asset_code:-<empty>}, expected 200)"
  fi
}


require_local_domain_access() {
  local host="${1:?host}"
  local expected_vip="${2:-}"
  local resolved_ips=""
  local http_code=""
  local https_code=""
  local success_scheme="http"
  PHASE60_LAST_HTTP_CODE=""

  resolved_ips="$(resolve_host_ips "${host}" | tr '\n' ' ' | xargs || true)"
  if [[ -z "${resolved_ips}" ]]; then
    echo "[phase60] ${host} does not resolve on this node" >&2
    return 1
  fi

  if [[ -n "${expected_vip}" ]]; then
    if ! printf '%s\n' ${resolved_ips} | grep -Fx "${expected_vip}" >/dev/null 2>&1; then
      echo "[phase60] ${host} resolves to [${resolved_ips}], expected ingress VIP ${expected_vip}" >&2
      return 1
    fi
  fi

  http_code="$(curl -sS -o /dev/null -w '%{http_code}' --connect-timeout 5 --max-time 10 "http://${host}/" || true)"
  if [[ -z "${http_code}" || "${http_code}" = "000" ]]; then
    https_code="$(curl -k -sS -o /dev/null -w '%{http_code}' --connect-timeout 5 --max-time 10 "https://${host}/" || true)"
    if [[ -n "${https_code}" && "${https_code}" != "000" ]]; then
      http_code="${https_code}"
      success_scheme="https"
    else
      PHASE60_LAST_HTTP_CODE="${http_code:-${https_code}}"
      echo "[phase60] ${host} resolved but is not reachable over HTTP or HTTPS" >&2
      return 1
    fi
  fi
  PHASE60_LAST_HTTP_CODE="${http_code}"
  if ! printf '%s' "${http_code}" | grep -Eq "${PHASE60_DOMAIN_HTTP_SUCCESS_REGEX}"; then
    echo "[phase60] ${host} returned unexpected HTTP status ${http_code}" >&2
    return 2
  fi

  echo "[phase60] verified ${host} (ips=${resolved_ips}, scheme=${success_scheme}, http=${http_code})"
  return 0
}

check_domain_with_retry() {
  local host="${1:?host}"
  local expected_vip="${2:-}"
  local retries="${3:-${PHASE60_DOMAIN_CHECK_RETRIES}}"
  local delay="${PHASE60_DOMAIN_CHECK_DELAY}"
  local i=1
  local last_rc=1

  if ! printf '%s' "${retries}" | grep -Eq '^[0-9]+$'; then
    retries=1
  fi
  if ! printf '%s' "${delay}" | grep -Eq '^[0-9]+$'; then
    delay=5
  fi
  if [[ "${retries}" -lt 1 ]]; then
    retries=1
  fi
  if [[ "${delay}" -lt 1 ]]; then
    delay=1
  fi

  while [[ "${i}" -le "${retries}" ]]; do
    if require_local_domain_access "${host}" "${expected_vip}"; then
      return 0
    else
      last_rc=$?
    fi
    if [[ "${i}" -lt "${retries}" ]]; then
      echo "[phase60] domain check retry ${i}/${retries} for ${host} in ${delay}s" >&2
      sleep "${delay}"
    fi
    i="$((i + 1))"
  done
  return "${last_rc}"
}

emit_dns_update_window_notice() {
  local vip="${1:-}"
  local retries="${2:-${PHASE60_DOMAIN_CHECK_RETRIES}}"
  local delay="${3:-${PHASE60_DOMAIN_CHECK_DELAY}}"
  local total_seconds=0
  local total_minutes=0

  if ! printf '%s' "${retries}" | grep -Eq '^[0-9]+$'; then
    retries=0
  fi
  if ! printf '%s' "${delay}" | grep -Eq '^[0-9]+$'; then
    delay=0
  fi

  total_seconds=$(( retries * delay ))
  total_minutes=$(( (total_seconds + 59) / 60 ))

  if [[ -n "${vip}" ]]; then
    echo "[phase60] ingress VIP pinned at ${vip}"
  fi
  if (( total_seconds > 0 )); then
    echo "[phase60] waiting up to ${total_seconds}s (about ${total_minutes} minute(s)) for DNS to converge; pull this log, update DNS to the pinned VIP above, and let bootstrap continue during that window"
  else
    echo "[phase60] DNS convergence wait is enabled; pull this log, update DNS to the pinned VIP above, and let bootstrap continue"
  fi
}

local_domain_retry_count() {
  if [[ "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "1" || "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "true" ]]; then
    printf '%s' "${PHASE60_DOMAIN_CHECK_RETRIES}"
  else
    printf '%s' "${PHASE60_LOCAL_DOMAIN_CHECK_RETRIES:-3}"
  fi
}

gitea_local_domain_retry_count() {
  local retries="${PHASE60_GITEA_LOCAL_DOMAIN_CHECK_RETRIES:-}"
  if [[ -z "${retries}" ]]; then
    if [[ "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "1" || "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "true" ]]; then
      retries="${PHASE60_DOMAIN_CHECK_RETRIES}"
    else
      retries=1
    fi
  fi
  if ! printf '%s' "${retries}" | grep -Eq '^[0-9]+$'; then
    retries=1
  fi
  if [[ "${retries}" -lt 1 ]]; then
    retries=1
  fi
  printf '%s' "${retries}"
}



if [[ -z "${CLUSTER_LOCAL_DOMAIN}" ]]; then
  CLUSTER_LOCAL_DOMAIN="$(derive_local_domain "${CLUSTER_DOMAIN}")"
fi

if [[ -z "${GITEA_CANONICAL_URL}" ]]; then
  GITEA_CANONICAL_URL="http://gitea.${CLUSTER_LOCAL_DOMAIN}/"
fi






ensure_routing_frontdoor_service() {
  local existing="" workload="" workload_kind="" workload_ns="" workload_name="" service_name="" selector_yaml="" pod_ref="" pod_ns="" pod_name=""
  existing="$(find_routing_frontdoor_service || true)"
  if [[ -n "${existing}" ]]; then
    printf '%s' "${existing}"
    return 0
  fi

  workload="$(detect_ingress_controller_workload || true)"
  if [[ -n "${workload}" ]]; then
    workload_kind="${workload%%|*}"
    workload="${workload#*|}"
    workload_ns="${workload%%|*}"
    workload_name="${workload##*|}"
    service_name="${workload_name}"
    if [[ "${workload_ns}" == "ingress-nginx" ]]; then
      service_name="ingress-nginx-controller"
    elif [[ "${workload_ns}" == "kube-system" ]]; then
      service_name="rke2-ingress-nginx-controller"
    fi
    selector_yaml="$(extract_ingress_controller_selector_yaml "${workload_kind}" "${workload_ns}" "${workload_name}")"
  fi
  if [[ -z "${selector_yaml}" ]]; then
    pod_ref="$(detect_ingress_controller_pod || true)"
    if [[ -n "${pod_ref}" ]]; then
      pod_ns="${pod_ref%%|*}"
      pod_name="${pod_ref##*|}"
      workload_kind="pod"
      workload_ns="${pod_ns}"
      workload_name="${pod_name}"
      service_name="${pod_name}"
      if [[ "${workload_ns}" == "ingress-nginx" ]]; then
        service_name="ingress-nginx-controller"
      elif [[ "${workload_ns}" == "kube-system" ]]; then
        service_name="rke2-ingress-nginx-controller"
      fi
      selector_yaml="$(extract_ingress_controller_selector_yaml_from_pod "${pod_ns}" "${pod_name}")"
    fi
  fi
  if [[ -z "${workload_ns}" || -z "${service_name}" ]]; then
    return 1
  fi
  if [[ -z "${selector_yaml}" ]]; then
    echo "[phase60] warning: unable to derive ${workload_kind}/${workload_name} selector; using generic ingress-nginx controller selector" >&2
    selector_yaml=$'    app.kubernetes.io/name: ingress-nginx\n    app.kubernetes.io/component: controller'
  fi

  echo "[phase60] creating authoritative ingress front-door Service ${workload_ns}/${service_name} for ${workload_kind}/${workload_name}" >&2
  cat <<EOF | "${kubectl_bin}" -n "${workload_ns}" apply -f - >/dev/null
apiVersion: v1
kind: Service
metadata:
  name: ${service_name}
  labels:
    app.kubernetes.io/name: ingress-nginx
    app.kubernetes.io/component: controller
    bootstrap.cluster.duck/managed-by: phase60
spec:
  type: ClusterIP
  selector:
${selector_yaml}
  ports:
    - name: http
      port: 80
      protocol: TCP
      targetPort: http
    - name: https
      port: 443
      protocol: TCP
      targetPort: https
EOF

  existing="$(find_routing_frontdoor_service || true)"
  if [[ -n "${existing}" ]]; then
    printf '%s' "${existing}"
    return 0
  fi
  return 1
}

wait_for_routing_frontdoor_service() {
  local timeout="${PHASE60_INGRESS_FRONTDOOR_WAIT_TIMEOUT:-300}"
  local delay="${PHASE60_INGRESS_FRONTDOOR_WAIT_DELAY:-5}"
  local elapsed=0
  local found=""

  while [[ "${elapsed}" -le "${timeout}" ]]; do
    found="$(ensure_routing_frontdoor_service || true)"
    if [[ -n "${found}" ]]; then
      printf '%s' "${found}"
      return 0
    fi
    if [[ "${elapsed}" -eq 0 ]]; then
      echo "[phase60] waiting for authoritative ingress front-door Service" >&2
    fi
    sleep "${delay}"
    elapsed=$((elapsed + delay))
  done

  return 1
}

argocd_debug_dump() {
  local ts="" host=""
  ts="$(date -u +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || date)"
  host="${ARGOCD_DEBUG_HOST:-argocd.${CLUSTER_LOCAL_DOMAIN}}"

  if [[ "${PHASE60_ARGOCD_DEBUG}" != "1" && "${PHASE60_ARGOCD_DEBUG}" != "true" ]]; then
    return 0
  fi

  mkdir -p "$(dirname "${PHASE60_ARGOCD_DEBUG_LOG}")" 2>/dev/null || true
  {
    echo ""
    echo "===== phase60 argocd debug @ ${ts} ====="
    echo "[env] host=${host} kubeconfig=${KUBECONFIG:-unset}"
    echo "[dns]"
    if command -v getent >/dev/null 2>&1; then
      getent hosts "${host}" 2>/dev/null || true
    elif command -v host >/dev/null 2>&1; then
      host "${host}" 2>/dev/null || true
    else
      echo "dns tool not available"
    fi
    echo "[kubectl] argocd namespace"
    "${kubectl_bin}" get ns argocd -o name 2>/dev/null || true
    echo "[kubectl] argocd-cmd-params-cm"
    "${kubectl_bin}" -n argocd get cm argocd-cmd-params-cm -o yaml 2>/dev/null || true
    echo "[kubectl] argocd pods"
    "${kubectl_bin}" -n argocd get pods -o wide 2>/dev/null || true
    echo "[kubectl] argocd-server deployment args"
    "${kubectl_bin}" -n argocd get deploy argocd-server \
      -o jsonpath='{.spec.template.spec.containers[0].args}' 2>/dev/null || true
    echo
    echo "[kubectl] argocd-repo-server deployment"
    "${kubectl_bin}" -n argocd get deploy argocd-repo-server -o yaml 2>/dev/null || true
    echo "[kubectl] argocd-repo-server service/endpoints"
    "${kubectl_bin}" -n argocd get svc argocd-repo-server -o yaml 2>/dev/null || true
    "${kubectl_bin}" -n argocd get endpoints argocd-repo-server -o yaml 2>/dev/null || true
    echo "[kubectl] argocd-repo-server recent logs"
    "${kubectl_bin}" -n argocd logs deploy/argocd-repo-server --tail=200 2>/dev/null || true
    echo "[kubectl] argocd ingress/service"
    "${kubectl_bin}" -n argocd get ingress argocd-ui-internal argocd-ui-public -o yaml 2>/dev/null || true
    "${kubectl_bin}" -n argocd get svc argocd-server -o yaml 2>/dev/null || true
    echo "[kubectl] ingress controllers"
    "${kubectl_bin}" -n kube-system get svc rke2-ingress-nginx-controller -o yaml 2>/dev/null || true
    "${kubectl_bin}" -n ingress-nginx get svc ingress-nginx-controller -o yaml 2>/dev/null || true
    "${kubectl_bin}" get svc -A \
      -l app.kubernetes.io/name=ingress-nginx,app.kubernetes.io/component=controller \
      -o yaml 2>/dev/null || true
    echo "[kubectl] ingress controller workloads"
    "${kubectl_bin}" get deploy,ds,pod -A \
      -l app.kubernetes.io/name=ingress-nginx \
      -o wide 2>/dev/null || true
    echo "[kubectl] helm-managed ingress objects"
    "${kubectl_bin}" -n kube-system get helmchart,helmchartconfig 2>/dev/null || true
    "${kubectl_bin}" -n kube-system get helmchart rke2-ingress-nginx -o yaml 2>/dev/null || true
    "${kubectl_bin}" -n kube-system get helmchartconfig rke2-ingress-nginx -o yaml 2>/dev/null || true
    echo "[kubectl] ingress-nginx events"
    "${kubectl_bin}" -n kube-system get events --sort-by=.lastTimestamp 2>/dev/null | grep -i 'ingress\|nginx\|helm-install' || true
    echo "[curl] http trace"
    curl -sS -I --connect-timeout 5 --max-redirs 10 "http://${host}/" 2>&1 || true
    echo "[curl] https trace"
    curl -k -sS -I --connect-timeout 5 --max-redirs 10 "https://${host}/" 2>&1 || true
    echo "===== end phase60 argocd debug ====="
  } >>"${PHASE60_ARGOCD_DEBUG_LOG}" 2>&1
  bootstrap_diag_record_file_event \
    "argocd" \
    "argocd-debug" \
    "captured argocd diagnostics" \
    "${PHASE60_ARGOCD_DEBUG_LOG}" \
    "warning" \
    "http"
}

openbao_token=""
if "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" get secret openbao-bootstrap-token >/dev/null 2>&1; then
  openbao_token="$(
    "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" get secret openbao-bootstrap-token \
      -o jsonpath='{.data.token}' 2>/dev/null | base64 -d
  )"
  if [[ -z "${openbao_token}" ]]; then
    echo "[phase60] WARNING: openbao-bootstrap-token Secret is present but .data.token is empty or could not be decoded" >&2
  fi
fi

github_app_refresh_repo_auth

if [[ "${PHASE60_MODE}" != "realize" ]]; then
argocd_admin_password="$(read_openbao_app_field argocd/admin password "${openbao_token}" || true)"
if [[ -z "${argocd_admin_password}" ]]; then
  argocd_admin_password="${ARGOCD_ADMIN_PASSWORD:-}"
fi
if [[ -z "${argocd_admin_password}" && -n "${BOOTSTRAP_SECRET_DIR:-}" ]]; then
  argocd_admin_password="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_admin_password")"
fi
argocd_server_secret_key="$(read_openbao_app_field argocd/runtime server_secret_key "${openbao_token}" || true)"
argocd_server_secret_key="${argocd_server_secret_key:-${ARGOCD_SERVER_SECRET_KEY:-}}"
if [[ -z "${argocd_server_secret_key}" && -n "${BOOTSTRAP_SECRET_DIR:-}" ]]; then
  argocd_server_secret_key="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_server_secret_key")"
fi
argocd_redis_password="$(read_openbao_app_field argocd/runtime redis_password "${openbao_token}" || true)"
argocd_redis_password="${argocd_redis_password:-${ARGOCD_REDIS_PASSWORD:-}}"
if [[ -z "${argocd_redis_password}" && -n "${BOOTSTRAP_SECRET_DIR:-}" ]]; then
  argocd_redis_password="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_redis_password")"
fi

preferred_seed_repo_url="${GITEA_SEED_SOURCE_REPO_URL:-${ARGOCD_GITHUB_REPO_URL:-}}"
preferred_seed_repo_branch="${GITEA_SEED_SOURCE_REPO_BRANCH:-${ARGOCD_GITHUB_REPO_BRANCH:-main}}"
preferred_seed_repo_token="${GITEA_SEED_SOURCE_TOKEN:-${ARGOCD_GITHUB_TOKEN:-}}"
bootstrap_seed_repo_url="${preferred_seed_repo_url:-${ARGOCD_REPO_URL:-}}"
bootstrap_seed_repo_branch="${preferred_seed_repo_branch:-${ARGOCD_REPO_BRANCH:-main}}"
bootstrap_seed_repo_token="${preferred_seed_repo_token:-}"

gitea_repo_username_effective="$(read_openbao_app_field gitea/admin username "${openbao_token}" || true)"
gitea_repo_password_effective="$(read_openbao_app_field gitea/admin password "${openbao_token}" || true)"
if [[ -z "${gitea_repo_username_effective}" ]]; then
  gitea_repo_username_effective="$(read_k8s_secret_key gitea gitea-admin-secret username)"
fi
if [[ -z "${gitea_repo_password_effective}" ]]; then
  gitea_repo_password_effective="$(read_k8s_secret_key gitea gitea-admin-secret password)"
fi
if [[ -z "${gitea_repo_username_effective}" ]]; then
  gitea_repo_username_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/gitea_admin_username")"
fi
if [[ -z "${gitea_repo_username_effective}" ]]; then
  gitea_repo_username_effective="gitea-admin"
fi
if [[ -z "${gitea_repo_password_effective}" ]]; then
  gitea_repo_password_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/gitea_admin_password")"
fi
if [[ -n "${gitea_repo_username_effective}" ]]; then
  write_secret_file gitea_admin_username "${gitea_repo_username_effective}"
fi
if [[ -n "${gitea_repo_password_effective}" ]]; then
  write_secret_file gitea_admin_password "${gitea_repo_password_effective}"
fi
gitea_git_token_effective_value="$(gitea_git_token_effective || true)"
if [[ -n "${gitea_git_token_effective_value}" ]]; then
  write_secret_file gitea_git_token "${gitea_git_token_effective_value}"
fi
if [[ -n "${CLOUDFLARE_ACCOUNT_ID:-}" ]]; then
  write_secret_file cloudflare_account_id "${CLOUDFLARE_ACCOUNT_ID}"
fi
if [[ -n "${CLOUDFLARE_API_TOKEN:-}" ]]; then
  write_secret_file cloudflare_api_token "${CLOUDFLARE_API_TOKEN}"
fi
if [[ -n "${RANCHER_CLOUDFLARED_TUNNEL_ID:-}" ]]; then
  write_secret_file rancher_cloudflared_tunnel_id "${RANCHER_CLOUDFLARED_TUNNEL_ID}"
fi
# Database rotation is migration-gated, while Authentik's post-2023.6 signing
# key and administrator credentials can safely follow OpenBao immediately.
authentik_secret_key_effective="$(read_openbao_app_field authentik/encryption secret_key "${openbao_token}" || true)"
authentik_postgresql_password_effective="$(read_k8s_secret_key authentik authentik-postgresql postgresql_password)"
authentik_admin_username_effective="$(read_openbao_app_field authentik/admin admin_username "${openbao_token}" || true)"
authentik_admin_password_effective="$(read_openbao_app_field authentik/admin bootstrap_password "${openbao_token}" || true)"
authentik_bootstrap_token_effective="$(read_openbao_app_field authentik/admin bootstrap_token "${openbao_token}" || true)"
if [[ -z "${authentik_secret_key_effective}" ]]; then
  authentik_secret_key_effective="$(read_k8s_secret_key authentik authentik-encryption secret_key)"
fi
if [[ -z "${authentik_postgresql_password_effective}" ]]; then
  authentik_postgresql_password_effective="$(read_openbao_app_field authentik/postgresql postgresql_password "${openbao_token}" || true)"
fi
if [[ -z "${authentik_admin_username_effective}" ]]; then
  authentik_admin_username_effective="$(read_k8s_secret_key authentik authentik-admin admin_username)"
fi
if [[ -z "${authentik_admin_password_effective}" ]]; then
  authentik_admin_password_effective="$(read_k8s_secret_key authentik authentik-admin bootstrap_password)"
fi
if [[ -z "${authentik_bootstrap_token_effective}" ]]; then
  authentik_bootstrap_token_effective="$(read_k8s_secret_key authentik authentik-admin bootstrap_token)"
fi
if [[ -z "${authentik_secret_key_effective}" ]]; then
  authentik_secret_key_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/authentik_secret_key")"
fi
if [[ -z "${authentik_postgresql_password_effective}" ]]; then
  authentik_postgresql_password_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/authentik_postgresql_password")"
fi
if [[ -z "${authentik_admin_username_effective}" ]]; then
  authentik_admin_username_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/authentik_admin_username")"
fi
if [[ -z "${authentik_admin_password_effective}" ]]; then
  authentik_admin_password_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/authentik_admin_password")"
fi
if [[ -z "${authentik_bootstrap_token_effective}" ]]; then
  authentik_bootstrap_token_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/authentik_bootstrap_token")"
fi
authentik_admin_source="local-backup"

if [[ -z "${authentik_admin_username_effective:-}" ]]; then
  authentik_admin_username_effective="akadmin"
fi
if [[ -z "${authentik_admin_password_effective:-}" ]]; then
  authentik_admin_password_effective="$(generate_random_secret_value 24 || true)"
  if [[ -z "${authentik_admin_password_effective:-}" ]]; then
    fail_local_requirement "failed generating local Authentik admin password"
  fi
  authentik_admin_source="local-generated"
fi
write_secret_file authentik_admin_username "${authentik_admin_username_effective}"
write_secret_file authentik_admin_password "${authentik_admin_password_effective}"
echo "[phase60] Authentik admin backup credentials are authoritative from ${BOOTSTRAP_SECRET_DIR} (source=${authentik_admin_source})"

if [[ -n "${BOOTSTRAP_SECRET_DIR:-}" ]]; then
  if [[ -z "${ARGOCD_REPO_URL:-}" ]]; then
    seed_repo_url="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_repo_url")"
    if [[ -n "${seed_repo_url}" ]]; then
      export ARGOCD_REPO_URL="${seed_repo_url}"
    fi
  fi
  if [[ -z "${ARGOCD_REPO_USERNAME:-}" ]]; then
    seed_repo_user="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_repo_username")"
    if [[ -n "${seed_repo_user}" ]]; then
      export ARGOCD_REPO_USERNAME="${seed_repo_user}"
    fi
  fi
  if [[ -z "${ARGOCD_REPO_TOKEN:-}" ]]; then
    seed_repo_token="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_repo_token")"
    if [[ -n "${seed_repo_token}" ]]; then
      export ARGOCD_REPO_TOKEN="${seed_repo_token}"
    fi
  fi
  if [[ -z "${ARGOCD_REPO_BRANCH:-}" ]]; then
    seed_repo_branch="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_repo_branch")"
    if [[ -n "${seed_repo_branch}" ]]; then
      export ARGOCD_REPO_BRANCH="${seed_repo_branch}"
    fi
  fi
  if [[ -n "${ARGOCD_REPO_URL:-}" ]] && printf '%s' "${ARGOCD_REPO_URL}" | grep -q '/gitea-admin/cluster\.git'; then
    export ARGOCD_REPO_URL="$(normalize_gitea_repo_url "${ARGOCD_REPO_URL}")"
    if [[ -n "${gitea_repo_username_effective}" ]]; then
      export ARGOCD_REPO_USERNAME="${gitea_repo_username_effective}"
    fi
    if [[ -n "${gitea_git_token_effective_value:-}" ]]; then
      export ARGOCD_REPO_TOKEN="${gitea_git_token_effective_value}"
    fi
  fi
fi

if [[ -n "${authentik_secret_key_effective:-}" || -n "${authentik_admin_password_effective:-}" || -n "${authentik_bootstrap_token_effective:-}" ]]; then
  ensure_authentik_secret \
    "${authentik_secret_key_effective}" \
    "${authentik_postgresql_password_effective}" \
    "${authentik_admin_password_effective}" \
    "${authentik_bootstrap_token_effective}" || true
fi


if [[ -n "${authentik_admin_username_effective:-}" ]]; then
  write_secret_file authentik_admin_username "${authentik_admin_username_effective}"
fi
if [[ -n "${authentik_admin_password_effective:-}" ]]; then
  write_secret_file authentik_admin_password "${authentik_admin_password_effective}"
fi
if [[ -n "${authentik_bootstrap_token_effective:-}" ]]; then
  write_secret_file authentik_bootstrap_token "${authentik_bootstrap_token_effective}"
fi

if [[ -n "${openbao_token}" ]]; then
  if [[ -z "${authentik_admin_username_effective:-}" ]]; then
    authentik_admin_username_effective="$(
      "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
        env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
        bao kv get -field=authentik_admin_username secret/bootstrap/platform 2>/dev/null || true
    )"
  fi
  if [[ -z "${authentik_admin_password_effective:-}" ]]; then
    authentik_admin_password_effective="$(
      "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
        env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
        bao kv get -field=authentik_admin_password secret/bootstrap/platform 2>/dev/null || true
    )"
  fi
  if [[ -z "${authentik_bootstrap_token_effective:-}" ]]; then
    authentik_bootstrap_token_effective="$(
      "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
        env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
        bao kv get -field=authentik_bootstrap_token secret/bootstrap/platform 2>/dev/null || true
    )"
  fi
  if [[ -z "${authentik_secret_key_effective:-}" ]]; then
    authentik_secret_key_effective="$(
      "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
        env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
        bao kv get -field=authentik_secret_key secret/bootstrap/platform 2>/dev/null || true
    )"
  fi
  if [[ -z "${authentik_postgresql_password_effective:-}" ]]; then
    authentik_postgresql_password_effective="$(
      "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
        env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
        bao kv get -field=authentik_postgresql_password secret/bootstrap/platform 2>/dev/null || true
    )"
  fi
  if [[ -n "${authentik_admin_username_effective:-}" || -n "${authentik_admin_password_effective:-}" || -n "${authentik_bootstrap_token_effective:-}" ]]; then
    retry_cmd 6 5 "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
      env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
      bao kv patch secret/bootstrap/platform \
        "authentik_admin_username=${authentik_admin_username_effective}" \
        "authentik_admin_password=${authentik_admin_password_effective}" \
        "authentik_bootstrap_token=${authentik_bootstrap_token_effective}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${authentik_admin_username_effective:-}" ]]; then
    write_secret_file authentik_admin_username "${authentik_admin_username_effective}"
  fi
  if [[ -n "${authentik_admin_password_effective:-}" ]]; then
    write_secret_file authentik_admin_password "${authentik_admin_password_effective}"
  fi
  if [[ -n "${authentik_bootstrap_token_effective:-}" ]]; then
    write_secret_file authentik_bootstrap_token "${authentik_bootstrap_token_effective}"
  fi
  if [[ -n "${authentik_secret_key_effective:-}" ]]; then
    write_secret_file authentik_secret_key "${authentik_secret_key_effective}"
  fi
  if [[ -n "${authentik_postgresql_password_effective:-}" ]]; then
    write_secret_file authentik_postgresql_password "${authentik_postgresql_password_effective}"
  fi
  if [[ -n "${authentik_secret_key_effective:-}" || -n "${authentik_admin_password_effective:-}" || -n "${authentik_bootstrap_token_effective:-}" ]]; then
    ensure_authentik_secret \
      "${authentik_secret_key_effective}" \
      "${authentik_postgresql_password_effective}" \
      "${authentik_admin_password_effective}" \
      "${authentik_bootstrap_token_effective}" || true
  fi
  argocd_json="$(
    "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
      env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
      bao kv get -format=json secret/bootstrap/argocd 2>/dev/null || true
  )"
  if [[ -n "${argocd_json}" ]]; then
    if [[ -z "${argocd_admin_password}" ]]; then
      argocd_admin_password="$(
        printf '%s' "${argocd_json}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin).get("data",{}).get("data",{})
  print(data.get("admin_password",""))
except Exception:
  print("")
PY
      )"
    fi
    if [[ -z "${ARGOCD_REPO_URL:-}" ]]; then
      export ARGOCD_REPO_URL="$(
        printf '%s' "${argocd_json}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin).get("data",{}).get("data",{})
  print(data.get("repo_url",""))
except Exception:
  print("")
PY
      )"
    fi
    if [[ -z "${ARGOCD_REPO_USERNAME:-}" ]]; then
      export ARGOCD_REPO_USERNAME="$(
        printf '%s' "${argocd_json}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin).get("data",{}).get("data",{})
  print(data.get("repo_username",""))
except Exception:
  print("")
PY
      )"
    fi
    if [[ -z "${ARGOCD_REPO_TOKEN:-}" ]]; then
      export ARGOCD_REPO_TOKEN="$(
        printf '%s' "${argocd_json}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin).get("data",{}).get("data",{})
  print(data.get("repo_token",""))
except Exception:
  print("")
PY
      )"
    fi
    if [[ -z "${ARGOCD_REPO_BRANCH:-}" ]]; then
      export ARGOCD_REPO_BRANCH="$(
        printf '%s' "${argocd_json}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin).get("data",{}).get("data",{})
  print(data.get("repo_branch",""))
except Exception:
  print("")
PY
      )"
    fi
  fi
fi

if [[ -n "${openbao_token}" && ( -z "${CLOUDFLARE_ZONE_API_TOKEN:-}" || -z "${CLOUDFLARE_API_TOKEN:-}" ) ]]; then
  platform_json="$(
    "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
      env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
      bao kv get -format=json secret/bootstrap/platform 2>/dev/null || true
  )"
  if [[ -n "${platform_json}" ]]; then
    if [[ -z "${CLOUDFLARE_ZONE_API_TOKEN:-}" ]]; then
      export CLOUDFLARE_ZONE_API_TOKEN="$(
        printf '%s' "${platform_json}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin).get("data",{}).get("data",{})
  print(data.get("cloudflare_zone_api_token",""))
except Exception:
  print("")
PY
      )"
    fi
    if [[ -z "${CLOUDFLARE_API_TOKEN:-}" ]]; then
      export CLOUDFLARE_API_TOKEN="$(
        printf '%s' "${platform_json}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin).get("data",{}).get("data",{})
  print(data.get("cloudflare_api_token",""))
except Exception:
  print("")
PY
      )"
    fi
  fi
fi

if [[ -n "${openbao_token}" && ( -z "${authentik_admin_username_effective:-}" || -z "${authentik_admin_password_effective:-}" || -z "${authentik_bootstrap_token_effective:-}" ) ]]; then
  if [[ -z "${platform_json:-}" ]]; then
    platform_json="$(
      "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
        env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
        bao kv get -format=json secret/bootstrap/platform 2>/dev/null || true
    )"
  fi
  if [[ -n "${platform_json}" ]]; then
    if [[ -z "${authentik_admin_username_effective:-}" ]]; then
      authentik_admin_username_effective="$(
        printf '%s' "${platform_json}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin).get("data",{}).get("data",{})
  print(data.get("authentik_admin_username",""))
except Exception:
  print("")
PY
      )"
    fi
    if [[ -z "${authentik_admin_password_effective:-}" ]]; then
      authentik_admin_password_effective="$(
        printf '%s' "${platform_json}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin).get("data",{}).get("data",{})
  print(data.get("authentik_admin_password",""))
except Exception:
  print("")
PY
      )"
      if [[ -n "${authentik_admin_password_effective:-}" ]]; then
        authentik_admin_source="openbao"
        echo "[phase60] Authentik admin backup credentials restored from OpenBao platform secret"
      fi
    fi
    if [[ -z "${authentik_bootstrap_token_effective:-}" ]]; then
      authentik_bootstrap_token_effective="$(
        printf '%s' "${platform_json}" | python3 - <<'PY'
import json,sys
try:
  data=json.load(sys.stdin).get("data",{}).get("data",{})
  print(data.get("authentik_bootstrap_token",""))
except Exception:
  print("")
PY
      )"
    fi
  fi
fi

if [[ -n "${authentik_admin_username_effective:-}" ]]; then
  write_secret_file authentik_admin_username "${authentik_admin_username_effective}"
fi
if [[ -n "${authentik_admin_password_effective:-}" ]]; then
  write_secret_file authentik_admin_password "${authentik_admin_password_effective}"
fi
if [[ -n "${authentik_bootstrap_token_effective:-}" ]]; then
  write_secret_file authentik_bootstrap_token "${authentik_bootstrap_token_effective}"
fi

if [[ -z "${bootstrap_seed_repo_url}" ]]; then
  bootstrap_seed_repo_url="${preferred_seed_repo_url:-${ARGOCD_REPO_URL:-}}"
fi
if [[ -z "${bootstrap_seed_repo_branch}" ]]; then
  bootstrap_seed_repo_branch="${preferred_seed_repo_branch:-${ARGOCD_REPO_BRANCH:-main}}"
fi
if [[ -z "${bootstrap_seed_repo_token}" ]]; then
  bootstrap_seed_repo_token="${preferred_seed_repo_token:-}"
fi
if [[ -n "${ARGOCD_REPO_URL:-}" ]] && printf '%s' "${ARGOCD_REPO_URL}" | grep -q '/gitea-admin/cluster\.git'; then
  export ARGOCD_REPO_URL="$(normalize_gitea_repo_url "${ARGOCD_REPO_URL}")"
  if [[ -n "${gitea_repo_username_effective}" ]]; then
    export ARGOCD_REPO_USERNAME="${gitea_repo_username_effective}"
  fi
  if [[ -n "${gitea_git_token_effective_value:-}" ]]; then
    export ARGOCD_REPO_TOKEN="${gitea_git_token_effective_value}"
  fi
fi

if [[ -n "${ARGOCD_REPO_URL:-}" ]] && printf '%s' "${ARGOCD_REPO_URL}" | grep -q '/gitea-admin/cluster\.git'; then
  if [[ -n "${preferred_seed_repo_url:-}" ]]; then
    bootstrap_seed_repo_url="${preferred_seed_repo_url}"
    bootstrap_seed_repo_branch="${preferred_seed_repo_branch:-${bootstrap_seed_repo_branch:-main}}"
    bootstrap_seed_repo_token="${preferred_seed_repo_token:-${bootstrap_seed_repo_token}}"
  elif [[ -n "${ARGOCD_REPO_TOKEN:-}" ]]; then
    echo "[phase60] Argo CD already points at the Gitea bootstrap repo; skipping GitHub source reseed"
    bootstrap_seed_repo_url="${ARGOCD_REPO_URL}"
    bootstrap_seed_repo_branch="${ARGOCD_REPO_BRANCH:-${bootstrap_seed_repo_branch:-main}}"
    bootstrap_seed_repo_token="${ARGOCD_REPO_TOKEN}"
    unset GITEA_SEED_SOURCE_REPO_URL || true
  else
    bootstrap_seed_repo_url=""
  fi
elif [[ -n "${bootstrap_seed_repo_url}" ]] && printf '%s' "${bootstrap_seed_repo_url}" | grep -q '/gitea-admin/cluster\.git'; then
  if [[ -n "${preferred_seed_repo_url:-}" ]]; then
    bootstrap_seed_repo_url="${preferred_seed_repo_url}"
    bootstrap_seed_repo_branch="${preferred_seed_repo_branch:-${bootstrap_seed_repo_branch}}"
    bootstrap_seed_repo_token="${preferred_seed_repo_token:-${bootstrap_seed_repo_token}}"
  else
    bootstrap_seed_repo_url=""
  fi
fi

if [[ -n "${bootstrap_seed_repo_url:-}" ]] && printf '%s' "${bootstrap_seed_repo_url}" | grep -qE '^https://github.com/'; then
  bootstrap_seed_repo_token="${preferred_seed_repo_token:-}"
fi

if [[ -n "${argocd_admin_password}" ]]; then
  export ARGOCD_ADMIN_PASSWORD="${argocd_admin_password}"
else
  echo "[phase60] ARGOCD_ADMIN_PASSWORD missing; Argo CD will use chart defaults." >&2
fi
if [[ -z "${argocd_server_secret_key}" ]]; then
  fail_local_requirement "Argo CD server signing key is missing; rerun Phase 20 and Phase 40 before installing the control pair"
fi
if [[ -z "${argocd_redis_password}" ]]; then
  fail_local_requirement "Argo CD Redis password is missing; rerun Phase 20 and Phase 40 before installing the control pair"
fi
export ARGOCD_SERVER_SECRET_KEY="${argocd_server_secret_key}"
export ARGOCD_REDIS_PASSWORD="${argocd_redis_password}"

if [[ "${PHASE60_RECONCILE_ONLY}" == "1" || "${PHASE60_RECONCILE_ONLY}" == "true" ]]; then
  echo "[phase60] reconcile-only mode: skipping Argo CD install playbook"
else
  echo "[phase60] installing Argo CD"
  ansible-playbook -i "${ANSIBLE_INVENTORY}" "${ANSIBLE_PLAYBOOK}" -e break_glass=true
fi

if [[ "${PHASE60_RECONCILE_ONLY}" == "1" || "${PHASE60_RECONCILE_ONLY}" == "true" ]]; then
  echo "[phase60] reconcile-only mode: skipping Gitea bootstrap and repo handoff"
else
  if [[ -z "${gitea_repo_password_effective}" ]]; then
    fail_local_requirement "Gitea admin password missing; cannot bootstrap Gitea through Argo"
  fi
  if [[ -z "${bootstrap_seed_repo_url}" ]]; then
    fail_local_requirement "bootstrap source repo URL missing; set GITEA_SEED_SOURCE_REPO_URL or ARGOCD_REPO_URL"
  fi

  echo "[phase60] bootstrapping Gitea through Argo CD before repo handoff"
  ensure_gitea_admin_secret "${gitea_repo_password_effective}"
  apply_bootstrap_gitea_application
  if ! wait_for_gitea_application 90 5; then
    fail_local_requirement "Argo CD did not create deployment/gitea in namespace gitea within the expected time"
  fi
  require_gitea_golden_path
  run_or_fail \
    "failed establishing internal Gitea registry bootstrap path" \
    wait_for_gitea_registry_bootstrap_path
  gitea_runner_token_effective="$(read_openbao_app_field gitea/actions-runner token "${openbao_token}" || true)"
  if [[ -z "${gitea_runner_token_effective}" ]]; then
    gitea_runner_token_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/gitea_runner_token")"
  fi
  run_or_fail \
    "failed ensuring Gitea actions runner deployment" \
    ensure_gitea_actions_runner \
    "${gitea_runner_token_effective}" \
    "${GITEA_INTERNAL_URL}" \
    "${BOOTSTRAP_HOSTNAME:-cluster}-runner"
  trust_existing_gitea="${GITEA_SEED_TRUST_EXISTING_GITEA:-0}"
  case "${trust_existing_gitea}" in
    0|false|FALSE|no|NO|off|OFF)
      run_or_fail \
        "failed seeding Gitea bootstrap repo from source" \
        seed_gitea_bootstrap_repo \
        "${gitea_repo_password_effective}" \
        "${GITEA_CANONICAL_URL}" \
        "${bootstrap_seed_repo_url}" \
        "${bootstrap_seed_repo_branch}" \
        "${bootstrap_seed_repo_token}" \
        "${GITEA_SEED_TARGET_OWNER:-gitea-admin}" \
        "${GITEA_SEED_TARGET_REPO:-cluster}"
      ;;
    *)
      gitea_target_owner="${GITEA_SEED_TARGET_OWNER:-gitea-admin}"
      gitea_target_repo="${GITEA_SEED_TARGET_REPO:-cluster}"
      gitea_repo_url_direct="${GITEA_CANONICAL_URL}${gitea_target_owner}/${gitea_target_repo}.git"
      argocd_repo_url_direct="$(argocd_gitea_repo_url "${gitea_target_owner}" "${gitea_target_repo}")"
      if gitea_repo_has_readable_refs \
        "${argocd_repo_url_direct}" \
        "${gitea_repo_username_effective}" \
        "${gitea_git_token_effective_value:-${gitea_repo_password_effective}}"; then
        write_secret_file argocd_repo_url "${argocd_repo_url_direct}"
        write_secret_file argocd_repo_username "${gitea_repo_username_effective}"
        write_secret_file argocd_repo_token "${gitea_git_token_effective_value:-${gitea_repo_password_effective}}"
        write_secret_file argocd_repo_branch "${bootstrap_seed_repo_branch:-HEAD}"
        echo "[phase60] trusting existing Gitea bootstrap repo with refs; skipping seed helper and remote reseed"
        echo "[phase60] Gitea repo selected -> ${gitea_repo_url_direct}"
        echo "[phase60] Argo CD repo source -> ${argocd_repo_url_direct}"
      else
        echo "[phase60] existing Gitea bootstrap repo has no refs; seeding from source repo"
        run_or_fail \
          "failed seeding Gitea bootstrap repo from source" \
          seed_gitea_bootstrap_repo \
          "${gitea_repo_password_effective}" \
          "${GITEA_CANONICAL_URL}" \
          "${bootstrap_seed_repo_url}" \
          "${bootstrap_seed_repo_branch}" \
          "${bootstrap_seed_repo_token}" \
          "${gitea_target_owner}" \
          "${gitea_target_repo}"
      fi
      ;;
  esac

  gitea_push_mirror_enabled_effective="${GITEA_PUSH_MIRROR_ENABLED:-$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/gitea_push_mirror_enabled")}"
  gitea_push_mirror_repo_url_effective="${GITEA_PUSH_MIRROR_REPO_URL:-$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/gitea_push_mirror_repo_url")}"
  gitea_push_mirror_username_effective="${GITEA_PUSH_MIRROR_USERNAME:-$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/gitea_push_mirror_username")}"
  gitea_push_mirror_token_effective="${GITEA_PUSH_MIRROR_TOKEN:-$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/gitea_push_mirror_token")}"
  if [[ -n "${openbao_token}" ]]; then
    openbao_push_mirror_token="$(read_openbao_app_field gitea/push-mirror token "${openbao_token}" || true)"
    if [[ -n "${openbao_push_mirror_token}" ]]; then
      gitea_push_mirror_token_effective="${openbao_push_mirror_token}"
      gitea_push_mirror_repo_url_effective="$(read_openbao_app_field gitea/push-mirror remote_url "${openbao_token}" || true)"
      gitea_push_mirror_username_effective="$(read_openbao_app_field gitea/push-mirror username "${openbao_token}" || true)"
      gitea_push_mirror_enabled_effective="1"
    fi
  fi
  if [[ -z "${gitea_push_mirror_repo_url_effective}" ]] && [[ -n "${preferred_seed_repo_url:-}" ]] && repo_url_is_github "${preferred_seed_repo_url}"; then
    gitea_push_mirror_repo_url_effective="${preferred_seed_repo_url}"
  fi
  if [[ -z "${gitea_push_mirror_username_effective}" ]]; then
    gitea_push_mirror_username_effective="${GITEA_SEED_SOURCE_USERNAME:-${ARGOCD_GITHUB_USERNAME:-}}"
  fi
  if [[ -z "${gitea_push_mirror_token_effective}" ]]; then
    gitea_push_mirror_token_effective="${GITEA_SEED_SOURCE_TOKEN:-${ARGOCD_GITHUB_TOKEN:-${GITHUB_SYNC_TOKEN:-}}}"
  fi
  if [[ -z "${gitea_push_mirror_enabled_effective}" ]]; then
    if [[ -n "${gitea_push_mirror_repo_url_effective}" ]] && [[ -n "${gitea_push_mirror_token_effective}" ]]; then
      gitea_push_mirror_enabled_effective="1"
    else
      gitea_push_mirror_enabled_effective="0"
    fi
  fi
  if [[ "${gitea_push_mirror_enabled_effective}" == "1" || "${gitea_push_mirror_enabled_effective}" == "true" || "${gitea_push_mirror_enabled_effective}" == "yes" ]]; then
    if [[ -n "${gitea_push_mirror_repo_url_effective}" ]] && [[ -n "${gitea_push_mirror_username_effective}" ]] && [[ -n "${gitea_push_mirror_token_effective}" ]]; then
      write_secret_file gitea_push_mirror_enabled "1"
      write_secret_file gitea_push_mirror_repo_url "${gitea_push_mirror_repo_url_effective}"
      write_secret_file gitea_push_mirror_username "${gitea_push_mirror_username_effective}"
      write_secret_file gitea_push_mirror_token "${gitea_push_mirror_token_effective}"
      echo "[phase60] Gitea push-mirror hook will reconcile after the secret-delivery foundation is ready"
    else
      echo "[phase60] Gitea push mirror requested but repo URL, username, or token is missing; skipping" >&2
    fi
  else
    echo "[phase60] Gitea push mirror disabled"
  fi

  argocd_repo_url_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_repo_url")"
  argocd_repo_username_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_repo_username")"
  argocd_repo_token_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_repo_token")"
  argocd_repo_branch_effective="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/argocd_repo_branch")"

  if [[ -z "${argocd_repo_url_effective}" ]]; then
    fail_local_requirement "Gitea seed completed without writing argocd_repo_url"
  fi
fi
if [[ "${PHASE60_RECONCILE_ONLY}" == "1" || "${PHASE60_RECONCILE_ONLY}" == "true" ]]; then
  echo "[phase60] reconcile-only mode: skipping Argo CD repo handoff reconciliation"
else
  if [[ -z "${argocd_repo_branch_effective}" ]]; then
    argocd_repo_branch_effective="HEAD"
  fi
  if [[ -n "${argocd_repo_token_effective}" && -z "${argocd_repo_username_effective}" ]]; then
    argocd_repo_username_effective="gitea-admin"
  fi

  if [[ -n "${openbao_token}" ]]; then
    retry_cmd 6 5 "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
      env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
      bao kv put secret/bootstrap/argocd \
        "admin_password=${ARGOCD_ADMIN_PASSWORD:-}" \
        "repo_url=${argocd_repo_url_effective}" \
        "repo_username=${argocd_repo_username_effective}" \
        "repo_token=${argocd_repo_token_effective}" \
        "repo_branch=${argocd_repo_branch_effective}" >/dev/null 2>&1 || true
  fi

  reconcile_argocd_bootstrap_repo \
    "${argocd_repo_url_effective}" \
    "${argocd_repo_username_effective}" \
    "${argocd_repo_token_effective}" \
    "${argocd_repo_branch_effective}" \
    "pods/argocd"
  reconcile_pre_openbao_application_repo \
    "${argocd_repo_url_effective}" \
    "${argocd_repo_branch_effective}" \
    "pods/argocd/platform/pre-openbao"
  verify_gitea_gitops_handoff \
    "${argocd_repo_url_effective}" \
    "${argocd_repo_username_effective}" \
    "${argocd_repo_token_effective}" \
    "${argocd_repo_branch_effective}" \
    "pods/argocd/platform/pre-openbao"
fi

echo "[phase60] enforcing Argo CD proxy mode (server.insecure=true)"
if "${kubectl_bin}" -n argocd get cm argocd-cmd-params-cm >/dev/null 2>&1; then
  "${kubectl_bin}" -n argocd patch cm argocd-cmd-params-cm --type=merge \
    -p '{"data":{"server.insecure":"true"}}'
else
  "${kubectl_bin}" -n argocd create cm argocd-cmd-params-cm \
    --from-literal=server.insecure=true >/dev/null 2>&1 || true
fi

if "${kubectl_bin}" -n argocd get deploy argocd-server >/dev/null 2>&1; then
  if ! "${kubectl_bin}" -n argocd rollout restart deploy argocd-server >/dev/null 2>&1; then
    echo "[phase60] WARNING: Argo CD server restart failed; continuing best-effort" >&2
  elif ! "${kubectl_bin}" -n argocd rollout status deploy argocd-server --timeout=300s >/dev/null 2>&1; then
    echo "[phase60] WARNING: Argo CD server rollout did not complete within 300s; continuing best-effort" >&2
  fi
fi
argocd_debug_dump

echo "[phase60] GitOps handoff complete: Argo CD now points at the seeded Gitea repo"
if [[ "${PHASE60_MODE}" == "handoff" ]]; then
  if [[ -d "${repo_root}/pods/ingress" ]]; then
    echo "[phase60] ensuring ingress front-door VIP before handoff exit"
    run_or_fail \
      "failed ensuring ingress front-door VIP before burn-the-ladder" \
      ensure_routing_frontdoor_vip
  fi
  echo "[phase60] realization checks deferred to the non-blocking realization validation path"
  echo "[phase60] complete (GitOps handoff)"
  exit 0
fi
fi

echo "[phase60] running realization checks (warning-only=${PHASE60_WARNING_ONLY})"

gitea_local_host=""
argocd_local_host=""
gitea_external_host=""
argocd_external_host=""
registry_external_host=""
authentik_external_host=""
alertmanager_external_host=""
grafana_external_host=""
prometheus_external_host=""
local_domain_expected_vip=""

# Ensure the namespace exists when applying kustomize directly (Argo would create it,
# but this path keeps routing online immediately).
if ! "${kubectl_bin}" create namespace ingress --dry-run=client -o yaml | "${kubectl_bin}" apply -f - >/dev/null; then
  fail_local_requirement "failed to ensure ingress namespace exists"
fi

if [[ -d "${repo_root}/pods/ingress" ]]; then
  gitea_external_host="gitea.${CLUSTER_DOMAIN}"
  argocd_external_host="argocd.${CLUSTER_DOMAIN}"
  registry_external_host="registry.${CLUSTER_DOMAIN}"
  gitea_local_host="gitea.${CLUSTER_LOCAL_DOMAIN}"
  argocd_local_host="argocd.${CLUSTER_LOCAL_DOMAIN}"
  authentik_external_host="authentik.${CLUSTER_DOMAIN}"
  authentik_local_host="authentik.${CLUSTER_LOCAL_DOMAIN}"
  alertmanager_external_host="alertmanager.${CLUSTER_DOMAIN}"
  grafana_external_host="grafana.${CLUSTER_DOMAIN}"
  prometheus_external_host="prometheus.${CLUSTER_DOMAIN}"

  external_dns_bootstrap_hosts="${gitea_external_host},${argocd_external_host},${registry_external_host},${authentik_external_host},${alertmanager_external_host},${grafana_external_host},${prometheus_external_host}"

  echo "[phase60] ingress hostnames: external=${external_dns_bootstrap_hosts} local=${gitea_local_host},${argocd_local_host}"
  # The Authentik forward-auth ingresses use the auth-snippet annotation, and the RKE2
  # nginx admission webhook rejects snippet annotations until the controller ConfigMap
  # allows them. Argo CD would apply that ConfigMap later, but this phase applies the
  # ingresses first, so apply it here and wait until the webhook actually accepts a
  # snippet ingress. A server-side dry run exercises the same admission check.
  echo "[phase60] allowing ingress snippet annotations before applying forward-auth ingresses"
  run_or_fail \
    "failed applying pods/ingress/nginx-controller-config.yaml" \
    "${kubectl_bin}" apply -f "${repo_root}/pods/ingress/nginx-controller-config.yaml"
  snippet_probe="${repo_root}/pods/ingress/nginx-routing/gitea-public-ingress.yaml"
  snippet_ready=0
  # The probe ingress lives in the gitea namespace; without it there is nothing to
  # check yet, and any ingress that needs snippets is skipped for the same reason.
  if ! "${kubectl_bin}" get namespace gitea >/dev/null 2>&1; then
    snippet_ready=1
  fi
  for probe in $(seq 1 30); do
    [[ "${snippet_ready}" == "1" ]] && break
    if "${kubectl_bin}" apply --dry-run=server -f "${snippet_probe}" >/dev/null 2>&1; then
      snippet_ready=1
      break
    fi
    if [[ "${probe}" == "1" ]]; then sleep 1; else sleep 2; fi
  done
  if [[ "${snippet_ready}" != "1" ]]; then
    echo "[phase60] warning: ingress admission still rejects snippet annotations after 60s; the next apply will show why"
  fi
  echo "[phase60] applying early-safe ingress resources"
  run_or_fail \
    "failed applying early-safe ingress resources" \
    "${kubectl_bin}" apply -f "${repo_root}/pods/ingress/ingress-cluster-config.yaml" \
      -f "${repo_root}/pods/ingress/external-dns/rbac.yaml" \
      -f "${repo_root}/pods/ingress/external-dns/deployment.yaml" \
      -f "${repo_root}/pods/ingress/nginx-routing/gitea-ingress.yaml" \
      -f "${repo_root}/pods/ingress/nginx-routing/argocd-ingress.yaml" \
      -f "${repo_root}/pods/ingress/nginx-routing/registry-ingress.yaml"
  for optional_ns in authentik; do
    if "${kubectl_bin}" get namespace "${optional_ns}" >/dev/null 2>&1; then
      echo "[phase60] applying optional ingress for namespace ${optional_ns}"
      case "${optional_ns}" in
        authentik)
          run_or_fail \
            "failed applying pods/ingress/nginx-routing/authentik-ingress.yaml" \
            "${kubectl_bin}" apply -f "${repo_root}/pods/ingress/nginx-routing/authentik-ingress.yaml"
          ;;
      esac
    else
      echo "[phase60] namespace ${optional_ns} not present yet; skipping optional ingress"
    fi
  done
  if [[ -d "${repo_root}/pods/ingress/observability-routing" ]]; then
    if "${kubectl_bin}" get namespace observability >/dev/null 2>&1; then
      echo "[phase60] applying pods/ingress/observability-routing"
      run_or_fail \
        "failed applying pods/ingress/observability-routing" \
        "${kubectl_bin}" apply -k "${repo_root}/pods/ingress/observability-routing"
    else
      echo "[phase60] observability namespace not present yet; skipping pods/ingress/observability-routing"
    fi
  fi
  run_or_fail \
    "failed applying kube-vip manifests" \
    apply_kube_vip_manifests

  routing_service_ref="$(wait_for_routing_frontdoor_service || true)"
  if [[ -n "${routing_service_ref}" ]]; then
    routing_service_ns="${routing_service_ref%%/*}"
    routing_service_name="${routing_service_ref##*/}"
    desired_vip="${INGRESS_EXTERNAL_VIP:-${INGRESS_INTERNAL_VIP:-}}"
    desired_service_type="LoadBalancer"
    existing_lb_class="$(extract_ingress_lb_class "${routing_service_ns}" "${routing_service_name}")"

    echo "[phase60] setting ${routing_service_ref} type=${desired_service_type}"
    run_or_fail \
      "failed setting service type on ${routing_service_ref}" \
      "${kubectl_bin}" -n "${routing_service_ns}" patch svc "${routing_service_name}" --type=merge \
        -p "{\"spec\":{\"type\":\"${desired_service_type}\"}}"

    existing_lb_class="$(extract_ingress_lb_class "${routing_service_ns}" "${routing_service_name}")"
    if [[ -n "${existing_lb_class}" ]]; then
      echo "[phase60] warning: ${routing_service_ref} already has loadBalancerClass=${existing_lb_class}; Phase 50 will not mutate it" >&2
    fi

    if [[ -n "${desired_vip}" ]]; then
      echo "[phase60] pinning ${routing_service_ref} vip=${desired_vip}"
      run_or_fail \
        "failed pinning VIP on ${routing_service_ref}" \
        "${kubectl_bin}" -n "${routing_service_ns}" patch svc "${routing_service_name}" --type=merge \
          -p "{\"spec\":{\"loadBalancerIP\":\"${desired_vip}\"},\"metadata\":{\"annotations\":{\"kube-vip.io/loadbalancerIP\":null,\"kube-vip.io/loadbalancerIPs\":\"${desired_vip}\"}}}"
    else
      echo "[phase60] requesting ${routing_service_ref} vip via DHCP (0.0.0.0)"
      run_or_fail \
        "failed requesting DHCP VIP on ${routing_service_ref}" \
        "${kubectl_bin}" -n "${routing_service_ns}" patch svc "${routing_service_name}" --type=merge \
          -p "{\"spec\":{\"loadBalancerIP\":\"0.0.0.0\"},\"metadata\":{\"annotations\":{\"kube-vip.io/loadbalancerIP\":\"0.0.0.0\",\"kube-vip.io/loadbalancerIPs\":null}}}"

      concrete_vip="$(wait_for_concrete_ingress_vip "${routing_service_ns}" "${routing_service_name}" "${PHASE60_INGRESS_VIP_WAIT_TIMEOUT:-180}" "${PHASE60_INGRESS_VIP_WAIT_DELAY:-5}" || true)"
      if [[ -z "${concrete_vip}" ]]; then
        fail_local_requirement "failed waiting for concrete ingress VIP assignment on ${routing_service_ref}"
      fi
      echo "[phase60] ${routing_service_ref} assigned vip=${concrete_vip}"
      desired_vip="${concrete_vip}"
      run_or_fail \
        "failed persisting assigned VIP on ${routing_service_ref}" \
        "${kubectl_bin}" -n "${routing_service_ns}" patch svc "${routing_service_name}" --type=merge \
          -p "{\"spec\":{\"loadBalancerIP\":\"${desired_vip}\"},\"metadata\":{\"annotations\":{\"kube-vip.io/loadbalancerIP\":null,\"kube-vip.io/loadbalancerIPs\":\"${desired_vip}\"}}}"
    fi

    # Keep external-dns host ownership on the selected front door for public .services records.
    "${kubectl_bin}" -n "${routing_service_ns}" patch svc "${routing_service_name}" --type=merge \
      -p "{\"metadata\":{\"annotations\":{\"external-dns.alpha.kubernetes.io/hostname\":\"${external_dns_bootstrap_hosts}\"}}}" >/dev/null 2>&1 || true

    effective_pair="$(extract_ingress_lb_settings "${routing_service_ns}" "${routing_service_name}")"
    vip_eff="${effective_pair%%|*}"
    status_vip_eff="${effective_pair#*|}"

    if [[ -z "${vip_eff}" && -n "${status_vip_eff}" ]]; then
      vip_eff="${status_vip_eff}"
    fi
    if [[ -z "${vip_eff}" ]]; then
      echo "[phase60] warning: unable to determine ingress VIP from ${routing_service_ref}; skipping strict VIP/DNS IP match for local domains"
      local_domain_expected_vip=""
    else
      internal_vip_eff="${vip_eff}"
      external_vip_eff="${vip_eff}"
      local_domain_expected_vip="${vip_eff}"
      emit_dns_update_window_notice \
        "${vip_eff}" \
        "$(gitea_local_domain_retry_count)" \
        "${PHASE60_DOMAIN_CHECK_DELAY}"
    fi
    if [[ -z "${internal_vip_eff:-}" ]]; then
      internal_vip_eff="${INGRESS_INTERNAL_VIP:-}"
    fi
    if [[ -z "${external_vip_eff:-}" ]]; then
      external_vip_eff="${INGRESS_EXTERNAL_VIP:-}"
    fi

    write_secret_file ingress_internal_vip "${internal_vip_eff}"
    write_secret_file ingress_external_vip "${external_vip_eff}"

    # Persist discovered network configuration without misclassifying it as a credential.
    cat <<EOF | "${kubectl_bin}" -n ingress apply -f - >/dev/null 2>&1 || true
apiVersion: v1
kind: ConfigMap
metadata:
  name: ingress-vip-config
data:
  ingress_internal_vip: "${internal_vip_eff}"
  ingress_external_vip: "${external_vip_eff}"
  ingress_controller_service: "${routing_service_ref}"
EOF
  else
    fail_local_requirement "missing authoritative ingress front-door Service after wait (expected kube-system/rke2-ingress-nginx-controller or ingress-nginx/ingress-nginx-controller)"
  fi
else
  fail_local_requirement "missing ${repo_root}/pods/ingress"
fi

external_dns_available=0

# external-dns authenticates through its CSI/OpenBao mount. Applying the
# workload creates the delivery Secret only after that mount authenticates.
if [[ -d "${repo_root}/pods/ingress/external-dns" ]]; then
  if ensure_external_dns_cloudflare_secret; then
    external_dns_available=1
    run_or_fail \
      "failed applying external-dns manifests with CLUSTER_DOMAIN=${CLUSTER_DOMAIN}" \
      apply_external_dns_manifests
  else
    echo "[phase60] skip: OpenBao source ingress/external-dns is unavailable"
  fi
else
  echo "[phase60] skip: missing ${repo_root}/pods/ingress/external-dns"
fi

run_or_fail \
  "Gitea GitOps application did not settle after handoff" \
  wait_for_gitea_gitops_settle

if [[ "${BOOTSTRAP_GITEA_GOLDEN_PATH_REQUIRED}" == "1" || "${BOOTSTRAP_GITEA_GOLDEN_PATH_REQUIRED}" == "true" ]]; then
  require_gitea_golden_path
fi

run_or_fail \
  "Gitea service discovery does not resolve to a ready registry endpoint" \
  require_gitea_service_contract

# Installing the hook before the full Gitea Application sync races its
# Recreate rollout and leaves the projected credential volume unavailable.
# OpenBao is authoritative here, so a disabled/unconfigured mirror is a no-op.
if ! configure_gitea_push_mirror \
  "${GITEA_SEED_TARGET_OWNER:-gitea-admin}" \
  "${GITEA_SEED_TARGET_REPO:-cluster}"; then
  echo "[phase60] WARNING: failed configuring Gitea push mirror after the final Gitea rollout" >&2
fi

run_or_fail \
  "failed establishing internal Gitea registry bootstrap path" \
  wait_for_gitea_registry_bootstrap_path

run_or_fail \
  "failed ensuring ansible-runner image pull secret" \
  ensure_ansible_runner_pull_secret

run_or_fail \
  "failed publishing ansible-runner image to Gitea registry" \
  publish_ansible_runner_image

run_or_fail \
  "failed pinning ansible-runner image in Gitea GitOps main" \
  pin_ansible_runner_gitops_image

run_or_fail \
  "failed applying ansible-runner deployment with derived ANSIBLE_RUNNER_IMAGE" \
  apply_ansible_runner_deployment

if [[ -z "${gitea_local_host}" || -z "${argocd_local_host}" ]]; then
  fail_local_requirement "local ingress hosts were not computed"
fi

domain_rc=0
check_domain_with_retry "${gitea_local_host}" "${local_domain_expected_vip}" "$(gitea_local_domain_retry_count)" || domain_rc=$?
if [[ "${domain_rc}" -ne 0 ]]; then
  gitea_debug_dump "local-domain-check-${domain_rc}"
  if [[ "${domain_rc}" -eq 2 ]]; then
    if [[ "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "1" || "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "true" ]]; then
      fail_local_requirement "${gitea_local_host} returned unexpected HTTP status ${PHASE60_LAST_HTTP_CODE:-unknown} after waiting for Gitea readiness"
    fi
    echo "[phase60] warning: ${gitea_local_host} returned unexpected HTTP status ${PHASE60_LAST_HTTP_CODE:-unknown} after waiting for Gitea readiness (non-strict local mode; possible stale DNS/VIP drift)" >&2
  elif [[ "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "1" || "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "true" ]]; then
    fail_local_requirement "${gitea_local_host} failed DNS/HTTP validation after waiting for Gitea readiness"
  else
    echo "[phase60] warning: ${gitea_local_host} failed DNS/HTTP validation after waiting for Gitea readiness (non-strict local mode; possible stale DNS/VIP drift)" >&2
  fi
fi
domain_rc=0
check_domain_with_retry "${argocd_local_host}" "${local_domain_expected_vip}" "$(local_domain_retry_count)" || domain_rc=$?
if [[ "${domain_rc}" -ne 0 ]]; then
  if [[ "${domain_rc}" -eq 2 ]]; then
    if [[ "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "1" || "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "true" ]]; then
      fail_local_requirement "${argocd_local_host} returned unexpected HTTP status ${PHASE60_LAST_HTTP_CODE:-unknown} after retries"
    fi
    echo "[phase60] warning: ${argocd_local_host} returned unexpected HTTP status ${PHASE60_LAST_HTTP_CODE:-unknown} after retries (non-strict local mode; possible stale DNS/VIP drift)" >&2
  elif [[ "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "1" || "${PHASE60_LOCAL_DOMAIN_CHECK_STRICT}" == "true" ]]; then
    fail_local_requirement "${argocd_local_host} failed DNS/HTTP validation after retries"
  else
    echo "[phase60] warning: ${argocd_local_host} failed DNS/HTTP validation after retries (non-strict local mode; possible stale DNS/VIP drift)" >&2
  fi
fi

if [[ -z "${gitea_external_host}" || -z "${argocd_external_host}" ]]; then
  fail_local_requirement "external ingress hosts were not computed"
fi
if [[ "${external_dns_available}" -eq 1 ]]; then
  domain_rc=0
  check_domain_with_retry "${gitea_external_host}" "" 1 || domain_rc=$?
  if [[ "${domain_rc}" -ne 0 ]]; then
    if [[ "${domain_rc}" -eq 2 ]]; then
      echo "[phase60] warning: ${gitea_external_host} returned unexpected HTTP status ${PHASE60_LAST_HTTP_CODE:-unknown} (external warning-only mode; possible stale DNS/VIP drift)" >&2
    else
      echo "[phase60] warning: ${gitea_external_host} failed DNS/HTTP validation (external warning-only mode; possible stale DNS/VIP drift)" >&2
    fi
  fi
  domain_rc=0
  check_domain_with_retry "${argocd_external_host}" "" 1 || domain_rc=$?
  if [[ "${domain_rc}" -ne 0 ]]; then
    if [[ "${domain_rc}" -eq 2 ]]; then
      echo "[phase60] warning: ${argocd_external_host} returned unexpected HTTP status ${PHASE60_LAST_HTTP_CODE:-unknown} (external warning-only mode; possible stale DNS/VIP drift)" >&2
    else
      echo "[phase60] warning: ${argocd_external_host} failed DNS/HTTP validation (external warning-only mode; possible stale DNS/VIP drift)" >&2
    fi
  fi
else
  echo "[phase60] skipping external hostname validation because external-dns is not configured for this bootstrap run"
fi

argocd_debug_dump
run_or_fail "Rancher origin did not become healthy after rollout" require_rancher_origin_ready
run_or_fail "cloudflared did not become ready" require_cloudflared_ready

echo "[phase60] complete"
