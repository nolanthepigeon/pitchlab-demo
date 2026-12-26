#!/usr/bin/env python3
"""Summarize Go package partition coverage for CI job logs and audit summaries."""

from __future__ import annotations

import json
import pathlib
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
GROUPS_PATH = ROOT / "tools" / "ci" / "go-test-groups.json"


def main() -> int:
    cfg = json.loads(GROUPS_PATH.read_text(encoding="utf-8"))
    out = subprocess.check_output(["go", "list", "./..."], cwd=ROOT, text=True)
    live = sorted(ln.strip() for ln in out.splitlines() if ln.strip())
    summary = {
        "schema_version": cfg.get("schema_version"),
        "live_package_count": len(live),
        "groups": {k: len(v["packages"]) for k, v in cfg["groups"].items()},
    }
    print(json.dumps(summary, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
