#!/usr/bin/env python3
"""Check the pull request preview boundary.

Previews run branch content the operator has not merged yet, so two things must stay
true no matter how the templates change:

1. The preview project lets a preview create nothing cluster-wide and deploy only into
   preview-* namespaces. That is what keeps an unreviewed branch away from production.
2. Every preview namespace gets its resource quota from the merged branch.
3. The ApplicationSet is off exactly when platform.yaml says so ("^$" matches no branch),
   and when on it only accepts the branches the agent names (adaetum/preview-<app>-<id>).
"""
from __future__ import annotations

import re
import shutil
import subprocess
import sys
from pathlib import Path

import yaml

REPO_ROOT = Path(__file__).resolve().parents[1]
PREVIEWS = REPO_ROOT / "pods" / "argocd" / "previews"
# What the agent appends to a branch prefix: 6 random bytes in hex (releases.ProposeChanges).
SAMPLE_BRANCH = "adaetum/preview-media-plex-0123456789ab"


def patch_variants(text: str) -> dict[str, list] | None:
    """Read the helm and git variants of the templatePatch as YAML source lists."""
    lines = text.splitlines()
    marker_if = next((i for i, line in enumerate(lines) if re.match(r'\s*\{\{-?\s*if eq \(default "git" \.source_type\) "helm"', line)), None)
    marker_else = next((i for i, line in enumerate(lines) if re.match(r"\s*\{\{-?\s*else\s*-?\}\}", line)), None)
    marker_end = next((i for i in range(len(lines) - 1, -1, -1) if re.match(r"\s*\{\{-?\s*end\s*-?\}\}", lines[i]) and i > (marker_else or 0)), None)
    if marker_if is None or marker_else is None or marker_end is None or not marker_if < marker_else < marker_end:
        return None

    def clean(chunk: list[str]) -> str:
        out = []
        for line in chunk:
            if re.match(r"\s*\{\{-.*\}\}\s*$", line) and "nindent" not in line:
                continue  # a template directive on its own line
            nindent = re.match(r"\s*\{\{.*nindent (\d+)\s*\}\}\s*$", line)
            if nindent:
                out.append(" " * int(nindent.group(1)) + "x")
                continue
            # A value from the pull request or a quoted expression becomes a plain string.
            line = re.sub(r"\{\{ [^}]*\| quote \}\}", "x", line)
            # An expression standing alone as a value (skipCrds: {{ ... }}) becomes a plain string.
            out.append(re.sub(r"(:\s)\{\{[^}]*\}\}\s*$", r"\1x", line))
        return "\n".join(out)

    head, tail = lines[:marker_if], lines[marker_end + 1:]
    variants = {}
    for kind, body in (("helm", lines[marker_if + 1 : marker_else]), ("git", lines[marker_else + 1 : marker_end])):
        document = yaml.safe_load(clean(head + body + tail))
        variants[kind] = document["spec"]["sources"]
    return variants


