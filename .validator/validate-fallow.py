#!/usr/bin/env python3
"""Fail on structural problems Fallow finds in the repository's React apps.

Fallow (https://github.com/fallow-rs/fallow) analyses TypeScript projects without
running them. Only the checks that are clean today and protect something real are
gated; the rest of its report is advisory and is not run here:

  * architecture: import cycles and boundary violations, which break builds and HMR.
  * dead code, limited to unused files, unresolved imports and unlisted
    dependencies. These are broken or abandoned code, not style. Unused exports and
    unused-dependency findings are left out on purpose: they include false positives
    (a package needed only by another package, helpers kept for tests) and would need
    a baseline file to maintain.
  * duplication, as a ceiling so it cannot grow. agent/web is at about 4.2%.

The version is pinned so a new release cannot change an unrelated commit's result;
raise it deliberately and review any new findings. Fallow exits 0 when clean, 1 when
it found something and 2 when it could not run.
"""
from __future__ import annotations

import shutil
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FALLOW_VERSION = "3.59.1"
DUPLICATION_CEILING_PERCENT = "5"

# The setup window (Wails) and the agent's web UI: each is its own project.
TARGETS = [
    ROOT / "installer" / "app" / "frontend",
    ROOT / "adaetum" / "agent" / "web",
]

CHECKS = [
    ("import cycles and boundaries", ["architecture"]),
    (
        "unused files, unresolved imports and unlisted dependencies",
        ["dead-code", "--only-rules", "unused-file,unresolved-import,unlisted-dependency"],
    ),
    (f"duplication above {DUPLICATION_CEILING_PERCENT}%", ["dupes", "--threshold", DUPLICATION_CEILING_PERCENT]),
]


def fail(message: str) -> None:
    raise SystemExit(f"fallow check failed: {message}")


def main() -> None:
    if shutil.which("npx") is None:
        fail("npx is required (install Node); the React apps are built with it")
    problems: list[str] = []
    for target in TARGETS:
        label = target.relative_to(ROOT)
        for name, args in CHECKS:
            result = subprocess.run(
                ["npx", "--yes", f"fallow@{FALLOW_VERSION}", *args, "--no-cache"],
                cwd=target, capture_output=True, text=True, check=False,
            )
            if result.returncode == 0:
                continue
            output = (result.stdout + result.stderr).strip()
            if result.returncode != 1:
                fail(f"{label}: fallow could not run ({name}), exit {result.returncode}.\n{output}")
            problems.append(f"{label}: {name}\n{output}")
    if problems:
        fail(f"{len(problems)} problem(s):\n\n" + "\n\n".join(problems))
    print(f"fallow passed for {len(TARGETS)} app(s): {', '.join(name for name, _ in CHECKS)}")


if __name__ == "__main__":
    main()
