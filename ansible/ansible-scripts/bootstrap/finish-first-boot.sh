#!/usr/bin/env bash
# The last step of first boot, run by the host agent: hand the whole GitOps source to
# Argo CD, mark first boot finished, and remove every credential it was given.
#
# Safe to repeat. The done marker exists only when everything here has succeeded, so a
# failure leaves first boot unfinished and the agent can run this step again.
set -Eeuo pipefail

# The directories are replaceable so this can be tried in a temporary tree.
root="${ADAETUM_FINISH_ROOT:-}"
done_file="${root}/var/lib/tailscale-firstboot.done"
bootstrap_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd -P)/pods/argocd/bootstrap"

fail() {
  rm -f -- "${done_file}"
  echo "[BOOTSTRAP] $*" >&2
  exit 1
}
trap 'fail "first boot could not be finished (line ${LINENO})"' ERR

# Only the node that created the cluster holds Argo CD's configuration. A node that joined
# has no cluster-admin credentials and nothing to release.
release_applications() {
  local kubectl_bin=""
  export KUBECONFIG="${KUBECONFIG:-/etc/rancher/rke2/rke2.yaml}"
  if command -v kubectl >/dev/null 2>&1; then
    kubectl_bin="$(command -v kubectl)"
  elif [ -x /var/lib/rancher/rke2/bin/kubectl ]; then
    kubectl_bin=/var/lib/rancher/rke2/bin/kubectl
  else
    fail "kubectl is unavailable; cannot release the deferred applications"
  fi
  local manifest=""
  for manifest in app-of-apps applicationset; do
    [ -f "${bootstrap_dir}/${manifest}.yaml" ] || fail "missing Argo CD manifest: ${bootstrap_dir}/${manifest}.yaml"
    "${kubectl_bin}" -n argocd apply -f "${bootstrap_dir}/${manifest}.yaml"
  done
}

remove_credentials() {
  local path=""
  # These hold the shared delivery token or provider credentials. They were kept until now
  # so an unfinished first boot could be continued.
  for path in \
    "${root}/etc/bootstrap-runtime.env" \
    "${root}/etc/ansible-bundle-bootstrap.env" \
    "${root}/etc/tailscale-firstboot.env" \
    "${root}/usr/local/sbin/adaetum-bootstrap-log-upload.sh" \
    "${root}/etc/systemd/system/adaetum-bootstrap-log-upload.service" \
    "${root}/etc/systemd/system/adaetum-bootstrap-log-upload.timer" \
    "${root}"/root/*-ks.cfg; do
    [ -e "${path}" ] || continue
    shred -u -- "${path}" 2>/dev/null || rm -f -- "${path}"
    [ ! -e "${path}" ] || fail "could not remove first-boot credentials: ${path}"
    echo "[BOOTSTRAP] removed first-boot credentials: ${path}"
  done
}

case "$(printf '%s' "${BOOTSTRAP_BREAKGLASS:-1}" | tr '[:upper:]' '[:lower:]')" in
  1|true|yes|on) release_applications ;;
  *) echo "[BOOTSTRAP] This node joined a cluster; its applications are already managed there" ;;
esac

# The uploader removes itself below, so this is the last chance to deliver the logs. Not
# being able to upload is no reason to keep credentials on the machine.
if [ -x "${root}/usr/local/sbin/adaetum-bootstrap-log-upload.sh" ]; then
  "${root}/usr/local/sbin/adaetum-bootstrap-log-upload.sh" || true
fi
if command -v systemctl >/dev/null 2>&1; then
  systemctl disable --now adaetum-bootstrap-log-upload.timer >/dev/null 2>&1 || true
fi
remove_credentials
install -d -m 0755 "$(dirname "${done_file}")"
touch "${done_file}"
echo "[BOOTSTRAP] First boot is finished"
