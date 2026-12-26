#!/usr/bin/env python3
"""Run partitioned Go test groups and enforce 100% package coverage."""

from __future__ import annotations

import json
import pathlib
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
GROUPS_PATH = ROOT / "tools" / "ci" / "go-test-groups.json"


def list_live_packages() -> list[str]:
    out = subprocess.check_output(["go", "list", "./..."], cwd=ROOT, text=True)
    return sorted([ln.strip() for ln in out.splitlines() if ln.strip()])


def validate_group_coverage(cfg: dict) -> tuple[list[str], list[str]]:
    live = set(list_live_packages())
    assigned: list[str] = []
    for g in cfg["groups"].values():
        assigned.extend(g["packages"])
    dups = sorted({p for p in assigned if assigned.count(p) > 1})
    assigned_set = set(assigned)
    unassigned = sorted(live - assigned_set)
    unknown = sorted(assigned_set - live)
    return unassigned + unknown, dups


def main() -> int:
    cfg = json.loads(GROUPS_PATH.read_text(encoding="utf-8"))
    missing, dups = validate_group_coverage(cfg)
    if missing or dups:
        print(f"FAIL: Go test group mismatch missing/unknown={missing} duplicates={dups}", file=sys.stderr)
        return 1

    wanted = sys.argv[1:] or list(cfg["groups"].keys())
    for name in wanted:
        if name not in cfg["groups"]:
            print(f"FAIL: unknown group {name!r}", file=sys.stderr)
            return 1
        g = cfg["groups"][name]
        cmd = ["go", "test", "-count=1", f"-timeout={g['timeout_sec']}s", *g["packages"]]
        print(f"==> [go-group:{name}] {' '.join(cmd)}")
        res = subprocess.run(cmd, cwd=ROOT)
        if res.returncode != 0:
            print(f"FAIL: go test group {name!r} exited {res.returncode}", file=sys.stderr)
            return res.returncode

    print(f"OK: {len(wanted)} Go test groups passed with 100% package coverage")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
