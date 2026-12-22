#!/usr/bin/env bash
# Shared mechanics for the phase-based bootstrap entrypoints.
# Keep phase-specific policy and logging in each entrypoint; this file owns
# reusable cluster and credential operations that must behave identically.

bootstrap_control_pair_resolve_kubectl() {
  if command -v kubectl >/dev/null 2>&1; then
    command -v kubectl
    return 0
  fi
  if [[ -x /var/lib/rancher/rke2/bin/kubectl ]]; then
    printf '%s\n' /var/lib/rancher/rke2/bin/kubectl
    return 0
  fi
  return 1
}

bootstrap_control_pair_prepare_repo() {
  local repo_root="$1"
  cd "${repo_root}"
  if [[ -z "${ANSIBLE_CONFIG:-}" && -f "${repo_root}/ansible/ansible.cfg" ]]; then
    export ANSIBLE_CONFIG="${repo_root}/ansible/ansible.cfg"
  fi
  export ANSIBLE_ROLES_PATH="${repo_root}/ansible/automation-roles:${repo_root}/ansible/playbooks/roles:/etc/ansible/roles:/usr/share/ansible/roles"
}

retry_cmd() {
  local attempts="${1:-5}"
  local sleep_seconds="${2:-5}"
  shift 2
  local i=1
  local -a cmd=("$@")
  local started=$SECONDS rc
  if [[ -n "${RETRY_CMD_TIMEOUT:-}" ]] && command -v timeout >/dev/null 2>&1; then
    cmd=(timeout "${RETRY_CMD_TIMEOUT}" "${cmd[@]}")
  fi
  while (( i <= attempts )); do
    if "${cmd[@]}"; then
      if (( i > 1 )) && declare -F bootstrap_diag_step >/dev/null; then
        bootstrap_diag_step retry-recovered "${FUNCNAME[1]:-main}:${BASH_LINENO[0]} attempt=${i}/${attempts}" "${started}" 0
      fi
      return 0
    else
      rc=$?
    fi
    if declare -F bootstrap_diag_step >/dev/null; then
      bootstrap_diag_step attempt-failed "${FUNCNAME[1]:-main}:${BASH_LINENO[0]} attempt=${i}/${attempts}" "${started}" "${rc}" warning
    fi
    if (( i == attempts )); then
      return 1
    fi
    sleep "${sleep_seconds}"
    i=$((i + 1))
  done
  return 1
}

timeout_to_seconds() {
  local raw="${1:-300s}"
  local value="${raw//[[:space:]]/}"
  if [[ "${value}" =~ ^([0-9]+)s$ ]]; then
    printf '%s' "${BASH_REMATCH[1]}"
  elif [[ "${value}" =~ ^([0-9]+)m$ ]]; then
    printf '%s' "$(( ${BASH_REMATCH[1]} * 60 ))"
  elif [[ "${value}" =~ ^([0-9]+)h$ ]]; then
    printf '%s' "$(( ${BASH_REMATCH[1]} * 3600 ))"
  elif [[ "${value}" =~ ^[0-9]+$ ]]; then
    printf '%s' "${value}"
  else
    printf '%s' "300"
  fi
}

bootstrap_control_pair_application_paths() {
  local stage="${1:?application stage}"
  case "${stage}" in
    foundation)
      cat <<'PATHS'
pods/secrets/csi-secrets-store.app.yaml
pods/secrets/openbao-csi-provider.app.yaml
pods/secrets/external-secrets.app.yaml
pods/secrets/openbao-sync.app.yaml
PATHS
      ;;
    firstboot)
      cat <<'PATHS'
pods/gitea/gitea.app.yaml
pods/gitea/gitea-secret-sync.app.yaml
pods/ansible/ansible.app.yaml
pods/cloudflared/cloudflared.app.yaml
pods/authentik/authentik-blueprints.app.yaml
pods/authentik/authentik.app.yaml
pods/authentik/authentik-secret-sync.app.yaml
pods/observability/prometheus.app.yaml
pods/observability/alertmanager.app.yaml
pods/observability/grafana.app.yaml
pods/observability/grafana-csi.app.yaml
pods/observability/monitoring-integrations.app.yaml
pods/observability/ntfy.app.yaml
pods/observability/apprise.app.yaml
pods/secrets/csi-secrets-store.app.yaml
pods/secrets/openbao-csi-provider.app.yaml
pods/secrets/openbao-sync.app.yaml
pods/secrets/external-secrets.app.yaml
pods/secrets/reloader.app.yaml
pods/ingress/ingress-routing.app.yaml
pods/ingress/ingress-vip.app.yaml
pods/ingress/kube-vip.app.yaml
pods/operations/kured.app.yaml
PATHS
      ;;
    *)
      echo "unknown bootstrap ApplicationSet stage: ${stage}" >&2
      return 2
      ;;
  esac
}

# Render the same GitOps source in three safe stages: secret-delivery
# foundation, the named first-boot Applications, and the canonical full set.
# The first-boot root Application is deliberately not automated; its source in
# Gitea remains canonical and is re-enabled only after first-boot completion.
bootstrap_control_pair_render_gitops_manifests() {
  local repo_root="${1:?repository root}"
  local rendered_dir="${2:?render output directory}"
  local repo_url="${3:?GitOps repository URL}"
  local repo_branch="${4:-main}"
  local app_path=""
  local -a foundation_paths=()
  local -a firstboot_paths=()

  while IFS= read -r app_path; do
    [[ -n "${app_path}" ]] && foundation_paths+=("${app_path}")
  done < <(bootstrap_control_pair_application_paths foundation)
  while IFS= read -r app_path; do
    [[ -n "${app_path}" ]] && firstboot_paths+=("${app_path}")
  done < <(bootstrap_control_pair_application_paths firstboot)

  python3 - "${repo_root}" "${rendered_dir}" "${repo_url}" "${repo_branch}" \
    "${foundation_paths[@]}" -- "${firstboot_paths[@]}" <<'PY'
import pathlib
import re
import sys

repo_root, rendered_dir, repo_url, repo_branch, *path_args = sys.argv[1:]
separator = path_args.index("--")
foundation_paths = path_args[:separator]
firstboot_paths = path_args[separator + 1 :]
source_dir = pathlib.Path(repo_root) / "pods/argocd/bootstrap"
output_dir = pathlib.Path(rendered_dir)
repo_branch = repo_branch or "main"

if not foundation_paths or not firstboot_paths:
    raise SystemExit("bootstrap ApplicationSet path lists must not be empty")
for paths in (foundation_paths, firstboot_paths):
    if len(paths) != len(set(paths)):
        raise SystemExit("bootstrap ApplicationSet path list contains duplicates")
    for app_path in paths:
        if not app_path.startswith("pods/") or not app_path.endswith(".app.yaml"):
            raise SystemExit(f"invalid bootstrap Application definition path: {app_path}")
        if not (pathlib.Path(repo_root) / app_path).is_file():
            raise SystemExit(f"bootstrap Application definition is missing: {app_path}")

url_patterns = [
    r"http://[^/\s]+\.gitea\.svc\.cluster\.local:3000/gitea-admin/cluster\.git",
    r"http://[^/\s]+\.gitea\.svc\.[^/\s]+:3000/gitea-admin/cluster\.git",
    r"http://gitea\.[^/\s]+/gitea-admin/cluster\.git",
]

def render_source(name: str) -> str:
    text = (source_dir / name).read_text(encoding="utf-8")
    for pattern in url_patterns:
        text = re.sub(pattern, lambda _match: repo_url, text)
    if name == "app-of-apps.yaml":
        text, count = re.subn(
            r"(?m)^    targetRevision:\s*.*$",
            f"    targetRevision: {repo_branch}",
            text,
            count=1,
        )
    else:
        text, count = re.subn(
            r"(?m)^        revision:\s*.*$",
            f"        revision: {repo_branch}",
            text,
            count=1,
        )
    if count != 1:
        raise SystemExit(f"expected one repository branch in {name}, found {count}")
    return text

app_of_apps = render_source("app-of-apps.yaml")
held_app, count = re.subn(
    r"(?m)^    automated:\n(?:^      [^\n]*\n)+",
    "",
    app_of_apps,
    count=1,
)
if count != 1:
    raise SystemExit("could not disable app-of-apps automation for first-boot hold")
output_dir.joinpath("app-of-apps-full.yaml").write_text(app_of_apps, encoding="utf-8")
output_dir.joinpath("app-of-apps-held.yaml").write_text(held_app, encoding="utf-8")

app_set = render_source("applicationset.yaml")
path_pattern = re.compile(r"(?m)^ {10}- path: pods/\*/\*\.app\.yaml[ \t]*$")

def render_path_set(paths: list[str], stage: str) -> str:
    paths_yaml = "\n".join(f"          - path: {path}" for path in paths)
    text, count = path_pattern.subn(paths_yaml, app_set, count=1)
    if count != 1:
        raise SystemExit("ApplicationSet app-definition generator path was not found")
    text, count = re.subn(
        r"(?m)^  namespace: argocd$",
        "  namespace: argocd\n"
        "  annotations:\n"
        f'    bootstrap.adaetum.io/firstboot-stage: "{stage}"',
        text,
        count=1,
    )
    if count != 1:
        raise SystemExit("ApplicationSet metadata namespace was not found")
    return text

output_dir.joinpath("applicationset-full.yaml").write_text(app_set, encoding="utf-8")
output_dir.joinpath("applicationset-foundation.yaml").write_text(
    render_path_set(foundation_paths, "foundation"), encoding="utf-8"
)
output_dir.joinpath("applicationset-firstboot.yaml").write_text(
    render_path_set(firstboot_paths, "firstboot"), encoding="utf-8"
)
PY
}

read_secret_file() {
  local path="$1"
  if [[ -f "${path}" ]]; then
    tr -d '\n' <"${path}"
  fi
}

# Helpers below are extracted only when both phase entrypoints use the exact same implementation.

# Credentials, secrets, and small data helpers

read_secret_key_plain() {
  local namespace="$1"
  local secret_name="$2"
  local key="$3"
  local raw=""
  raw="$("${kubectl_bin}" -n "${namespace}" get secret "${secret_name}" -o "jsonpath={.data.${key}}" 2>/dev/null || true)"
  if [[ -z "${raw}" ]]; then
    return 0
  fi
  printf '%s' "${raw}" | base64 -d 2>/dev/null | tr -d '\r\n' || true
}
read_configmap_key_plain() {
  local namespace="$1"
  local configmap_name="$2"
  local key="$3"
  "${kubectl_bin}" -n "${namespace}" get configmap "${configmap_name}" \
    -o "jsonpath={.data.${key}}" 2>/dev/null | tr -d '\r\n' || true
}
base64url() {
  openssl base64 -A | tr '+/' '-_' | tr -d '='
}
github_app_mint_token() {
  local key_file=""
  local now=""
  local iat=""
  local exp=""
  local header=""
  local payload=""
  local unsigned=""
  local signature=""
  local jwt=""
  local token_json=""

  [ -n "${GITHUB_APP_ID:-}" ] || return 1
  [ -n "${GITHUB_APP_INSTALLATION_ID:-}" ] || return 1
  [ -n "${GITHUB_APP_PRIVATE_KEY_B64:-}" ] || return 1

  key_file="$(mktemp)"
  if ! printf "%s" "${GITHUB_APP_PRIVATE_KEY_B64}" | base64 -d > "${key_file}" 2>/dev/null; then
    rm -f "${key_file}"
    return 1
  fi

  now="$(date +%s)"
  iat=$((now - 60))
  exp=$((now + 540))
  header='{"alg":"RS256","typ":"JWT"}'
  payload="{\"iat\":${iat},\"exp\":${exp},\"iss\":\"${GITHUB_APP_ID}\"}"
  unsigned="$(printf '%s' "${header}" | base64url).$(printf '%s' "${payload}" | base64url)"
  signature="$(printf '%s' "${unsigned}" | openssl dgst -sha256 -sign "${key_file}" | base64url)"
  rm -f "${key_file}"

  jwt="${unsigned}.${signature}"
  token_json="$(
    curl -fsSL -X POST "https://api.github.com/app/installations/${GITHUB_APP_INSTALLATION_ID}/access_tokens" \
      -H "Authorization: Bearer ${jwt}" \
      -H "Accept: application/vnd.github+json"
  )" || return 1

  printf '%s' "${token_json}" | python3 - <<'PY'
