#!/usr/bin/env python3
"""Fail on React Doctor errors in the setup window's frontend.

React Doctor (https://github.com/millionco/react-doctor) lints React code for bugs such
as refs written during render and effects whose timers are never cleaned up. Only
error-severity findings fail this check; warnings are listed so they stay visible but
do not block a change. The version is pinned so a new release cannot change the result
of an unrelated commit; raise it deliberately and review any new findings.

The score API and the supply-chain scan are off: this check is about the code in this
directory, and it should not send anything about the repository to a third party.
"""
from __future__ import annotations

import json
import shutil
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FRONTEND = ROOT / "installer" / "app" / "frontend"
REACT_DOCTOR_VERSION = "0.9.23"


def fail(message: str) -> None:
    raise SystemExit(f"react-doctor check failed: {message}")


def main() -> None:
    if shutil.which("npx") is None:
        fail("npx is required (install Node); the setup window is built with it")
    result = subprocess.run(
        [
            "npx", "--yes", f"react-doctor@{REACT_DOCTOR_VERSION}", str(FRONTEND),
            "--json", "--no-score", "--no-supply-chain", "--no-cache",
        ],
        capture_output=True, text=True, check=False,
    )
    # React Doctor exits non-zero when it finds errors, so judge the report, not the
    # exit status. Anything that is not a report is a tool failure.
    try:
        report = json.loads(result.stdout)
    except json.JSONDecodeError:
        fail(f"no JSON report was produced.\n{result.stderr.strip() or result.stdout.strip()}")
    if report.get("error"):
        fail(f"the scan did not complete: {report['error']}")
    if not report.get("reactDetected"):
        fail(f"no React project was found at {FRONTEND}")

    diagnostics = report.get("diagnostics", [])
    errors = [d for d in diagnostics if d.get("severity") == "error"]
    warnings = [d for d in diagnostics if d.get("severity") != "error"]
    for d in sorted(warnings, key=lambda d: (d["filePath"], d.get("line", 0))):
        print(f"warning: {d['filePath']}:{d.get('line', 0)} {d['rule']}: {d['title']}")
    if errors:
        lines = [f"{d['filePath']}:{d.get('line', 0)} {d['rule']}: {d['message']}" for d in errors]
        fail(f"{len(errors)} error(s) in installer/app/frontend:\n  " + "\n  ".join(lines))
    print(f"react-doctor passed: 0 errors, {len(warnings)} warning(s)")


if __name__ == "__main__":
    main()
