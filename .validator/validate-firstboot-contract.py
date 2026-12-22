#!/usr/bin/env python3
"""Protect what first boot's parts rely on from each other: the installer, the agent and the bundle's steps."""
import re
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
RUNNER = ROOT / "ansible" / "ansible-scripts" / "bundle-bootstrap"
PHASE90 = ROOT / "ansible" / "ansible-scripts" / "bootstrap" / "Phase-90" / "run-phase90.sh"
PHASE99 = ROOT / "ansible" / "ansible-scripts" / "bootstrap" / "Phase-90" / "run-phase99.sh"
PHASE10 = ROOT / "ansible" / "ansible-scripts" / "bootstrap" / "Phase-10" / "run-phase10.sh"
CONTROL_PAIR_COMMON = ROOT / "ansible" / "ansible-scripts" / "bootstrap" / "control-pair-common.sh"
INSTALLER_BOOTSTRAP = ROOT / "ks-src" / "fragments" / "installers" / "kickstart" / "rocky10" / "70-firstboot.ksfrag"
INSTALLER_HANDOFF = ROOT / "ks-src" / "fragments" / "installers" / "kickstart" / "rocky10" / "75-firstboot-install-handoff.ksfrag"
INSTALLER_SCREEN = INSTALLER_HANDOFF.with_name("72-screen.ksfrag")
INSTALLER_EMBED = INSTALLER_HANDOFF.with_name("60-embed-repo.ksfrag")
WORKFLOWS = ROOT / ".github" / "workflows"
ISO_BUILD = ROOT / "tasks" / "iso.yml"
HOSTBOOT = ROOT / "adaetum" / "agent" / "internal" / "hostboot" / "hostboot.go"