import json,sys
try:
  print(json.load(sys.stdin).get("token",""))
except Exception:
  print("")
PY
}
github_token_looks_like_pat() {
  case "${1:-}" in
    github_pat_*|ghp_*|gho_*|ghu_*) return 0 ;;
    *) return 1 ;;
  esac
}
infer_repo_owner_from_url() {
  python3 - <<'PY' "${1:-}"
import sys, urllib.parse
value=(sys.argv[1] if len(sys.argv) > 1 else "").strip()
owner=""
try:
  parsed=urllib.parse.urlparse(value)
  path=(parsed.path or "").strip("/")
  parts=path.split("/") if path else []
  if len(parts) >= 2:
    owner=parts[-2]
except Exception:
  owner=""
print((owner or "").strip())
PY
}
token_debug_kind() {
  local token="${1:-}"
  if [[ -z "${token}" ]]; then
    printf 'missing'
    return 0
  fi
  if github_token_looks_like_pat "${token}"; then
    printf 'pat'
    return 0
  fi
  case "${token}" in
    ghs_*) printf 'installation-token' ;;
    github_app_*) printf 'app-token' ;;
    *) printf 'opaque-token' ;;
  esac
}
detect_kube_service_domain() {
  local corefile=""
  corefile="$("${kubectl_bin}" -n kube-system get configmap rke2-coredns-rke2-coredns -o jsonpath='{.data.Corefile}' 2>/dev/null || true)"
  if [[ -z "${corefile}" ]]; then
    corefile="$("${kubectl_bin}" -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}' 2>/dev/null || true)"
  fi
  if [[ -z "${corefile}" ]]; then
    printf 'cluster.local'
    return 0
  fi
  python3 - <<'PY' "${corefile}"
import re,sys
corefile=(sys.argv[1] if len(sys.argv) > 1 else "")
m=re.search(r'kubernetes\s+([^\s{]+)', corefile)
print((m.group(1).strip() if m else "cluster.local") or "cluster.local")
PY
}
read_k8s_secret_key() {
  local namespace="$1"
  local secret_name="$2"
  local key="$3"
  local raw=""
  raw="$("${kubectl_bin}" -n "${namespace}" get secret "${secret_name}" -o "jsonpath={.data.${key}}" 2>/dev/null || true)"
  if [[ -n "${raw}" ]]; then
    printf '%s' "${raw}" | base64 -d 2>/dev/null || true
  fi
}
write_secret_file() {
  local name="$1"
  local value="$2"
  if [[ -z "${BOOTSTRAP_SECRET_DIR:-}" ]]; then
    return 0
  fi
  mkdir -p "${BOOTSTRAP_SECRET_DIR}"
  chmod 0700 "${BOOTSTRAP_SECRET_DIR}" 2>/dev/null || true
  printf '%s\n' "${value}" > "${BOOTSTRAP_SECRET_DIR}/${name}"
  chmod 0600 "${BOOTSTRAP_SECRET_DIR}/${name}" 2>/dev/null || true
}
generate_random_secret_value() {
  local length="${1:-24}"
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -base64 "${length}" | tr -d '\r\n'
    return 0
  fi
  if command -v python3 >/dev/null 2>&1; then
    python3 - <<'PY' "${length}"
import secrets
import string
import sys
length = int(sys.argv[1]) if len(sys.argv) > 1 else 24
alphabet = string.ascii_letters + string.digits + "-_"
print("".join(secrets.choice(alphabet) for _ in range(length)), end="")
PY
    return 0
  fi
  return 1
}
read_openbao_app_field() {
  local path="${1:-}"
  local field="${2:-}"
  local openbao_token="${3:-}"

  if [[ -z "${path}" || -z "${field}" || -z "${openbao_token}" || -z "${kubectl_bin:-}" ]]; then
    return 0
  fi
  "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
    env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
    bao kv get -field="${field}" "secret/apps/${path}" 2>/dev/null | tr -d '\r\n' || true
}

# Return an address that host-side bootstrap checks can actually reach. A
# headless Service reports clusterIP=None, so use its first ready endpoint
# rather than allowing that Kubernetes sentinel to become a hostname.
bootstrap_service_address() {
  local kubectl_command="${1:-}"
  local namespace="${2:-}"
  local service_name="${3:-}"
  local address=""

  if [[ -z "${kubectl_command}" || -z "${namespace}" || -z "${service_name}" ]]; then
    return 0
  fi

  address="$("${kubectl_command}" -n "${namespace}" get svc "${service_name}" \
    -o jsonpath='{.spec.clusterIP}' 2>/dev/null || true)"
  address="$(printf '%s' "${address}" | tr -d '\r\n[:space:]')"
  if [[ -n "${address}" && "${address}" != "None" && "${address}" != "<none>" ]]; then
    printf '%s' "${address}"
    return 0
  fi

  address="$("${kubectl_command}" -n "${namespace}" get endpoints "${service_name}" \
    -o jsonpath='{.subsets[0].addresses[0].ip}' 2>/dev/null || true)"
  address="$(printf '%s' "${address}" | tr -d '\r\n[:space:]')"
  if [[ -n "${address}" && "${address}" != "None" && "${address}" != "<none>" ]]; then
    printf '%s' "${address}"
  fi
}

seed_openbao_app_fields() {
  local path="${1:-}"
  local openbao_token="${2:-}"
  shift 2 || true
  local pair=""
  local field=""
  local existing=""
  local -a missing=()

  if [[ -z "${path}" || -z "${openbao_token}" || -z "${kubectl_bin:-}" || "$#" -eq 0 ]]; then
    return 0
  fi

  for pair in "$@"; do
    field="${pair%%=*}"
    existing="$(read_openbao_app_field "${path}" "${field}" "${openbao_token}")"
    if [[ -z "${existing}" ]]; then
      missing+=("${pair}")
    fi
  done
  if [[ "${#missing[@]}" -eq 0 ]]; then
    return 0
  fi

  retry_cmd 6 5 "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
    env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
    bao kv patch "secret/apps/${path}" "${missing[@]}" >/dev/null 2>&1 || \
    retry_cmd 6 5 "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
      env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
      bao kv put "secret/apps/${path}" "${missing[@]}" >/dev/null
}

# Gitea is installed by Phase 50 after OpenBao already exists. Once Gitea is
# healthy, adopt the chart-generated database credentials so OpenBao becomes
# their recovery authority before the GitOps handoff exposes the corresponding
# ExternalSecret. This cannot run in Phase 40 because Gitea does not exist yet
# on a clean installation.
bootstrap_adopt_gitea_postgresql_credentials() {
  local kubectl_path="${1:?kubectl path}"
  # Bash functions use dynamic scope; keep the existing secret/OpenBao helpers
  # on the explicitly supplied client instead of an ambient caller value.
  local kubectl_bin="${kubectl_path}"
  local openbao_token="${2:?OpenBao token}"
  local attempts="${3:-60}"
  local delay="${4:-5}"
  local attempt=0
  local postgres_password=""
  local app_password=""
  local replication_password=""
  local -a postgresql_args=()

  for ((attempt = 1; attempt <= attempts; attempt++)); do
    postgres_password="$(read_k8s_secret_key gitea gitea-postgresql postgres-password)"
    app_password="$(read_k8s_secret_key gitea gitea-postgresql password)"
    replication_password="$(read_k8s_secret_key gitea gitea-postgresql replication-password)"
    if [[ -n "${postgres_password}" && -n "${app_password}" ]]; then
      break
    fi
    if (( attempt < attempts )); then
      sleep "${delay}"
    fi
  done

  if [[ -z "${postgres_password}" || -z "${app_password}" ]]; then
    echo "[gitea-postgresql] timed out waiting for chart-generated database credentials" >&2
    return 1
  fi

  postgresql_args=(
    "postgres-password=${postgres_password}"
    "password=${app_password}"
  )
  if [[ -n "${replication_password}" ]]; then
    postgresql_args+=("replication-password=${replication_password}")
  fi
  seed_openbao_app_fields gitea/postgresql "${openbao_token}" \
    "${postgresql_args[@]}"
  echo "[gitea-postgresql] adopted chart-generated database credentials into OpenBao"
}
# Ansible-runner image and registry helpers

ansible_runner_image_effective() {
  local registry_host=""
  if [[ -n "${ANSIBLE_RUNNER_IMAGE:-}" ]]; then
    registry_host="$(ansible_runner_registry_host_effective)"
    python3 - <<'PY' "${ANSIBLE_RUNNER_IMAGE}" "${registry_host}"
import sys
image = (sys.argv[1] if len(sys.argv) > 1 else "").strip()
registry_host = (sys.argv[2] if len(sys.argv) > 2 else "").strip()
if not image or not registry_host or "/" not in image:
    print(image, end="")
    raise SystemExit(0)
parts = image.split("/", 1)
print(f"{registry_host}/{parts[1]}", end="")
PY
    return 0
  fi
  registry_host="$(ansible_runner_registry_host_effective)"
  local image_tag=""
  image_tag="$(python3 "${repo_root}/tasks/scripts/ansible_runner_image.py")" || return 1
  printf '%s/%s/%s:%s' \
    "${registry_host}" \
    "${GITEA_SEED_TARGET_OWNER:-gitea-admin}" \
    "${ANSIBLE_RUNNER_IMAGE_NAME:-ansible-runner}" \
    "${image_tag}"
}
ansible_runner_registry_host_pull() {
  local registry_host="${ANSIBLE_RUNNER_REGISTRY_HOST:-registry.${CLUSTER_DOMAIN}}"
  printf '%s' "${registry_host}"
}
ansible_runner_registry_host_effective() {
  local registry_host=""
  registry_host="$(ansible_runner_registry_host_pull)"
  printf '%s' "${registry_host}"
}
ansible_runner_registry_host_push() {
  local registry_host=""
  registry_host="$(ansible_runner_registry_host_pull)"
  case "${registry_host}" in
    ""|*".svc"|*".svc."*|*".cluster.local"*|*":3000")
      printf '%s' "${registry_host}"
      return 0
      ;;
  esac

  if [[ -n "${GITEA_INTERNAL_SERVICE_HOST:-}" ]]; then
    printf '%s' "${GITEA_INTERNAL_SERVICE_HOST}"
    return 0
  fi

  if [[ -n "${GITEA_INTERNAL_SERVICE_NAME:-}" && -n "${KUBE_SERVICE_SUFFIX:-}" ]]; then
    printf '%s.gitea.%s:3000' "${GITEA_INTERNAL_SERVICE_NAME}" "${KUBE_SERVICE_SUFFIX}"
    return 0
  fi

  registry_host="$(gitea_service_cluster_ip)"
  if [[ -n "${registry_host}" ]]; then
    printf '%s:3000' "${registry_host}"
    return 0
  fi

  printf '%s' "${ANSIBLE_RUNNER_REGISTRY_HOST:-registry.${CLUSTER_DOMAIN}}"
}
registry_base_url_for_host() {
  local registry_host="${1:-}"
  case "${registry_host}" in
    *".svc"|*".svc."*|*".cluster.local"*|*":3000")
      printf 'http://%s' "${registry_host}"
      ;;
    *)
      printf 'https://%s' "${registry_host}"
      ;;
  esac
}
ansible_runner_registry_base_url() {
  local registry_host=""
  registry_host="$(ansible_runner_registry_host_effective)"
  registry_base_url_for_host "${registry_host}"
}
ansible_runner_image_push_effective() {
  local pull_image=""
  local push_host=""
  local remainder=""

  pull_image="$(ansible_runner_image_effective)"
  push_host="$(ansible_runner_registry_host_push)"
  remainder="${pull_image#*/}"
  printf '%s/%s' "${push_host}" "${remainder}"
}
# Gitea access and cluster-readiness helpers