def main() -> int:
    failures: list[str] = []
    profile = yaml.safe_load((REPO_ROOT / "platform.yaml").read_text(encoding="utf-8"))
    enabled = bool(profile["spec"].get("previews", {}).get("enabled", False))

    project = yaml.safe_load((PREVIEWS / "project.yaml").read_text(encoding="utf-8"))["spec"]
    if project.get("clusterResourceWhitelist") != []:
        failures.append("project.yaml: clusterResourceWhitelist must be an empty list (nothing cluster-wide)")
    namespaces = {d.get("namespace") for d in project.get("destinations", [])}
    if namespaces != {"preview-*"}:
        failures.append(f"project.yaml: destinations must be exactly preview-*, found {sorted(map(str, namespaces))}")

    appset = yaml.safe_load((PREVIEWS / "applicationset.yaml").read_text(encoding="utf-8"))["spec"]
    if appset["template"]["spec"]["project"] != "adaetum-preview":
        failures.append("applicationset.yaml: previews must use the adaetum-preview project")
    generators = appset["generators"][0]["matrix"]["generators"]
    match = generators[0]["pullRequest"]["filters"][0]["branchMatch"]
    if enabled and not re.search(match, SAMPLE_BRANCH):
        failures.append(f"applicationset.yaml: previews are on but {match!r} does not accept {SAMPLE_BRANCH}")
    if not enabled and match != "^$":
        failures.append("applicationset.yaml: previews are off but the branch filter is not '^$'")
    if enabled and re.search(match, "adaetum/update-v1.2.3-0123456789ab"):
        failures.append("applicationset.yaml: the branch filter also accepts agent update branches")

    # The sources are patched in by kind of app (templatePatch). The limits and the address
    # must come from the merged branch, not the pull request, or a preview could remove its own
    # quota; the app itself comes from the pull request's commit. Go templating cannot be run
    # here, so each of the two variants is read with its template directives stripped (optional
    # parts are all kept, which is the superset to check).
    patch = appset["template"]["spec"]
    if "sources" in patch or "source" in patch:
        failures.append("applicationset.yaml: the sources must come from templatePatch, not the base template")
    variants = patch_variants(appset.get("templatePatch", ""))
    if variants is None:
        failures.append("applicationset.yaml: templatePatch must be one if-helm / else block")
        variants = {}
    for kind, sources in variants.items():
        if len(sources) < 3:
            failures.append(f"applicationset.yaml ({kind}): a preview needs the app, the quota and the route")
            continue
        *app_sources, quota_source, route_source = sources
        if quota_source.get("path") != "pods/argocd/previews/quota" or "head_sha" in str(quota_source.get("targetRevision")):
            failures.append(f"applicationset.yaml ({kind}): the quota must come from pods/argocd/previews/quota on the merged branch")
        if route_source.get("path") != "pods/argocd/previews/route" or "head_sha" in str(route_source.get("targetRevision")):
            failures.append(f"applicationset.yaml ({kind}): the route must come from pods/argocd/previews/route on the merged branch")
        route_params = {p["name"]: p["value"] for p in route_source["helm"]["parameters"]}
        if route_params.get("host") != "preview-{{ .number }}-{{ .name }}" or set(route_params) != {"service", "port", "host"}:
            failures.append(f"applicationset.yaml ({kind}): the route takes exactly service, port and host, and host must be preview-<number>-<app>")
        if quota_source["kustomize"]["namespace"] != "preview-{{ .number }}-{{ .name }}":
            failures.append(f"applicationset.yaml ({kind}): the quota must be applied to the preview's own namespace")
        # Everything before the quota is the app (and, for helm, what its value files refer to).
        if not app_sources or any(source.get("targetRevision") != "{{ .head_sha }}" for source in app_sources if "chart" not in source):
            failures.append(f"applicationset.yaml ({kind}): the app must be deployed from the pull request's commit")
    if set(variants) != {"helm", "git"}:
        failures.append("applicationset.yaml: both git and helm apps must be handled")
    elif not any("chart" in source for source in variants["helm"]):
        failures.append("applicationset.yaml (helm): a helm app needs a chart source")
    # A helm preview may use only the chart repositories the merged apps already use.
    allowed = set(project.get("sourceRepos", []))
    for app_file in (REPO_ROOT / "pods").glob("*/*.app.yaml"):
        app = yaml.safe_load(app_file.read_text(encoding="utf-8")) or {}
        if app.get("source_type") == "helm" and app.get("source_repo_url") not in allowed:
            failures.append(f"project.yaml: chart repository {app.get('source_repo_url')} used by {app_file.name} is not allowed for previews (run the renderer)")
    quota_docs = list(yaml.safe_load_all((PREVIEWS / "quota" / "quota.yaml").read_text(encoding="utf-8")))
    quota = next((d for d in quota_docs if d.get("kind") == "ResourceQuota"), None)
    required = {"pods", "requests.cpu", "requests.memory", "limits.cpu", "limits.memory", "requests.storage", "services.loadbalancers", "services.nodeports"}
    if quota is None or required - set(quota["spec"]["hard"]):
        failures.append(f"quota/quota.yaml: the ResourceQuota must limit {sorted(required)}")
    if not any(d.get("kind") == "LimitRange" for d in quota_docs):
        failures.append("quota/quota.yaml: a LimitRange is needed so pods without limits are admitted under the quota")

    # The route chart must create nothing without a declared front door, and when given one it
    # must be a Tailscale-only Ingress (never a public or nginx route).
    helm = shutil.which("helm")
    if helm:
        route = str(PREVIEWS / "route")
        empty = subprocess.run([helm, "template", "p", route], capture_output=True, text=True)
        if empty.returncode != 0 or empty.stdout.strip():
            failures.append("route/: with no service the chart must render nothing")
        full = subprocess.run([helm, "template", "p", route, "--set", "service=web", "--set", "port=8080", "--set", "host=preview-3-plex"], capture_output=True, text=True)
        docs = [d for d in yaml.safe_load_all(full.stdout) if d] if full.returncode == 0 else []
        if len(docs) != 1 or docs[0]["kind"] != "Ingress" or docs[0]["spec"]["ingressClassName"] != "tailscale":
            failures.append("route/: with a service the chart must render exactly one Ingress with class tailscale")
    else:
        print("validate-previews: helm not found, route chart not rendered", file=sys.stderr)

    # The app name is read back out of the branch with this expression (see the git generator path).
    path = generators[1]["git"]["files"][0]["path"]
    found = re.search(r'regexReplaceAll "([^"]+)"', path)
    if not found or re.sub(found.group(1), r"\1", SAMPLE_BRANCH) != "media-plex":
        failures.append("applicationset.yaml: the git path does not recover the app name from a preview branch")

    for failure in failures:
        print(failure, file=sys.stderr)
    return 1 if failures else 0


if __name__ == "__main__":
    raise SystemExit(main())
