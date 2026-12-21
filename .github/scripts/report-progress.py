#!/usr/bin/env python3
"""Pass a command's output through while reporting how far its workflow step has got.

GitHub only says a step is queued, running or finished. Setup shows a percentage, so
the long steps pipe their output through this script. It publishes
builds/<run id>/<arch>.progress to R2 ({"step": ..., "fraction": 0..1}), which setup
reads while it waits. The fraction is a share of that one step: setup owns how much
of the whole run the step is worth.

usage: command 2>&1 | report-progress.py <percent|aws|iso> <step name> <arch>
"""
import json
import os
import re
import subprocess
import sys
import time

mode, step, arch = sys.argv[1:4]
bucket, endpoint = os.environ["R2_BUCKET"], os.environ["R2_ENDPOINT"]
key = f"builds/{os.environ['GITHUB_RUN_ID']}/{arch}.progress"
sent_at, sent = 0.0, -1.0


def report(fraction):
    """Publish at most every 3s and only for a real change; a lost update is harmless."""
    global sent_at, sent
    fraction = max(0.0, min(1.0, fraction))
    now = time.time()
    if fraction < sent + 0.01 or (now - sent_at < 3 and fraction < 1):
        return
    sent_at, sent = now, fraction
    subprocess.run(
        ["aws", "s3", "cp", "-", f"s3://{bucket}/{key}", "--endpoint-url", endpoint],
        input=json.dumps({"step": step, "fraction": round(fraction, 4)}).encode(),
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False,
    )


PERCENT = re.compile(r"(\d+(?:\.\d+)?)%")
AWS = re.compile(r"Completed ([\d.]+) (Bytes|KiB|MiB|GiB|TiB)/([\d.]+) (Bytes|KiB|MiB|GiB|TiB)")
XORRISO = re.compile(r"Writing:\s+\d+s\s+(\d+(?:\.\d+)?)%")
UNITS = {"Bytes": 1, "KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30, "TiB": 1 << 40}
# The ISO build has no overall counter, so its phases are checkpoints and the one
# phase that does report (xorriso writing the image) fills the stretch after them.
PHASES = [("Extracting base ISO", 0.05), ("injecting role selector", 0.30), ("Rebuilding ISO image", 0.45), ("Restamping ISO checksum", 0.97)]


def parse(segment):
    if mode == "percent":
        found = PERCENT.findall(segment)
        return float(found[-1]) / 100 if found else None
    if mode == "aws":
        m = AWS.search(segment)
        return float(m[1]) * UNITS[m[2]] / (float(m[3]) * UNITS[m[4]]) if m else None
    if mode == "iso":
        m = XORRISO.search(segment)
        if m:
            return 0.45 + 0.5 * float(m[1]) / 100
        for text, f in PHASES:
            if text in segment:
                return f
    return None


pending = ""
while True:
    chunk = os.read(0, 4096)
    if not chunk:
        break
    sys.stdout.buffer.write(chunk)
    sys.stdout.buffer.flush()
    pending += chunk.decode("utf-8", "replace")
    *segments, pending = re.split(r"[\r\n]", pending)
    for segment in segments:
        value = parse(segment)
        if value is not None:
            report(value)
report(1.0)