argocd_gitea_repo_url() {
  local owner="${1:-${GITEA_SEED_TARGET_OWNER:-gitea-admin}}"
  local repo="${2:-${GITEA_SEED_TARGET_REPO:-cluster}}"
  printf '%s%s/%s.git' "${GITEA_INTERNAL_URL}" "${owner}" "${repo}"
}
repo_url_is_github() {
  python3 - <<'PY' "${1:-}"
import sys
from urllib.parse import urlparse

value = (sys.argv[1] if len(sys.argv) > 1 else "").strip()
host = ""
if value:
    try:
        host = (urlparse(value).hostname or "").strip().lower()
    except Exception:
        host = ""
raise SystemExit(0 if host in {"github.com", "www.github.com"} else 1)
PY
}
find_ready_gitea_pod() {
  local pod=""
  local selector=""
  for selector in \
    'app.kubernetes.io/instance=gitea,app.kubernetes.io/name=gitea' \
    'app=gitea'
  do
    pod="$("${kubectl_bin}" -n gitea get pod -l "${selector}" --field-selector=status.phase=Running \
      -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{range .status.conditions[?(@.type=="Ready")]}{.status}{"\n"}{end}{end}' 2>/dev/null \
      | awk '$2 == "True" {print $1; exit}' || true)"
    if [[ -n "${pod}" ]]; then
      printf '%s' "${pod}"
      return 0
    fi
  done
  return 1
}
mint_gitea_actions_runner_token() {
  local pod=""
  local output=""
  local token=""

  pod="$(find_ready_gitea_pod)" || {
    echo "Gitea has no Ready pod; cannot mint an Actions runner registration token" >&2
    return 1
  }
  output="$(
    "${kubectl_bin}" -n gitea exec "${pod}" -c gitea -- \
      gitea actions generate-runner-token 2>/dev/null
  )" || {
    echo "Gitea failed to mint an Actions runner registration token" >&2
    return 1
  }
  token="$(printf '%s\n' "${output}" | awk 'NF { value=$0 } END { print value }' | tr -d '\r\n')"
  # Registration tokens are opaque Gitea values. Validate only the transport
  # contract so future Gitea token-format changes do not break bootstrap.
  if (( ${#token} < 20 )) || [[ "${token}" =~ [[:space:]] ]]; then
    echo "Gitea returned a malformed Actions runner registration token" >&2
    return 1
  fi

  write_secret_file gitea_runner_token "${token}"
  printf '%s' "${token}"
}
start_gitea_local_portforward() {
  local pod=""
  local pf_port=""
  local pf_log=""
  local pf_pid=""
  local base_url=""
  local attempts=0

  pod="$(find_ready_gitea_pod)" || return 1
  pf_port="$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
  pf_log="$(mktemp /tmp/gitea-registry-portforward.XXXXXX.log)"
  "${kubectl_bin}" -n gitea port-forward "pod/${pod}" "${pf_port}:3000" >"${pf_log}" 2>&1 &
  pf_pid=$!
  base_url="http://127.0.0.1:${pf_port}"

  for attempts in $(seq 1 30); do
    if curl -fsS "${base_url}/api/v1/version" >/dev/null 2>&1; then
      printf '%s|%s|%s' "${pf_pid}" "${pf_log}" "${base_url}"
      return 0
    fi
    sleep 1
  done

  kill "${pf_pid}" >/dev/null 2>&1 || true
  wait "${pf_pid}" >/dev/null 2>&1 || true
  rm -f "${pf_log}" >/dev/null 2>&1 || true
  return 1
}
stop_local_portforward() {
  local pf_pid="${1:-}"
  local pf_log="${2:-}"
  if [[ -n "${pf_pid}" ]]; then
    kill "${pf_pid}" >/dev/null 2>&1 || true
    wait "${pf_pid}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${pf_log}" ]]; then
    rm -f "${pf_log}" >/dev/null 2>&1 || true
  fi
}
gitea_service_cluster_ip() {
  local ip=""
  ip="$("${kubectl_bin}" -n gitea get svc gitea-bootstrap-access -o jsonpath='{.spec.clusterIP}' 2>/dev/null || true)"
  ip="$(printf '%s' "${ip}" | tr -d '\r\n[:space:]')"
  if [[ -n "${ip}" && "${ip}" != "None" && "${ip}" != "<none>" ]]; then
    printf '%s' "${ip}"
    return 0
  fi

  ip="$("${kubectl_bin}" -n gitea get svc "${GITEA_INTERNAL_SERVICE_NAME}" -o jsonpath='{.spec.clusterIP}' 2>/dev/null || true)"
  ip="$(printf '%s' "${ip}" | tr -d '\r\n[:space:]')"
  if [[ -n "${ip}" && "${ip}" != "None" && "${ip}" != "<none>" ]]; then
    printf '%s' "${ip}"
    return 0
  fi

  ip="$("${kubectl_bin}" -n gitea get endpoints "${GITEA_INTERNAL_SERVICE_NAME}" -o jsonpath='{.subsets[0].addresses[0].ip}' 2>/dev/null || true)"
  ip="$(printf '%s' "${ip}" | tr -d '\r\n[:space:]')"
  if [[ -n "${ip}" && "${ip}" != "None" && "${ip}" != "<none>" ]]; then
    printf '%s' "${ip}"
    return 0
  fi

  ip="$("${kubectl_bin}" -n gitea get pod -l 'app.kubernetes.io/instance=gitea,app.kubernetes.io/name=gitea' \
    -o jsonpath='{range .items[*]}{.status.podIP}{"\n"}{end}' 2>/dev/null | head -n1)"
  ip="$(printf '%s' "${ip}" | tr -d '\r\n[:space:]')"
  if [[ -n "${ip}" && "${ip}" != "None" && "${ip}" != "<none>" ]]; then
    printf '%s' "${ip}"
  fi
}
wait_for_kube_api_ready() {
  local attempts="${1:-60}"
  local delay="${2:-5}"
  local i=""
  for i in $(seq 1 "${attempts}"); do
    if "${kubectl_bin}" get ns >/dev/null 2>&1; then
      return 0
    fi
    if (( i == attempts )); then
      return 1
    fi
    sleep "${delay}"
  done
  return 1
}
detect_gitea_internal_service_name() {
  python3 - <<'PY' "${kubectl_bin}"
import json, subprocess, sys
kubectl = sys.argv[1]
try:
    out = subprocess.check_output([kubectl, "-n", "gitea", "get", "svc", "-o", "json"], text=True)
    data = json.loads(out)
except Exception:
    print("")
    raise SystemExit(0)

def score(item):
    md = item.get("metadata") or {}
    spec = item.get("spec") or {}
    name = (md.get("name") or "").strip()
    ports = spec.get("ports") or []
    selector = spec.get("selector") or {}
    port_3000 = any(str(p.get("port", "")) == "3000" or str(p.get("targetPort", "")) == "3000" for p in ports)
    if not port_3000:
        return (-1, name)
    s = 0
    if selector.get("app.kubernetes.io/name") == "gitea":
        s += 5
    if selector.get("app.kubernetes.io/instance") == "gitea":
        s += 3
    if selector.get("app") == "gitea":
        s += 2
    if "http" in name:
        s += 2
    if "gitea" in name:
        s += 1
    return (s, name)

items = data.get("items") or []
candidates = [item for item in items if score(item)[0] >= 0]
if not candidates:
    print("")
else:
    candidates.sort(key=lambda item: score(item), reverse=True)
    print(((candidates[0].get("metadata") or {}).get("name") or "").strip())
PY
}
ansible_runner_pull_secret_name() {
  printf '%s' "${ANSIBLE_RUNNER_IMAGE_PULL_SECRET:-gitea-registry-creds}"
}
ansible_runner_image_parts() {
  python3 - <<'PY' "${1:-}"
import sys
image = (sys.argv[1] if len(sys.argv) > 1 else "").strip()
host, rest = image.split("/", 1)
repo, ref = rest.rsplit(":", 1)
print(host)
print(repo)
print(ref)
PY
}
gitea_registry_token_effective() {
  local token=""
  token="$(read_openbao_app_field gitea/registry token "${openbao_token:-}" || true)"
  if [[ -n "${token}" ]]; then
    write_secret_file gitea_registry_token "${token}"
    printf '%s' "${token}"
    return 0
  fi

  token="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/gitea_registry_token")"
  if [[ -n "${token}" ]]; then
    printf '%s' "${token}"
    return 0
  fi

  if [[ -n "${openbao_token:-}" ]]; then
    token="$(
      "${kubectl_bin}" -n "${OPENBAO_NAMESPACE}" exec -i "${OPENBAO_POD}" -- \
        env BAO_ADDR="http://127.0.0.1:8200" BAO_TOKEN="${openbao_token}" \
        bao kv get -field=gitea_registry_token secret/bootstrap/platform 2>/dev/null || true
    )"
    if [[ -n "${token}" ]]; then
      write_secret_file gitea_registry_token "${token}"
      printf '%s' "${token}"
      return 0
    fi
  fi

  token="$("${kubectl_bin}" -n gitea exec deploy/gitea -c gitea -- sh -lc '
    gitea admin user generate-access-token \
      --username "'"${gitea_repo_username_effective:-gitea-admin}"'" \
      --token-name "ansible-runner-registry" \
      --scopes "all" \
      --raw 2>/dev/null \
    || gitea admin user generate-access-token \
      --username "'"${gitea_repo_username_effective:-gitea-admin}"'" \
      --token-name "ansible-runner-registry-$(date +%s)" \
      --scopes "all" \
      --raw 2>/dev/null
  ' 2>/dev/null || true)"
  if [[ -n "${token}" ]]; then
    write_secret_file gitea_registry_token "${token}"
    printf '%s' "${token}"
    return 0
  fi

  # The same personal access token that works for Git over HTTP also works for
  # the Gitea container registry in this bootstrap model. Reuse it instead of
  # making registry auth depend on a second token mint path.
  token="$(gitea_git_token_effective || true)"
  if [[ -n "${token}" ]]; then
    write_secret_file gitea_registry_token "${token}"
    printf '%s' "${token}"
  fi
}
gitea_git_token_effective() {
  local token=""
  token="$(read_openbao_app_field argocd/repository password "${openbao_token:-}" || true)"
  if [[ -n "${token}" ]]; then
    write_secret_file gitea_git_token "${token}"
    printf '%s' "${token}"
    return 0
  fi

  token="$(read_secret_file "${BOOTSTRAP_SECRET_DIR}/gitea_git_token")"
  if [[ -n "${token}" ]]; then
    printf '%s' "${token}"
    return 0
  fi

  token="$("${kubectl_bin}" -n gitea exec deploy/gitea -c gitea -- sh -lc '
    gitea admin user generate-access-token \
      --username "'"${gitea_repo_username_effective:-gitea-admin}"'" \
      --token-name "argocd-bootstrap-git" \
      --scopes "all" \
      --raw 2>/dev/null \
    || gitea admin user generate-access-token \
      --username "'"${gitea_repo_username_effective:-gitea-admin}"'" \
      --token-name "argocd-bootstrap-git-$(date +%s)" \
      --scopes "all" \
      --raw 2>/dev/null
  ' 2>/dev/null || true)"
  if [[ -n "${token}" ]]; then
    write_secret_file gitea_git_token "${token}"
    printf '%s' "${token}"
  fi
}
container_registry_image_exists() {
  local runner_image="${1:-}"
  local registry_host=""
  local registry_base_url=""
  local repo_path=""
  local image_ref=""
  local registry_username=""
  local registry_token=""
  local bearer_token=""
  local status=""
  local pf_state=""
  local pf_pid=""
  local pf_log=""

  mapfile -t image_parts < <(ansible_runner_image_parts "${runner_image}")
  registry_host="${image_parts[0]}"
  repo_path="${image_parts[1]}"
  image_ref="${image_parts[2]}"
  registry_username="${ANSIBLE_RUNNER_REGISTRY_USERNAME:-${gitea_repo_username_effective:-gitea-admin}}"
  registry_token="$(gitea_registry_token_effective)"

  if [[ -z "${registry_token}" ]]; then
    return 1
  fi

  registry_base_url="$(registry_base_url_for_host "${registry_host}")"
  case "${registry_host}" in
    ${GITEA_INTERNAL_SERVICE_NAME}.gitea.svc|${GITEA_INTERNAL_SERVICE_NAME}.gitea.svc.*|*.cluster.local*|*".svc:"*)
      if pf_state="$(start_gitea_local_portforward 2>/dev/null)"; then
        IFS='|' read -r pf_pid pf_log registry_base_url <<<"${pf_state}"
      fi
      ;;
  esac

  bearer_token="$(
    curl -fsS -u "${registry_username}:${registry_token}" \
      "${registry_base_url}/v2/token?service=container_registry&scope=repository:${repo_path}:pull" \
      | python3 -c 'import sys, json; print(json.load(sys.stdin).get("token", ""))' 2>/dev/null || true
  )"
  if [[ -z "${bearer_token}" ]]; then
    stop_local_portforward "${pf_pid}" "${pf_log}"
    return 1
  fi

  status="$(
    curl -sS -o /dev/null -w '%{http_code}' \
      -H "Authorization: Bearer ${bearer_token}" \
      "${registry_base_url}/v2/${repo_path}/manifests/${image_ref}" || true
  )"
  stop_local_portforward "${pf_pid}" "${pf_log}"
  [[ "${status}" == "200" ]]
}
ansible_runner_image_exists() {
  container_registry_image_exists "$(ansible_runner_image_effective)"
}
# Ingress address helpers