def main() -> int:
    runner = RUNNER.read_text(encoding="utf-8")
    phase10 = PHASE10.read_text(encoding="utf-8")
    phase90 = PHASE90.read_text(encoding="utf-8")
    phase99 = PHASE99.read_text(encoding="utf-8")
    control_pair_common = CONTROL_PAIR_COMMON.read_text(encoding="utf-8")
    installer_handoff = INSTALLER_HANDOFF.read_text(encoding="utf-8")
    iso_build = ISO_BUILD.read_text(encoding="utf-8")
    hostboot = HOSTBOOT.read_text(encoding="utf-8")
    installer_bootstrap = INSTALLER_BOOTSTRAP.read_text(encoding="utf-8")
    # Nothing else on the media can run first boot, and nothing may switch the machine off:
    # a failed step is repaired through the agent while the machine stays on.
    if not re.search(r"^ExecStart=/usr/local/bin/adaetum-agent serve .*-first-boot\b", installer_handoff, re.MULTILINE):
        raise SystemExit("first-boot contract failed: the installed agent is not started with -first-boot")
    if "systemctl enable adaetum-agent.service" not in installer_handoff:
        raise SystemExit("first-boot contract failed: the installer does not enable the agent")
    # The machine's screen opens the address the agent serves it on.
    screen = re.search(r"^ExecStart=.* -screen (\S+)", installer_handoff, re.MULTILINE)
    if not screen or f"http://{screen.group(1)}/\n" not in INSTALLER_SCREEN.read_text(encoding="utf-8"):
        raise SystemExit("first-boot contract failed: the machine's screen does not open the address the agent serves it on")
    # tasks/iso.yml puts the program that draws it on the media under the name the installer copies.
    if "ks/adaetum-screen" not in iso_build or "repo/ks/adaetum-screen" not in INSTALLER_EMBED.read_text(encoding="utf-8"):
        raise SystemExit("first-boot contract failed: the media does not bring the program that shows the machine's screen")
    for name, text in (("installer", installer_bootstrap + installer_handoff), ("bundle runner", runner), ("agent", hostboot)):
        if re.search(r"\b(poweroff|shutdown|halt)\b", text):
            raise SystemExit(f"first-boot contract failed: the {name} can switch the machine off")
    # tasks/iso.yml tells an agent that can run first boot by this name in its binary.
    marker = re.search(r'unitPrefix\s*=\s*"([^"]+)"', hostboot)
    if not marker or f"grep -aFq '{marker.group(1)}'" not in iso_build:
        raise SystemExit("first-boot contract failed: the ISO build does not check that its agent can run first boot")
    # The payload names the checksum of the bundle published beside it, which only setup has. A
    # workflow that publishes its own copy replaces it with one first boot must refuse.
    for workflow in sorted(WORKFLOWS.glob("*.yml")):
        if re.search(
            r"^[^#\n]*(runtime-env:|bootstrap-runtime\.env|bundle:(upload|publish)|publish-bundle)",
            workflow.read_text(encoding="utf-8"),
            re.MULTILINE,
        ):
            raise SystemExit(f"first-boot contract failed: {workflow.name} publishes the bundle or its payload on its own")
    for required in (
        "install_homebrew()",
        'retry_cmd "install/update Homebrew" install_homebrew',
        'fail_bootstrap "Homebrew installation failed"',
    ):
        if required not in installer_bootstrap:
            raise SystemExit(f"kickstart Homebrew retry contract failed: missing {required}")
    for required in (
        "task platform:validate",
        "task bootstrap:phase10:validate-runtime",
    ):
        if required not in phase10:
            raise SystemExit(f"Phase 10 intake contract failed: required check is missing ({required})")
    for forbidden in (
        "prek run",
        "pre-commit run",
        "bootstrap:phase10:check-ks",
        "bootstrap:phase10:compile-ks",
        "bootstrap:phase10:validate-pods-contract",
    ):
        if forbidden in phase10:
            raise SystemExit(
                f"Phase 10 intake contract failed: repository validation remains ({forbidden})"
            )
    # The agent shows this field and judges by it whether a step is slow or stuck.
    if "printf 'BOOTSTRAP_PROGRESS_PHASE_DETAIL=%q\\n'" not in runner:
        raise SystemExit("first-boot progress contract failed: runner does not publish BOOTSTRAP_PROGRESS_PHASE_DETAIL")
    for required in (
        "phase_detail_for_status()",
        "bootstrap_phase_status_detail_from_log()",
        "bootstrap_phase_status_start_log_monitor",
        "Ansible task:",
        "OpenBao secret delivery:",
    ):
        if required not in runner:
            raise SystemExit(f"first-boot progress contract failed: runner does not publish detailed progress ({required})")
    for required in (
        "bundle_context run_id=${BOOTSTRAP_RUN_ID:-unknown}",
        "event=step-start",
        "event=step-complete",
        "event=step-failed",
    ):
        if required not in runner:
            raise SystemExit(f"first-boot logging contract failed: missing {required}")
    for required in (
        'public_env_file="${bundle_repo_root}/pods/cluster-config/cluster-config.env"',
        'while IFS= read -r public_env_line',
        'printf -v "${public_env_key}"',
        'export "${public_env_key}"',
        'runtime_env_file="${BOOTSTRAP_RUNTIME_ENV_FILE:-/etc/bootstrap-runtime.env}"',
        '. "${runtime_env_file}"',
    ):
        if required not in runner:
            raise SystemExit(
                f"first-boot public-profile contract failed: bundle runner is missing {required}"
            )
    # A step's inner shell sees only exported values, and an unexported one arrives there empty.
    inner = "\n".join(re.findall(r"bash -lc '(.*?)\n\s*'", runner, re.DOTALL))
    exported = set(re.findall(r"^export ([A-Z][A-Z0-9_]*)", runner, re.MULTILINE))
    for name in sorted(set(re.findall(r"^([A-Z][A-Z0-9_]*)=", runner, re.MULTILINE)) - exported):
        if re.search(rf"\$\{{?{name}\b", inner):
            raise SystemExit(f"first-boot contract failed: the bundle runner does not export {name} to the shell that uses it")
    static_source = runner.find('. "${env_file}"')
    public_source = runner.find('while IFS= read -r public_env_line')
    runtime_source = runner.find('. "${runtime_env_file}"')
    if not static_source < public_source < runtime_source:
        raise SystemExit(
            "first-boot environment precedence failed: installer defaults must load first, "
            "then the public profile, then the private runtime payload"
        )
    for required in (
        'brew_attempt_log="$(mktemp)"',
        'while [ "${brew_attempt}" -le 3 ]',
        'brew install ${formula_name} >\\"${brew_attempt_log}\\" 2>&1',
        'retrying (attempt $((brew_attempt + 1))/3)',
    ):
        if required not in runner:
            raise SystemExit(
                f"first-boot tooling contract failed: bounded Homebrew retry is missing ({required})"
            )
    failure_capture = re.compile(
        r'if run_step "\$\{key\}" "\$\{label\}" "\$@"; then.*?return 0\s*'
        r'else\s*(?:#[^\n]*\n\s*)*rc=\$\?\s*fi.*?'
        r'bootstrap_phase_status_write "\$\{phase_id\}" "\$\{key\}" "FAILED".*?'
        r'return "\$\{rc\}"',
        re.DOTALL,
    )
    if not failure_capture.search(runner):
        raise SystemExit(
            "bootstrap phase failure-propagation contract failed: "
            "run_step's exit code must be captured in its else branch"
        )
    if 'export KUBECONFIG="${KUBECONFIG:-/etc/rancher/rke2/rke2.yaml}"' not in phase99:
        raise SystemExit("Phase 99 kubectl contract failed: RKE2 KUBECONFIG default is missing")
    for required in (
        "bootstrap_wait_for_deployment_rollout",
        "observability grafana grafana 'app.kubernetes.io/name=grafana'",
    ):
        if required not in phase90:
            raise SystemExit(f"Grafana rollout recovery contract failed: missing {required}")
    for required in (
        "bootstrap_capture_deployment_rollout_diagnostics()",
        "bootstrap_capture_external_secret_diagnostics()",
        "bootstrap_wait_for_external_secret_delivery()",
        "bootstrap_wait_for_csi_secret_delivery()",
        "BOOTSTRAP_EXTERNAL_SECRET_TIMEOUT_SECONDS",
        "BOOTSTRAP_EXTERNAL_SECRET_POLL_SECONDS",
        "ProgressDeadlineExceeded",
        "get application external-secrets openbao-secret-sync -o wide",
        "get deployments,pods -o wide",
        'rollout status "deploy/${deployment}" --timeout=45s',
        'get pvc -o wide',
        'get externalsecret -o wide',
        'get clustersecretstore openbao -o wide',
        'logs deploy/external-secrets --all-containers --tail=200',
        'get events --sort-by=.lastTimestamp',
        'logs "${pod_name}" --all-containers --previous --tail=200',
    ):
        if required not in control_pair_common:
            raise SystemExit(f"deployment rollout recovery contract failed: missing {required}")
    for required in (
        "verify_openbao_secret_delivery_phase70()",
        "reconcile_csi_runtime_rotations_phase70()",
        "BOOTSTRAP_RECONCILE_SECRET_ROTATION",
        "gitea-openbao gitea",
        "authentik-openbao authentik",
        "grafana-openbao grafana",
        "apprise-openbao apprise",
        "ntfy-openbao ntfy",
        "required OpenBao-backed workload secrets did not synchronize",
    ):
        if required not in (ROOT / "ansible" / "ansible-scripts" / "bootstrap" / "Phase-70" / "run-phase70.sh").read_text(encoding="utf-8"):
            raise SystemExit(f"OpenBao secret-delivery gate contract failed: missing {required}")
    for required in (
        'dnf -y ${dnf_base_repos:-} install "$@"',
        'mirrorlist_probe="$(mktemp)"',
        "grep -Eq '^[[:space:]]*https?://' \"${mirrorlist_probe}\"",
        "Mirrorlist unavailable or empty; using direct baseurl fallback",
    ):
        if required not in installer_bootstrap:
            raise SystemExit(
                "first-boot repository fallback contract failed: "
                f"installer is missing {required}"
            )
    print("first-boot contract passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
