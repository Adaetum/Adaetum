#!/usr/bin/env bash
# Prepare this host for the ansible-runner pod: SELinux labels on the bundle, and the key the
# pod uses to manage its own node. Safe to repeat; the agent runs it after every new bundle,
# because freshly extracted files do not carry the label.
set -Eeuo pipefail

runner_root="${ADAETUM_RUNNER_ROOT:-/opt/ansible-runner}"
runner_ssh_dir=/var/lib/adaetum/runner-ssh

selinux_on() {
  command -v selinuxenabled >/dev/null 2>&1 && selinuxenabled
}

# The pod mounts this directory (hostPath) and writes into it. Extracted files are labelled
# usr_t, which a container may read but never write. restorecon alone would put usr_t back, so
# the rule is recorded first when semanage exists; chcon works without it.
if selinux_on; then
  if command -v semanage >/dev/null 2>&1; then
    semanage fcontext -a -t container_file_t "${runner_root}(/.*)?" >/dev/null 2>&1 \
      || semanage fcontext -m -t container_file_t "${runner_root}(/.*)?" >/dev/null 2>&1 || true
    restorecon -R "${runner_root}" >/dev/null 2>&1 || true
  fi
  chcon -R -t container_file_t "${runner_root}" >/dev/null 2>&1 || true
fi

# The pod reaches its own node over SSH to loopback, with a key that works only from the node
# itself (from="127.0.0.1,::1"). It is made once and kept, and nothing is shared between nodes.
if ! id -u ansible >/dev/null 2>&1 || ! command -v ssh-keygen >/dev/null 2>&1; then
  echo "[BOOTSTRAP] No ansible user or ssh-keygen; the runner cannot manage this node until both exist"
  exit 0
fi
install -d -m 0700 "${runner_ssh_dir}"
if [ ! -s "${runner_ssh_dir}/id_ed25519" ]; then
  rm -f "${runner_ssh_dir}/id_ed25519" "${runner_ssh_dir}/id_ed25519.pub"
  ssh-keygen -q -t ed25519 -N '' -C "adaetum-runner@$(hostname -s)" -f "${runner_ssh_dir}/id_ed25519"
fi
ansible_home="$(getent passwd ansible | cut -d: -f6)"
runner_pub="$(cut -d' ' -f1,2 "${runner_ssh_dir}/id_ed25519.pub")"
if [ -n "${ansible_home}" ] && [ -n "${runner_pub}" ]; then
  install -d -m 0700 -o ansible -g ansible "${ansible_home}/.ssh"
  touch "${ansible_home}/.ssh/authorized_keys"
  if ! grep -qF "${runner_pub}" "${ansible_home}/.ssh/authorized_keys"; then
    printf 'from="127.0.0.1,::1" %s adaetum-runner\n' "${runner_pub}" >>"${ansible_home}/.ssh/authorized_keys"
  fi
  chown ansible:ansible "${ansible_home}/.ssh/authorized_keys"
  chmod 0600 "${ansible_home}/.ssh/authorized_keys"
  restorecon -R "${ansible_home}/.ssh" >/dev/null 2>&1 || true
fi
if selinux_on; then
  chcon -R -t container_file_t "${runner_ssh_dir}" >/dev/null 2>&1 || true
fi
echo "[BOOTSTRAP] This host is ready for the runner"