extract_ingress_lb_settings() {
  local svc_namespace="$1"
  local svc_name="$2"
  local svc_json=""
  svc_json="$("${kubectl_bin}" -n "${svc_namespace}" get svc "${svc_name}" -o json 2>/dev/null || true)"
  python3 - <<'PY' "${svc_json}"
import json,sys
try:
    svc=json.loads(sys.argv[1] if len(sys.argv) > 1 else "{}")
except Exception:
    print("|")
    raise SystemExit(0)
spec=svc.get("spec",{}) or {}
meta=svc.get("metadata",{}) or {}
ann=meta.get("annotations",{}) or {}
status=svc.get("status",{}) or {}
lb=status.get("loadBalancer",{}) or {}
ing=lb.get("ingress",[]) or []
vip=(spec.get("loadBalancerIP") or "").strip()
if vip in ("0.0.0.0", "::"):
    vip=""
if not vip:
    vip=(ann.get("kube-vip.io/loadbalancerIPs") or ann.get("kube-vip.io/loadbalancerIP") or "").strip()
if vip in ("0.0.0.0", "::"):
    vip=""
status_ip=""
if ing:
    first=ing[0] or {}
    status_ip=(first.get("ip") or first.get("hostname") or "").strip()
print(f"{vip}|{status_ip}")
PY
}
wait_for_concrete_ingress_vip() {
  local svc_namespace="$1"
  local svc_name="$2"
  local timeout="${3:-180}"
  local delay="${4:-5}"
  local elapsed=0
  local pair="" vip="" status_vip=""

  while [[ "${elapsed}" -le "${timeout}" ]]; do
    pair="$(extract_ingress_lb_settings "${svc_namespace}" "${svc_name}")"
    vip="${pair%%|*}"
    status_vip="${pair#*|}"
    if [[ -n "${vip}" ]]; then
      printf '%s' "${vip}"
      return 0
    fi
    if [[ -n "${status_vip}" ]]; then
      printf '%s' "${status_vip}"
      return 0
    fi
    sleep "${delay}"
    elapsed=$((elapsed + delay))
  done

  return 1
}
extract_ingress_lb_class() {
  local svc_namespace="$1"
  local svc_name="$2"
  "${kubectl_bin}" -n "${svc_namespace}" get svc "${svc_name}" -o jsonpath='{.spec.loadBalancerClass}' 2>/dev/null \
    | tr -d '\r\n' || true
}
detect_fallback_node_ip() {
  local ip=""
  if command -v ip >/dev/null 2>&1; then
    ip="$(ip route get 1.1.1.1 2>/dev/null | awk '{for (i=1;i<=NF;i++) if ($i=="src") {print $(i+1); exit}}')"
  fi
  if [[ -z "${ip}" ]] && command -v hostname >/dev/null 2>&1; then
    ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
  fi
  if [[ -z "${ip}" ]] && command -v ipconfig >/dev/null 2>&1; then
    ip="$(ipconfig getifaddr en0 2>/dev/null || true)"
    if [[ -z "${ip}" ]]; then
      ip="$(ipconfig getifaddr en1 2>/dev/null || true)"
    fi
  fi
  printf '%s' "${ip}"
}
# GitOps repository and Application helpers

reconcile_gitea_repo_default_branch() {
  local base_url="${1:-}"
  local admin_token="${2:-}"
  local owner="${3:-}"
  local repo="${4:-}"
  local desired_branch="${5:-}"
  local payload=""
  local response=""
  local actual_branch=""

  if [[ -z "${base_url}" || -z "${admin_token}" || -z "${owner}" || -z "${repo}" || \
        -z "${desired_branch}" || "${desired_branch}" == "HEAD" ]]; then
    echo "[gitea-repository] cannot reconcile an unresolved default branch" >&2
    return 1
  fi

  # A mirror push transfers refs but not Gitea's repository metadata. Reassert
  # the configured recovery branch so a previously selected development branch
  # cannot remain the web UI, clone, and Actions default after reinstall.
  payload="$(python3 -c 'import json,sys; print(json.dumps({"default_branch": sys.argv[1]}))' "${desired_branch}")"
  response="$(
    curl -fsS \
      -H "Authorization: token ${admin_token}" \
      -H "Content-Type: application/json" \
      -X PATCH \
      "${base_url}/api/v1/repos/${owner}/${repo}" \
      -d "${payload}"
  )" || {
    echo "[gitea-repository] failed to select ${owner}/${repo} default branch ${desired_branch}" >&2
    return 1
  }
  actual_branch="$(
    python3 -c 'import json,sys; print((json.load(sys.stdin).get("default_branch") or "").strip())' \
      <<<"${response}" 2>/dev/null || true
  )"
  if [[ "${actual_branch}" != "${desired_branch}" ]]; then
    echo "[gitea-repository] default branch verification failed for ${owner}/${repo}: expected=${desired_branch} actual=${actual_branch:-missing}" >&2
    return 1
  fi
  echo "[gitea-repository] verified ${owner}/${repo} default branch ${actual_branch}"
}

gitea_repo_has_readable_refs() {
  local repo_url="${1:-}"
  local repo_username="${2:-}"
  local repo_token="${3:-}"
  local askpass=""
  local refs_output=""

  if [[ -z "${repo_url}" || -z "${repo_username}" || -z "${repo_token}" ]]; then
    return 1
  fi

  askpass="$(mktemp /tmp/gitea-git-refs-askpass.XXXXXX)"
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

  [[ -n "${refs_output}" ]]
}
gitea_repo_has_readable_refs_via_local_portforward() {
  local repo_url="${1:-}"
  local repo_username="${2:-}"
  local repo_token="${3:-}"
  local pod=""
  local pf_port=""
  local pf_log=""
  local pf_pid=""
  local repo_path=""
  local local_repo_url=""

  if [[ -z "${repo_url}" || -z "${repo_username}" || -z "${repo_token}" ]]; then
    return 1
  fi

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
    return 1
  fi

  repo_path="$(printf '%s' "${repo_url}" | sed -E 's#^https?://[^/]+/?##')"
  if [[ -z "${repo_path}" ]]; then
    return 1
  fi

  pf_port="$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
  pf_log="$(mktemp /tmp/gitea-verify-portforward.XXXXXX.log)"
  "${kubectl_bin}" -n gitea port-forward "pod/${pod}" "${pf_port}:3000" >"${pf_log}" 2>&1 &
  pf_pid=$!
  sleep 2
  local_repo_url="http://127.0.0.1:${pf_port}/${repo_path}"

  if gitea_repo_has_readable_refs "${local_repo_url}" "${repo_username}" "${repo_token}"; then
    kill "${pf_pid}" >/dev/null 2>&1 || true
    wait "${pf_pid}" >/dev/null 2>&1 || true
    rm -f "${pf_log}" >/dev/null 2>&1 || true
    return 0
  fi

  kill "${pf_pid}" >/dev/null 2>&1 || true
  wait "${pf_pid}" >/dev/null 2>&1 || true
  rm -f "${pf_log}" >/dev/null 2>&1 || true
  return 1
}
apply_bootstrap_gitea_application() {
  "${kubectl_bin}" create namespace gitea --dry-run=client -o yaml | "${kubectl_bin}" apply -f - >/dev/null
  cat <<EOF | "${kubectl_bin}" -n argocd apply -f -
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: gitea
  namespace: argocd
spec:
  project: default
  source:
    repoURL: ${GITEA_CHART_REPO}
    chart: gitea
    targetRevision: "12.7.0"
    helm:
      values: |
        podSecurityContext:
          fsGroup: 1000
          fsGroupChangePolicy: OnRootMismatch

        strategy:
          type: Recreate

        persistence:
          enabled: true
          accessModes:
            - ReadWriteOnce
          size: 10Gi
          storageClass: longhorn
          annotations:
            helm.sh/resource-policy: keep

        postgresql-ha:
          enabled: false

        postgresql:
          enabled: true
          persistence:
            enabled: true
            size: 10Gi
            storageClass: longhorn
            annotations:
              helm.sh/resource-policy: keep

        ingress:
          enabled: false

        gitea:
          config:
            cache:
              ADAPTER: memory
            session:
              PROVIDER: memory
            queue:
              TYPE: level
            server:
              DOMAIN: $(python3 - "${GITEA_CANONICAL_URL}" <<'PY'
import sys
from urllib.parse import urlparse
url = (sys.argv[1] if len(sys.argv) > 1 else "").strip()
host = urlparse(url).hostname if url else ""
print(host or "gitea.local")
PY
)
              ROOT_URL: ${GITEA_CANONICAL_URL}
          admin:
            existingSecret: gitea-admin-secret
            passwordMode: initialOnlyRequireReset

        valkey-cluster:
          enabled: false

        valkey:
          enabled: false
  destination:
    server: https://kubernetes.default.svc
    namespace: gitea
  ignoreDifferences:
    - group: ""
      kind: PersistentVolumeClaim
      name: gitea-shared-storage
      namespace: gitea
      jsonPointers:
        - /spec/volumeName
  syncPolicy:
    automated:
      prune: true
      selfHeal: true
    syncOptions:
      - CreateNamespace=true
      - RespectIgnoreDifferences=true
EOF
}
wait_for_gitea_application() {
  local retries="${1:-60}"
  local delay="${2:-5}"
  local attempt=1

  while (( attempt <= retries )); do
    if "${kubectl_bin}" -n argocd get application gitea >/dev/null 2>&1 && \
       "${kubectl_bin}" -n gitea get deployment gitea >/dev/null 2>&1; then
      return 0
    fi
    sleep "${delay}"
    attempt=$((attempt + 1))
  done

  return 1
}

# Install the recovery-mirror hook without persisting its credential on Gitea's
# repository PVC. The hook reads the ESO delivery Secret on every push, so a
# refresh takes effect without rewriting application state or restarting Gitea.
configure_gitea_push_mirror_from_openbao() {
  local phase_label="${1:?phase label}"
  local target_owner="${2:?owner}"
  local target_repo="${3:?repo}"
  local mirror_repo_url="${4:-}"
  local mirror_username="${5:-}"
  local mirror_token="${6:-}"
  local openbao_repo_url=""
  local openbao_username=""
  local openbao_token_value=""
  local expected_token_sha256=""
  local pod=""

  # On a rerun, OpenBao is authoritative. Local bootstrap inputs may be stale
  # after an operator rotates the provider-issued GitHub credential.
  if [[ -n "${openbao_token:-}" ]]; then
    openbao_token_value="$(read_openbao_app_field gitea/push-mirror token "${openbao_token}" || true)"
    if [[ -n "${openbao_token_value}" ]]; then
      openbao_repo_url="$(read_openbao_app_field gitea/push-mirror remote_url "${openbao_token}" || true)"
      openbao_username="$(read_openbao_app_field gitea/push-mirror username "${openbao_token}" || true)"
      mirror_token="${openbao_token_value}"
      mirror_repo_url="${openbao_repo_url:-${mirror_repo_url}}"
      mirror_username="${openbao_username:-${mirror_username}}"
    fi
  fi

  if [[ -z "${mirror_repo_url}" || -z "${mirror_username}" || -z "${mirror_token}" ]]; then
    echo "[${phase_label}] Gitea push mirror is not fully configured; skipping" >&2
    return 0
  fi
  if ! repo_url_is_github "${mirror_repo_url}"; then
    echo "[${phase_label}] Gitea push mirror target is not a GitHub repo; skipping auto mirror setup" >&2
    return 0
  fi
  if ! github_token_looks_like_pat "${mirror_token}"; then
    echo "[${phase_label}] Gitea push mirror requires a stable GitHub PAT-style token; skipping auto mirror setup" >&2
    return 0
  fi

  # Seed only when the app path is absent. Once present, the reads above ensure
  # a stale node-local value can never replace OpenBao during a rerun.
  if [[ -z "${openbao_token_value}" && -n "${openbao_token:-}" ]]; then
    seed_openbao_app_fields gitea/push-mirror "${openbao_token}" \
      "remote_url=${mirror_repo_url}" \
      "username=${mirror_username}" \
      "token=${mirror_token}"
  fi

  # This remains an ESO adapter because Gitea's hook uses a projected native
  # Secret. A clean install reaches this helper before ESO exists in Phase 50;
  # seed OpenBao there, then let Phase 60 retry after its foundation gate.
  if ! "${kubectl_bin}" get crd externalsecrets.external-secrets.io >/dev/null 2>&1 || \
     [[ "$("${kubectl_bin}" -n external-secrets get deployment external-secrets \
       -o jsonpath='{range .status.conditions[?(@.type=="Available")]}{.status}{end}' 2>/dev/null || true)" != "True" ]]; then
    echo "[${phase_label}] External Secrets is not installed yet; deferring Gitea push-mirror hook delivery"
    return 0
  fi
  if [[ ! -f "${repo_root}/pods/gitea/gitea-secret-sync/push-mirror-external-secret.yaml" ]]; then
    echo "[${phase_label}] Gitea push-mirror ExternalSecret declaration is missing" >&2
    return 1
  fi
  "${kubectl_bin}" apply -f \
    "${repo_root}/pods/gitea/gitea-secret-sync/push-mirror-external-secret.yaml"
  bootstrap_wait_for_external_secret_delivery \
    "${kubectl_bin}" gitea gitea-push-mirror gitea-push-mirror gitea-push-mirror

  pod="$(find_ready_gitea_pod)" || {
    echo "[${phase_label}] no ready Gitea pod found for push mirror setup" >&2
    return 1
  }
  expected_token_sha256="$(printf '%s' "${mirror_token}" | sha256sum | awk '{print $1}')"

  if ! "${kubectl_bin}" -n gitea exec -i "${pod}" -c gitea -- env \
    TARGET_OWNER="${target_owner}" \
    TARGET_REPO="${target_repo}" \
    EXPECTED_REPO_URL="${mirror_repo_url}" \
    EXPECTED_USERNAME="${mirror_username}" \
    EXPECTED_TOKEN_SHA256="${expected_token_sha256}" \
    sh -s -- <<'EOF'
set -eu

target_owner="${TARGET_OWNER:?}"
target_repo="${TARGET_REPO:?}"
credential_dir="/var/run/adaetum/push-mirror"

# The Secret may have been created after this pod started. Kubelet refreshes
# projected Secret volumes asynchronously, so wait for the exact reviewed
# credential without passing the credential itself through pod exec.
credential_ready=false
for _ in $(seq 1 90); do
  if [ -r "${credential_dir}/remote_url" ] \
    && [ -r "${credential_dir}/username" ] \
    && [ -r "${credential_dir}/token" ] \
    && [ "$(cat "${credential_dir}/remote_url")" = "${EXPECTED_REPO_URL}" ] \
    && [ "$(cat "${credential_dir}/username")" = "${EXPECTED_USERNAME}" ] \
    && [ "$(sha256sum "${credential_dir}/token" | awk '{print $1}')" = "${EXPECTED_TOKEN_SHA256}" ]; then
    credential_ready=true
    break
  fi
  sleep 2
done
if [ "${credential_ready}" != true ]; then
  echo "OpenBao delivery did not reach Gitea's projected push-mirror volume" >&2
  exit 1
fi

repo_path=""
for candidate in \
  "/data/git/repositories/${target_owner}/${target_repo}.git" \
  "/data/git/gitea-repositories/${target_owner}/${target_repo}.git"
do
  if [ -d "${candidate}" ]; then
    repo_path="${candidate}"
    break
  fi
done
if [ -z "${repo_path}" ]; then
  repo_path="$(find /data/git -type d -path "*/${target_owner}/${target_repo}.git" 2>/dev/null | head -n 1 || true)"
fi
if [ -z "${repo_path}" ] || [ ! -d "${repo_path}" ]; then
  echo "missing Gitea repository path for ${target_owner}/${target_repo}" >&2
  exit 1
fi

hooks_dir="${repo_path}/hooks"
mkdir -p "${hooks_dir}"

# Remove credentials written by the legacy hook implementation. They are no
# longer an authority or recovery copy once the projected Secret is available.
rm -f \
  "${hooks_dir}/.github-mirror.username" \
  "${hooks_dir}/.github-mirror.password" \
  "${hooks_dir}/.github-mirror.url"

cat >"${hooks_dir}/.github-mirror-askpass.sh" <<'EOF_ASKPASS'
#!/bin/sh
credential_dir=/var/run/adaetum/push-mirror
case "$1" in
  *sername*) cat "${credential_dir}/username" ;;
  *) cat "${credential_dir}/token" ;;
esac
EOF_ASKPASS
chmod 0700 "${hooks_dir}/.github-mirror-askpass.sh"

cat >"${hooks_dir}/post-receive" <<'EOF_HOOK'
#!/bin/sh
set -eu
(
  hooks_dir="$(dirname "$0")"
  repo_dir="$(dirname "${hooks_dir}")"
  credential_dir=/var/run/adaetum/push-mirror
  export GIT_TERMINAL_PROMPT=0
  export GIT_ASKPASS="${hooks_dir}/.github-mirror-askpass.sh"
  git -C "${repo_dir}" push --mirror "$(cat "${credential_dir}/remote_url")" \
    >>"${hooks_dir}/github-mirror.log" 2>&1 || true
) &
EOF_HOOK
chmod 0700 "${hooks_dir}/post-receive"

export GIT_TERMINAL_PROMPT=0
export GIT_ASKPASS="${hooks_dir}/.github-mirror-askpass.sh"
if ! git -C "${repo_path}" push --mirror "$(cat "${credential_dir}/remote_url")" \
  >>"${hooks_dir}/github-mirror.log" 2>&1; then
  echo "initial recovery-mirror push failed" >&2
  tail -n 20 "${hooks_dir}/github-mirror.log" >&2 || true
  exit 1
fi
EOF
  then
    echo "[${phase_label}] failed to configure Gitea push mirror" >&2
    return 1
  fi

  echo "[${phase_label}] configured OpenBao-backed Gitea push mirror"
}
# Domain and host normalization helpers

resolve_host_ips() {
  local host="${1:?host}"

  if command -v getent >/dev/null 2>&1; then
    getent ahostsv4 "${host}" 2>/dev/null | awk 'NF {print $1}' | sort -u
    return 0
  fi

  if command -v host >/dev/null 2>&1; then
    host "${host}" 2>/dev/null | awk '/has address/ {print $NF}' | sort -u
    return 0
  fi

  fail_local_requirement "no DNS lookup tool available (need getent or host) to validate .local domain access"
}
derive_local_domain() {
  local domain="${1:-}"
  python3 - <<'PY' "${domain}"
import sys
d=(sys.argv[1] if len(sys.argv) > 1 else "").strip().lower().strip(".")
if not d:
    print("local")
    raise SystemExit(0)
parts=[p for p in d.split(".") if p]
if len(parts) <= 1:
    print(f"{parts[0]}.local" if parts else "local")
else:
    print(".".join(parts[:-1] + ["local"]))
PY
}
normalize_gitea_repo_url() {
  local repo_url="${1:-}"
  python3 - <<'PY' "${repo_url}" "${GITEA_INTERNAL_URL}" "${GITEA_INTERNAL_SERVICE_NAME}"
import sys
from urllib.parse import urlparse

repo_url = (sys.argv[1] if len(sys.argv) > 1 else "").strip()
internal_base = (sys.argv[2] if len(sys.argv) > 2 else "").strip()
service_name = (sys.argv[3] if len(sys.argv) > 3 else "").strip().lower()
if not repo_url or not internal_base:
    print(repo_url, end="")
    raise SystemExit(0)

parsed = urlparse(repo_url)
host = (parsed.hostname or "").strip().lower()
path = (parsed.path or "").lstrip("/")

known_gitea_hosts = (
    host.startswith("gitea.")
    or host == f"{service_name}.gitea.svc"
    or host.startswith(f"{service_name}.gitea.svc.")
    or host == "127.0.0.1"
    or all(part.isdigit() for part in host.split(".") if part) and host.count(".") == 3
)

if known_gitea_hosts and path.endswith(".git"):
    print(internal_base.rstrip("/") + "/" + path, end="")
else:
    print(repo_url, end="")
PY
}
# Ingress controller discovery helpers

find_routing_frontdoor_service() {
  if "${kubectl_bin}" -n kube-system get svc rke2-ingress-nginx-controller >/dev/null 2>&1; then
    printf 'kube-system/rke2-ingress-nginx-controller'
    return 0
  fi
  if "${kubectl_bin}" -n ingress-nginx get svc ingress-nginx-controller >/dev/null 2>&1; then
    printf 'ingress-nginx/ingress-nginx-controller'
    return 0
  fi
  local ns="" service_name=""
  for ns in kube-system ingress-nginx; do
    service_name="$(
      "${kubectl_bin}" -n "${ns}" get svc \
        -l 'app.kubernetes.io/name=ingress-nginx,app.kubernetes.io/component=controller' \
        -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' 2>/dev/null \
        | head -n1 | tr -d '\r\n'
    )"
    if [[ -n "${service_name}" ]]; then
      printf '%s/%s' "${ns}" "${service_name}"
      return 0
    fi
  done
  return 1
}
detect_ingress_controller_workload() {
  local kind="" ns="" name="" line=""
  for kind in ds deploy; do
    line="$(
      "${kubectl_bin}" get "${kind}" -A \
        -l 'app.kubernetes.io/name=ingress-nginx,app.kubernetes.io/component=controller' \
        -o jsonpath='{range .items[*]}{.metadata.namespace}{"|"}{.metadata.name}{"\n"}{end}' 2>/dev/null \
        | head -n1 | tr -d '\r'
    )"
    if [[ -n "${line}" ]]; then
      ns="${line%%|*}"
      name="${line##*|}"
      printf '%s|%s|%s' "${kind}" "${ns}" "${name}"
      return 0
    fi
  done
  return 1
}
detect_ingress_controller_pod() {
  local line=""
  line="$(
    "${kubectl_bin}" get pods -A \
      -l 'app.kubernetes.io/name=ingress-nginx,app.kubernetes.io/component=controller' \
      -o jsonpath='{range .items[*]}{.metadata.namespace}{"|"}{.metadata.name}{"\n"}{end}' 2>/dev/null \
      | head -n1 | tr -d '\r'
  )"
  if [[ -n "${line}" ]]; then
    printf '%s' "${line}"
    return 0
  fi

  line="$(
    "${kubectl_bin}" get pods -A \
      -o jsonpath='{range .items[*]}{.metadata.namespace}{"|"}{.metadata.name}{"\n"}{end}' 2>/dev/null \
      | grep -E '^(kube-system|ingress-nginx)\|(rke2-)?ingress-nginx-controller([-].+)?$' \
      | head -n1 | tr -d '\r'
  )"
  if [[ -n "${line}" ]]; then
    printf '%s' "${line}"
    return 0
  fi

  return 1
}
extract_ingress_controller_selector_yaml() {
  local workload_kind="$1"
  local workload_ns="$2"
  local workload_name="$3"
  "${kubectl_bin}" -n "${workload_ns}" get "${workload_kind}" "${workload_name}" \
    -o jsonpath='{range $k,$v := .spec.selector.matchLabels}{"    "}{$k}{": "}{$v}{"\n"}{end}' 2>/dev/null \
    | tr -d '\r'
}
extract_ingress_controller_selector_yaml_from_pod() {
  local pod_ns="$1"
  local pod_name="$2"
  local key="" value="" selector_yaml=""
  for key in app.kubernetes.io/name app.kubernetes.io/component app.kubernetes.io/instance app.kubernetes.io/part-of; do
    value="$(
      "${kubectl_bin}" -n "${pod_ns}" get pod "${pod_name}" \
        -o jsonpath="{.metadata.labels['${key//./\\.}']}" 2>/dev/null \
        | tr -d '\r'
    )"
    if [[ -n "${value}" ]]; then
      selector_yaml="${selector_yaml}    ${key}: ${value}"$'\n'
    fi
  done
  printf '%s' "${selector_yaml}"
}

# A rollout timeout is not itself a failure signal: provisioning a first PVC,
# pulling an image, or initializing a database can take very different amounts
# of time on supported hardware. Keep watching while Kubernetes reports normal
# progress, but stop immediately and preserve evidence once the Deployment
# controller declares the rollout terminal.
bootstrap_capture_deployment_rollout_diagnostics() {
  local kubectl_path="${1:?kubectl path}"
  local namespace="${2:?namespace}"
  local deployment="${3:?deployment}"
  local component="${4:-${deployment}}"
  local pod_selector="${5:-}"
  local evidence_path=""
  local pod_name=""

  evidence_path="$(bootstrap_diag_capture_evidence_path "${component}" "rollout")"
  {
    echo "[rollout] diagnostics for ${namespace}/deploy/${deployment} ($(date -u +%Y-%m-%dT%H:%M:%SZ))"
    echo "[rollout] deployment condition and replica status:"
    "${kubectl_path}" -n "${namespace}" get deployment "${deployment}" -o wide || true
    "${kubectl_path}" -n "${namespace}" describe deployment "${deployment}" || true
    echo "[rollout] relevant pods:"
    if [[ -n "${pod_selector}" ]]; then
      "${kubectl_path}" -n "${namespace}" get pods --selector="${pod_selector}" -o wide || true
    else
      "${kubectl_path}" -n "${namespace}" get pods -o wide || true
    fi
    echo "[rollout] persistent-volume claims:"
    "${kubectl_path}" -n "${namespace}" get pvc -o wide || true
    # Structural Kubernetes API consumers still receive OpenBao values through
    # External Secrets. Preserve that adapter's state alongside CSI evidence so
    # recovery logs identify the actual broken delivery path.
    echo "[rollout] External Secrets delivery state:"
    "${kubectl_path}" -n "${namespace}" get externalsecret -o wide || true
    "${kubectl_path}" -n "${namespace}" describe externalsecret || true
    echo "[rollout] OpenBao ClusterSecretStore state:"
    "${kubectl_path}" get clustersecretstore openbao -o wide || true
    "${kubectl_path}" describe clustersecretstore openbao || true
    echo "[rollout] External Secrets controller logs:"
    "${kubectl_path}" -n external-secrets logs deploy/external-secrets --all-containers --tail=200 || true
    echo "[rollout] recent namespace events:"
    "${kubectl_path}" -n "${namespace}" get events --sort-by=.lastTimestamp | tail -n 100 || true
    while IFS= read -r pod_name; do
      [[ -n "${pod_name}" ]] || continue
      echo "[rollout] describe pod/${pod_name}:"
      "${kubectl_path}" -n "${namespace}" describe pod "${pod_name}" || true
      echo "[rollout] current logs for pod/${pod_name}:"
      "${kubectl_path}" -n "${namespace}" logs "${pod_name}" --all-containers --tail=200 || true
      echo "[rollout] previous logs for pod/${pod_name}:"
      "${kubectl_path}" -n "${namespace}" logs "${pod_name}" --all-containers --previous --tail=200 || true
    done < <(
      if [[ -n "${pod_selector}" ]]; then
        "${kubectl_path}" -n "${namespace}" get pods --selector="${pod_selector}" -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' 2>/dev/null
      else
        "${kubectl_path}" -n "${namespace}" get pods -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' 2>/dev/null
      fi
    )
  } | tee "${evidence_path}" || true

  bootstrap_diag_record_file_event \
    "${component}" "${deployment}-rollout" "captured deployment, pod, PVC, External Secrets, event, and container-log diagnostics" \
    "${evidence_path}" "error" "rollout"
}

# Preserve the controller and GitOps state together. An ExternalSecret without
# conditions usually means its controller never observed it, so describing only
# the custom resource omits the evidence needed to distinguish a failed chart
# rollout from an OpenBao authentication or data error.
bootstrap_capture_external_secret_diagnostics() {
  local kubectl_path="${1:?kubectl path}"
  local namespace="${2:?namespace}"
  local external_secret="${3:?ExternalSecret name}"
  local component="${4:-${external_secret}}"
  local failure_kind="${5:-secret-sync}"
  local evidence_path=""

  evidence_path="$(bootstrap_diag_capture_evidence_path "${component}" "external-secret")"
  {
    echo "[secret-sync] diagnostics for ${namespace}/externalsecret/${external_secret} ($(date -u +%Y-%m-%dT%H:%M:%SZ))"
    echo "[secret-sync] Argo CD application state:"
    "${kubectl_path}" -n argocd get application external-secrets openbao-secret-sync -o wide || true
    "${kubectl_path}" -n argocd describe application external-secrets || true
    "${kubectl_path}" -n argocd describe application openbao-secret-sync || true
    echo "[secret-sync] External Secrets controller state:"
    "${kubectl_path}" -n external-secrets get deployments,pods -o wide || true
    "${kubectl_path}" -n external-secrets describe deployment external-secrets || true
    "${kubectl_path}" -n external-secrets get events --sort-by=.lastTimestamp | tail -n 100 || true
    "${kubectl_path}" -n external-secrets logs deployment/external-secrets --all-containers --tail=200 || true
    "${kubectl_path}" -n external-secrets logs deployment/external-secrets --all-containers --previous --tail=200 || true
    echo "[secret-sync] OpenBao store and requested delivery state:"
    "${kubectl_path}" get clustersecretstore openbao -o wide || true
    "${kubectl_path}" describe clustersecretstore openbao || true
    "${kubectl_path}" -n "${namespace}" get externalsecret "${external_secret}" -o wide || true
    "${kubectl_path}" -n "${namespace}" describe externalsecret "${external_secret}" || true
    "${kubectl_path}" -n "${namespace}" get events --sort-by=.lastTimestamp | tail -n 100 || true
  } | tee "${evidence_path}" || true
  bootstrap_diag_record_file_event \
    "${component}" "${external_secret}-sync" "captured Argo CD, External Secrets controller, OpenBao store, and delivery diagnostics" \
    "${evidence_path}" "error" "${failure_kind}"
}

# GitOps can create a workload before ESO has delivered its OpenBao-backed
# Kubernetes Secret. Gate dependent work on ESO's Ready condition instead of
# spending later phases on a pod that Kubernetes already knows cannot start.
# BOOTSTRAP_EXTERNAL_SECRET_TIMEOUT_SECONDS is deliberately generous for first
# pulls, but bounded so an absent or wedged controller cannot hold first boot
# forever. A pre-existing Kubernetes Secret is never sufficient on its own:
# OpenBao via ESO is the sole production authority for workload credentials.
bootstrap_wait_for_external_secret_delivery() {
  local kubectl_path="${1:?kubectl path}"
  local namespace="${2:?namespace}"
  local external_secret="${3:?ExternalSecret name}"
  local target_secret="${4:?target Secret name}"
  local component="${5:-${external_secret}}"
  local initial_error_grace_seconds="${6:-0}"
  local ready_status=""
  local ready_reason=""
  local ready_message=""
  local target_exists="false"
  local timeout_seconds="${BOOTSTRAP_EXTERNAL_SECRET_TIMEOUT_SECONDS:-600}"
  local poll_seconds="${BOOTSTRAP_EXTERNAL_SECRET_POLL_SECONDS:-15}"
  local started_seconds="${SECONDS}"
  local elapsed_seconds=0
  local controller_available=""
  local controller_progress=""

  if ! [[ "${timeout_seconds}" =~ ^[1-9][0-9]*$ ]]; then
    echo "[secret-sync] invalid BOOTSTRAP_EXTERNAL_SECRET_TIMEOUT_SECONDS=${timeout_seconds}; using 600" >&2
    timeout_seconds=600
  fi
  if ! [[ "${poll_seconds}" =~ ^[1-9][0-9]*$ ]]; then
    echo "[secret-sync] invalid BOOTSTRAP_EXTERNAL_SECRET_POLL_SECONDS=${poll_seconds}; using 15" >&2
    poll_seconds=15
  fi
  if ! [[ "${initial_error_grace_seconds}" =~ ^[0-9]+$ ]]; then
    echo "[secret-sync] invalid initial error grace ${initial_error_grace_seconds}; using 0" >&2
    initial_error_grace_seconds=0
  fi

  echo "[secret-sync] watching ${namespace}/externalsecret/${external_secret} -> secret/${target_secret}"
  if ! "${kubectl_path}" -n "${namespace}" get externalsecret "${external_secret}" >/dev/null 2>&1; then
    echo "[secret-sync] ${namespace}/externalsecret/${external_secret}: expected delivery declaration is absent" >&2
    bootstrap_capture_external_secret_diagnostics \
      "${kubectl_path}" "${namespace}" "${external_secret}" "${component}" "secret-declaration-missing"
    return 1
  fi
  while true; do
    elapsed_seconds=$((SECONDS - started_seconds))
    if "${kubectl_path}" -n "${namespace}" get secret "${target_secret}" >/dev/null 2>&1; then
      target_exists="true"
    fi

    ready_status="$("${kubectl_path}" -n "${namespace}" get externalsecret "${external_secret}" -o jsonpath='{range .status.conditions[?(@.type=="Ready")]}{.status}{"\t"}{.reason}{"\t"}{.message}{end}' 2>/dev/null || true)"
    if [[ "${ready_status}" == False$'\t'* ]]; then
      ready_reason="${ready_status#*$'\t'}"
      ready_reason="${ready_reason%%$'\t'*}"
      ready_message="${ready_status##*$'\t'}"
      if (( elapsed_seconds < initial_error_grace_seconds )); then
        echo "[secret-sync] ${namespace}/externalsecret/${external_secret}: prior ${ready_reason} may predate source seeding; waiting through ${initial_error_grace_seconds}s grace" >&2
      else
        echo "[secret-sync] ${namespace}/externalsecret/${external_secret}: terminal ${ready_reason}: ${ready_message}" >&2
        bootstrap_capture_external_secret_diagnostics \
          "${kubectl_path}" "${namespace}" "${external_secret}" "${component}" "secret-sync"
        return 1
      fi
    fi

    if [[ "${target_exists}" == "true" ]]; then
      if [[ "${ready_status}" == True$'\t'* ]]; then
        echo "[secret-sync] ${namespace}/secret/${target_secret}: ready and ESO-backed"
        return 0
      fi
    fi

    controller_available="$(
      "${kubectl_path}" -n external-secrets get deployment external-secrets \
        -o jsonpath='{range .status.conditions[?(@.type=="Available")]}{.status}{end}' 2>/dev/null || true
    )"
    controller_progress="$(
      "${kubectl_path}" -n external-secrets get deployment external-secrets \
        -o jsonpath='{range .status.conditions[?(@.type=="Progressing")]}{.status}{"\t"}{.reason}{end}' 2>/dev/null || true
    )"
    if [[ "${controller_progress}" == False$'\t'ProgressDeadlineExceeded ]]; then
      echo "[secret-sync] external-secrets/deployment/external-secrets: terminal ProgressDeadlineExceeded" >&2
      bootstrap_capture_external_secret_diagnostics \
        "${kubectl_path}" "${namespace}" "${external_secret}" "${component}" "controller-rollout"
      return 1
    fi

    if (( elapsed_seconds >= timeout_seconds )); then
      echo "[secret-sync] ${namespace}/externalsecret/${external_secret}: timed out after ${elapsed_seconds}s (controller Available=${controller_available:-unknown})" >&2
      bootstrap_capture_external_secret_diagnostics \
        "${kubectl_path}" "${namespace}" "${external_secret}" "${component}" "secret-sync-timeout"
      return 1
    fi
    if (( elapsed_seconds == 0 || elapsed_seconds % 60 < poll_seconds )); then
      echo "[secret-sync] ${namespace}/externalsecret/${external_secret}: reconciling for ${elapsed_seconds}s (controller Available=${controller_available:-unknown})"
    fi
    sleep "${poll_seconds}"
  done
}

bootstrap_request_external_secret_refresh() {
  local kubectl_path="${1:?kubectl path}"
  local namespace="${2:?namespace}"
  local external_secret="${3:?ExternalSecret name}"

  # OpenBao writes do not emit a Kubernetes event. Bump the documented ESO
  # force-sync annotation so a newly seeded source is reconciled immediately.
  "${kubectl_path}" -n "${namespace}" annotate externalsecret "${external_secret}" \
    "force-sync=$(date +%s)-${RANDOM}" --overwrite >/dev/null
}

bootstrap_apply_registry_secret_with_push_alias() {
  local kubectl_path="${1:?kubectl path}"
  local namespace="${2:?namespace}"
  local secret_name="${3:?secret name}"
  local registry_host="${4:?registry host}"
  local push_host="${5:?push host}"
  local username="${6:?registry username}"
  local password="${7:?registry password}"

  # kubectl creates the canonical pull credential. Copy that exact auth entry
  # to Kaniko's in-cluster push hostname without handling the token in another
  # command-line argument or creating a second Secret authority.
  "${kubectl_path}" -n "${namespace}" create secret docker-registry "${secret_name}" \
    --docker-server="${registry_host}" --docker-username="${username}" \
    --docker-password="${password}" --dry-run=client -o json \
    | python3 -c '
import base64
import json
import sys

document = json.load(sys.stdin)
config = json.loads(base64.b64decode(document["data"][".dockerconfigjson"]))
registry_host, push_host = sys.argv[1:3]
if push_host != registry_host:
    config["auths"][push_host] = dict(config["auths"][registry_host])
document["data"][".dockerconfigjson"] = base64.b64encode(
    json.dumps(config, separators=(",", ":")).encode()
).decode()
json.dump(document, sys.stdout)
' "${registry_host}" "${push_host}" \
    | "${kubectl_path}" -n "${namespace}" apply -f - >/dev/null
}

# The ApplicationSet creates independent Applications. Their sync-wave
# annotations do not serialize those Applications, so bootstrap explicitly
# proves the secret-delivery foundation before a workload may adopt CSI-backed
# pod specs. Keep this check shared by the handoff and the final realization
# gate so a regression fails with the dependency evidence, not as an unrelated
# workload outage.
bootstrap_capture_secret_delivery_foundation_diagnostics() {
  local kubectl_path="${1:?kubectl path}"
  local component="${2:-secret-delivery-foundation}"
  local reason="${3:-not-ready}"
  local evidence_path=""
  local app=""
  local pod_name=""

  evidence_path="$(bootstrap_diag_capture_evidence_path "${component}" "foundation")"
  {
    echo "[secret-foundation] diagnostics (${reason}) ($(date -u +%Y-%m-%dT%H:%M:%SZ))"
    echo "[secret-foundation] Argo CD applications"
    "${kubectl_path}" -n argocd get applicationset apps -o yaml 2>/dev/null || true
    for app in csi-secrets-store openbao-csi-provider external-secrets openbao-secret-sync; do
      "${kubectl_path}" -n argocd get application "${app}" -o wide 2>/dev/null || true
      "${kubectl_path}" -n argocd get application "${app}" \
        -o jsonpath='{range .status.conditions[*]}{.type}{"\t"}{.message}{"\n"}{end}' 2>/dev/null || true
    done
    "${kubectl_path}" -n argocd get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 120 || true
    "${kubectl_path}" -n argocd logs deployment/argocd-repo-server \
      --all-containers --tail=200 2>/dev/null || true
    "${kubectl_path}" -n argocd logs statefulset/argocd-application-controller \
      --all-containers --tail=200 2>/dev/null || true
    "${kubectl_path}" -n argocd logs deployment/argocd-applicationset-controller \
      --all-containers --tail=200 2>/dev/null || true
    echo "[secret-foundation] required CRDs and OpenBao store"
    "${kubectl_path}" get crd \
      secretproviderclasses.secrets-store.csi.x-k8s.io \
      secretproviderclasspodstatuses.secrets-store.csi.x-k8s.io \
      externalsecrets.external-secrets.io \
      clustersecretstores.external-secrets.io -o wide 2>/dev/null || true
    "${kubectl_path}" get clustersecretstore openbao -o yaml 2>/dev/null || true
    echo "[secret-foundation] CSI driver/provider resources"
    "${kubectl_path}" -n kube-system get daemonset,pod -o wide 2>/dev/null | \
      grep -E 'NAME|secrets-store|openbao.*csi' || true
    "${kubectl_path}" -n kube-system get events --sort-by=.lastTimestamp 2>/dev/null | \
      grep -E 'secrets-store|openbao.*csi|FailedMount|MountVolume' | tail -n 120 || true
    while IFS= read -r pod_name; do
      [[ -n "${pod_name}" ]] || continue
      echo "[secret-foundation] describe kube-system/${pod_name}"
      "${kubectl_path}" -n kube-system describe "${pod_name}" 2>/dev/null || true
      echo "[secret-foundation] current logs kube-system/${pod_name}"
      "${kubectl_path}" -n kube-system logs "${pod_name}" --all-containers --tail=200 2>/dev/null || true
      echo "[secret-foundation] previous logs kube-system/${pod_name}"
      "${kubectl_path}" -n kube-system logs "${pod_name}" --all-containers --previous --tail=200 2>/dev/null || true
    done < <("${kubectl_path}" -n kube-system get pods -o name 2>/dev/null | \
      grep -E 'secrets-store|openbao.*csi' || true)
    echo "[secret-foundation] External Secrets resources"
    "${kubectl_path}" -n external-secrets get deployment,pod -o wide 2>/dev/null || true
    "${kubectl_path}" -n external-secrets get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 120 || true
    "${kubectl_path}" -n external-secrets logs deployment/external-secrets \
      --all-containers --tail=200 2>/dev/null || true
  } | tee "${evidence_path}" || true
  bootstrap_diag_record_file_event \
    "${component}" "secret-delivery-foundation" \
    "captured Argo application, CRD, provider, controller, and event diagnostics (${reason})" \
    "${evidence_path}" "error" "secret-foundation"
}

bootstrap_wait_for_secret_delivery_foundation() {
  local kubectl_path="${1:?kubectl path}"
  local component="${2:-secret-delivery-foundation}"
  local timeout_seconds="${BOOTSTRAP_SECRET_DELIVERY_FOUNDATION_TIMEOUT_SECONDS:-600}"
  local poll_seconds="${BOOTSTRAP_SECRET_DELIVERY_FOUNDATION_POLL_SECONDS:-10}"
  local started_seconds="${SECONDS}"
  local elapsed_seconds=0
  local last_report_seconds=-60
  local all_ready=""
  local app=""
  local sync_status=""
  local health_status=""
  local store_ready=""
  local -a applications=(
    csi-secrets-store
    openbao-csi-provider
    external-secrets
    openbao-secret-sync
  )
  local -a required_crds=(
    secretproviderclasses.secrets-store.csi.x-k8s.io
    secretproviderclasspodstatuses.secrets-store.csi.x-k8s.io
    externalsecrets.external-secrets.io
    clustersecretstores.external-secrets.io
  )
  local crd=""

  if ! [[ "${timeout_seconds}" =~ ^[1-9][0-9]*$ ]]; then
    echo "[secret-foundation] invalid BOOTSTRAP_SECRET_DELIVERY_FOUNDATION_TIMEOUT_SECONDS=${timeout_seconds}; using 600" >&2
    timeout_seconds=600
  fi
  if ! [[ "${poll_seconds}" =~ ^[1-9][0-9]*$ ]]; then
    echo "[secret-foundation] invalid BOOTSTRAP_SECRET_DELIVERY_FOUNDATION_POLL_SECONDS=${poll_seconds}; using 10" >&2
    poll_seconds=10
  fi

  echo "[secret-foundation] waiting for CSI, OpenBao provider, External Secrets, and ClusterSecretStore readiness"
  while true; do
    all_ready=true
    for app in "${applications[@]}"; do
      sync_status="$("${kubectl_path}" -n argocd get application "${app}" -o jsonpath='{.status.sync.status}' 2>/dev/null || true)"
      health_status="$("${kubectl_path}" -n argocd get application "${app}" -o jsonpath='{.status.health.status}' 2>/dev/null || true)"
      if [[ "${sync_status}" != "Synced" || "${health_status}" != "Healthy" ]]; then
        all_ready=false
      fi
    done
    for crd in "${required_crds[@]}"; do
      if ! "${kubectl_path}" get crd "${crd}" >/dev/null 2>&1; then
        all_ready=false
      fi
    done
    store_ready="$("${kubectl_path}" get clustersecretstore openbao \
      -o jsonpath='{range .status.conditions[?(@.type=="Ready")]}{.status}{end}' 2>/dev/null || true)"
    if [[ "${store_ready}" != "True" ]]; then
      all_ready=false
    fi
    if [[ "${all_ready}" == "true" ]]; then
      elapsed_seconds=$((SECONDS - started_seconds))
      echo "[secret-foundation] ready after ${elapsed_seconds}s"
      return 0
    fi

    elapsed_seconds=$((SECONDS - started_seconds))
    if (( elapsed_seconds >= timeout_seconds )); then
      echo "[secret-foundation] timed out after ${elapsed_seconds}s" >&2
      bootstrap_capture_secret_delivery_foundation_diagnostics \
        "${kubectl_path}" "${component}" "timeout"
      return 1
    fi
    if (( elapsed_seconds - last_report_seconds >= 60 )); then
      echo "[secret-foundation] still reconciling after ${elapsed_seconds}s"
      for app in "${applications[@]}"; do
        sync_status="$("${kubectl_path}" -n argocd get application "${app}" -o jsonpath='{.status.sync.status}' 2>/dev/null || true)"
        health_status="$("${kubectl_path}" -n argocd get application "${app}" -o jsonpath='{.status.health.status}' 2>/dev/null || true)"
        echo "[secret-foundation] argocd/application/${app}: sync=${sync_status:-missing} health=${health_status:-missing}"
      done
      echo "[secret-foundation] clustersecretstore/openbao: Ready=${store_ready:-missing}"
      last_report_seconds="${elapsed_seconds}"
    fi
    sleep "${poll_seconds}"
  done
}

# CSI is the direct OpenBao delivery path. A SecretProviderClass is declarative
# intent; the PodStatus is the proof that kubelet mounted the value using the
# requesting workload identity. Do not accept a similarly named Kubernetes
# Secret here because that would reintroduce a second authority.
bootstrap_wait_for_csi_secret_delivery() {
  local kubectl_path="${1:?kubectl path}"
  local namespace="${2:?namespace}"
  local provider_class="${3:?SecretProviderClass name}"
  local component="${4:-${provider_class}}"
  local expected_pod="${5:-}"
  local status=""
  local mounted_status=""
  local active_pods=""
  local pod_name=""
  local pod_state=""
  local event_rows=""
  local mount_failure=""
  local evidence_path=""
  local timeout_seconds="${BOOTSTRAP_CSI_SECRET_TIMEOUT_SECONDS:-600}"
  local poll_seconds="${BOOTSTRAP_CSI_SECRET_POLL_SECONDS:-15}"
  local started_seconds="${SECONDS}"
  local elapsed_seconds=0

  if ! [[ "${timeout_seconds}" =~ ^[1-9][0-9]*$ ]]; then
    echo "[secret-csi] invalid BOOTSTRAP_CSI_SECRET_TIMEOUT_SECONDS=${timeout_seconds}; using 600" >&2
    timeout_seconds=600
  fi
  if ! [[ "${poll_seconds}" =~ ^[1-9][0-9]*$ ]]; then
    echo "[secret-csi] invalid BOOTSTRAP_CSI_SECRET_POLL_SECONDS=${poll_seconds}; using 15" >&2
    poll_seconds=15
  fi

  echo "[secret-csi] watching ${namespace}/secretproviderclass/${provider_class}"
  while true; do
    if ! "${kubectl_path}" -n "${namespace}" get secretproviderclass "${provider_class}" >/dev/null 2>&1; then
      elapsed_seconds=$((SECONDS - started_seconds))
      if (( elapsed_seconds >= timeout_seconds )); then
        echo "[secret-csi] ${namespace}/secretproviderclass/${provider_class}: timed out waiting for GitOps apply after ${elapsed_seconds}s" >&2
        bootstrap_capture_secret_delivery_foundation_diagnostics \
          "${kubectl_path}" "${component}" "provider-class-missing"
        return 1
      fi
      echo "[secret-csi] ${namespace}/secretproviderclass/${provider_class}: waiting for GitOps apply (${elapsed_seconds}s/${timeout_seconds}s)"
      sleep "${poll_seconds}"
      continue
    fi
    # SecretProviderClassPodStatus is entirely controller-produced status. The
    # workload binding and mounted bit live under .status, not .spec. Requiring
    # mounted=true prevents the presence of a pending status object from
    # satisfying this authentication proof.
    status="$("${kubectl_path}" -n "${namespace}" get secretproviderclasspodstatus \
      -o jsonpath='{range .items[?(@.status.secretProviderClassName=="'"${provider_class}"'")]}{.metadata.name}{"\t"}{.status.podName}{"\t"}{.status.mounted}{"\n"}{end}' 2>/dev/null || true)"
    # PodStatus objects and Events outlive replaced pods. Only accept a mount
    # or terminal failure for a pod that still exists and is not terminating;
    # otherwise a pre-secret FailedMount can poison the later, valid rollout.
    while IFS=$'\t' read -r status_name pod_name mounted; do
      [[ -n "${pod_name}" && "${mounted}" == "true" ]] || continue
      if [[ -n "${expected_pod}" && "${pod_name}" != "${expected_pod}" ]]; then
        continue
      fi
      pod_state="$("${kubectl_path}" -n "${namespace}" get pod "${pod_name}" \
        -o jsonpath='{.metadata.deletionTimestamp}{"\t"}{.status.phase}' 2>/dev/null || true)"
      if [[ "${pod_state}" == $'\t'Running ]]; then
        mounted_status+="${mounted_status:+$'\n'}${status_name}"$'\t'"${pod_name}"
      fi
    done <<< "${status}"
    if [[ -n "${mounted_status}" ]]; then
      echo "[secret-csi] ${namespace}/secretproviderclass/${provider_class}: mounted by ${mounted_status//$'\n'/, }"
      return 0
    fi

    active_pods=""
    while IFS=$'\t' read -r _ pod_name _; do
      [[ -n "${pod_name}" ]] || continue
      if [[ -n "${expected_pod}" && "${pod_name}" != "${expected_pod}" ]]; then
        continue
      fi
      pod_state="$("${kubectl_path}" -n "${namespace}" get pod "${pod_name}" \
        -o jsonpath='{.metadata.deletionTimestamp}{"\t"}{.status.phase}' 2>/dev/null || true)"
      if [[ "${pod_state}" == $'\t'Running || "${pod_state}" == $'\t'Pending ]]; then
        active_pods+="${active_pods:+ }${pod_name}"
      fi
    done <<< "${status}"
    event_rows="$("${kubectl_path}" -n "${namespace}" get events --sort-by=.lastTimestamp \
      -o jsonpath='{range .items[*]}{.lastTimestamp}{"\t"}{.reason}{"\t"}{.involvedObject.name}{"\t"}{.message}{"\n"}{end}' \
      2>/dev/null || true)"
    mount_failure="$(printf '%s\n' "${event_rows}" | awk -F '\t' -v active=" ${active_pods} " \
      '$2 == "FailedMount" && index(active, " " $3 " ") && \
       tolower($4) ~ /(permission denied|forbidden|code: 403|status code 403)/ \
       { line=$0 } END { print line }')"
    if [[ -n "${mount_failure}" ]]; then
      echo "[secret-csi] ${namespace}/secretproviderclass/${provider_class}: terminal mount failure: ${mount_failure}" >&2
      evidence_path="$(bootstrap_diag_capture_evidence_path "${component}" "csi-secret")"
      {
        echo "[secret-csi] diagnostics for ${namespace}/secretproviderclass/${provider_class} ($(date -u +%Y-%m-%dT%H:%M:%SZ))"
        echo "${mount_failure}"
        printf '%s\n' "${event_rows}"
        "${kubectl_path}" -n "${namespace}" describe secretproviderclass "${provider_class}" || true
        "${kubectl_path}" -n "${namespace}" get secretproviderclasspodstatus -o wide || true
        "${kubectl_path}" -n kube-system get pods -o wide | grep -E 'secrets-store|openbao.*csi' || true
        while IFS= read -r pod_name; do
          [[ -n "${pod_name}" ]] || continue
          "${kubectl_path}" -n kube-system logs "${pod_name}" --all-containers --tail=200 || true
          "${kubectl_path}" -n kube-system logs "${pod_name}" --all-containers --previous --tail=200 || true
        done < <("${kubectl_path}" -n kube-system get pods -o name | grep -E 'secrets-store|openbao.*csi' || true)
      } | tee "${evidence_path}" || true
      bootstrap_diag_record_file_event \
        "${component}" "${provider_class}-csi" "captured CSI class, mount, provider, and event diagnostics" \
        "${evidence_path}" "error" "secret-csi"
      return 1
    fi
    elapsed_seconds=$((SECONDS - started_seconds))
    if (( elapsed_seconds >= timeout_seconds )); then
      echo "[secret-csi] ${namespace}/secretproviderclass/${provider_class}: timed out waiting for an authenticated mount after ${elapsed_seconds}s" >&2
      evidence_path="$(bootstrap_diag_capture_evidence_path "${component}" "csi-secret")"
      {
        echo "[secret-csi] timeout diagnostics for ${namespace}/secretproviderclass/${provider_class} ($(date -u +%Y-%m-%dT%H:%M:%SZ))"
        "${kubectl_path}" -n "${namespace}" describe secretproviderclass "${provider_class}" || true
        "${kubectl_path}" -n "${namespace}" get secretproviderclasspodstatus -o wide || true
        "${kubectl_path}" -n "${namespace}" get pods -o wide || true
        printf '%s\n' "${event_rows}"
        "${kubectl_path}" -n kube-system get daemonset,pod -o wide | grep -E 'NAME|secrets-store|openbao.*csi' || true
        while IFS= read -r pod_name; do
          [[ -n "${pod_name}" ]] || continue
          "${kubectl_path}" -n kube-system logs "${pod_name}" --all-containers --tail=200 || true
          "${kubectl_path}" -n kube-system logs "${pod_name}" --all-containers --previous --tail=200 || true
        done < <("${kubectl_path}" -n kube-system get pods -o name | grep -E 'secrets-store|openbao.*csi' || true)
      } | tee "${evidence_path}" || true
      bootstrap_diag_record_file_event \
        "${component}" "${provider_class}-csi-timeout" \
        "captured CSI class, pod status, workload, provider, and event diagnostics after bounded wait" \
        "${evidence_path}" "error" "secret-csi"
      bootstrap_capture_secret_delivery_foundation_diagnostics \
        "${kubectl_path}" "${component}" "authenticated-mount-timeout"
      return 1
    fi
    echo "[secret-csi] ${namespace}/secretproviderclass/${provider_class}: waiting for first authenticated mount (${elapsed_seconds}s/${timeout_seconds}s, poll=${poll_seconds}s)"
    sleep "${poll_seconds}"
  done
}

bootstrap_wait_for_deployment_rollout() {
  local kubectl_path="${1:?kubectl path}"
  local namespace="${2:?namespace}"
  local deployment="${3:?deployment}"
  local component="${4:-${deployment}}"
  local pod_selector="${5:-}"
  local rollout_output=""
  local progressing_reason=""
  local replica_failure=""
  local image_failure=""
  local image_failure_since=-1
  local rollout_started=$SECONDS watch_count=0

  echo "[rollout] watching ${namespace}/deploy/${deployment}; waiting for Kubernetes readiness"
  while true; do
    watch_count=$((watch_count+1))
    if rollout_output="$("${kubectl_path}" -n "${namespace}" rollout status "deploy/${deployment}" --timeout=45s 2>&1)"; then
      echo "[rollout] ${namespace}/deploy/${deployment}: Ready in $((SECONDS-rollout_started))s watches=${watch_count}"
      return 0
    fi

    if ! "${kubectl_path}" -n "${namespace}" get deployment "${deployment}" >/dev/null 2>&1; then
      echo "[rollout] ${namespace}/deploy/${deployment}: terminal deployment missing"
      bootstrap_capture_deployment_rollout_diagnostics \
        "${kubectl_path}" "${namespace}" "${deployment}" "${component}" "${pod_selector}"
      return 1
    fi

    progressing_reason="$("${kubectl_path}" -n "${namespace}" get deployment "${deployment}" -o jsonpath='{range .status.conditions[?(@.type=="Progressing")]}{.reason}{" "}{.message}{end}' 2>/dev/null || true)"
    replica_failure="$("${kubectl_path}" -n "${namespace}" get deployment "${deployment}" -o jsonpath='{range .status.conditions[?(@.type=="ReplicaFailure")]}{.status}{" "}{.reason}{" "}{.message}{end}' 2>/dev/null || true)"
    if [[ "${rollout_output}" == *"exceeded its progress deadline"* || "${progressing_reason}" == *"ProgressDeadlineExceeded"* || "${replica_failure}" == True* ]]; then
      echo "[rollout] ${namespace}/deploy/${deployment}: terminal ${progressing_reason:-${replica_failure:-failure}}"
      bootstrap_capture_deployment_rollout_diagnostics \
        "${kubectl_path}" "${namespace}" "${deployment}" "${component}" "${pod_selector}"
      return 1
    fi

    # Keep the wait bounded by the controller deadline, but fail earlier when
    # Kubernetes has repeatedly reported that a selected container cannot start.
    if [[ -n "${pod_selector}" ]]; then
      image_failure="$("${kubectl_path}" -n "${namespace}" get pods --selector="${pod_selector}" -o json 2>/dev/null | python3 -c '
import json,sys
try: pods=json.load(sys.stdin).get("items",[])
except Exception: pods=[]
bad={"ImagePullBackOff","ErrImagePull","InvalidImageName","CreateContainerConfigError"}
for pod in pods:
 for status in (pod.get("status",{}).get("containerStatuses",[]) or [])+(pod.get("status",{}).get("initContainerStatuses",[]) or []):
  waiting=status.get("state",{}).get("waiting",{}) or {}
  if waiting.get("reason") in bad:
   print("|".join((pod.get("metadata",{}).get("name",""),status.get("image",""),waiting.get("reason",""),waiting.get("message",""))))
   raise SystemExit
' 2>/dev/null || true)"
      if [[ -n "${image_failure}" ]]; then
        local failed_pod="" failed_image="" failed_reason="" failed_message=""
        IFS='|' read -r failed_pod failed_image failed_reason failed_message <<<"${image_failure}"
        if (( image_failure_since < 0 )); then image_failure_since=${SECONDS:-0}; fi
        local image_grace="${BOOTSTRAP_ROLLOUT_IMAGE_FAILURE_GRACE_SECONDS:-150}"
        local terminal_grace="${BOOTSTRAP_ROLLOUT_TERMINAL_IMAGE_FAILURE_GRACE_SECONDS:-60}"
        local failed_lower
        failed_lower="$(printf '%s' "${failed_message}" | tr '[:upper:]' '[:lower:]')"
        if [[ "${failed_lower}" == *"not found"* || "${failed_lower}" == *"notfound"* || "${failed_lower}" == *"manifest unknown"* || "${failed_lower}" == *"unauthorized"* ]]; then
          image_grace="${terminal_grace}"
        fi
        echo "[rollout] pod=${failed_pod} reason=${failed_reason} image=${failed_image} waiting_seconds=$((SECONDS-image_failure_since)) grace_seconds=${image_grace}"
        if (( SECONDS - image_failure_since >= image_grace )); then
          echo "[rollout] ${namespace}/deploy/${deployment}: pod/${failed_pod} cannot start image ${failed_image}: ${failed_reason}: ${failed_message}" >&2
          "${kubectl_path}" -n "${namespace}" get events --field-selector="involvedObject.name=${failed_pod}" --sort-by=.lastTimestamp 2>/dev/null | tail -n 4 | sed 's/^/[rollout] event: /' >&2 || true
          bootstrap_capture_deployment_rollout_diagnostics \
            "${kubectl_path}" "${namespace}" "${deployment}" "${component}" "${pod_selector}"
          return 1
        fi
      else
        image_failure_since=-1
      fi
    fi

    echo "[rollout] ${namespace}/deploy/${deployment}: still progressing watch=${watch_count} elapsed_seconds=$((SECONDS-rollout_started)) (${rollout_output:-no rollout response})"
    if [[ -n "${pod_selector}" ]]; then
      "${kubectl_path}" -n "${namespace}" get pods --selector="${pod_selector}" -o wide 2>/dev/null | tail -n +2 | head -n 3 || true
    fi
  done
}
