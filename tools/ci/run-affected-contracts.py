#!/usr/bin/env python3
"""Master Offline Qualification Runner: executes all Python surface/provenance
guards, CI self-tests, frontend surface check, Q-00 Go preflight, static vet,
and partitioned Go test groups with 100% package coverage.
"""

from __future__ import annotations

import pathlib
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]


def run_step(label: str, cmd: list[str]) -> None:
    print(f"==> [{label}] {' '.join(cmd)}")
    res = subprocess.run(cmd, cwd=ROOT)
    if res.returncode != 0:
        raise SystemExit(f"QUALIFICATION FAILED at step [{label}] (exit={res.returncode})")


def main() -> int:
    py = sys.executable
    run_step("ci:format-check", [py, "tools/ci/verify-current-product-formats.py"])
    run_step("ci:provenance-dag", [py, "tools/ci/verify-provenance.py"])
    run_step("ci:surface-guard", [py, "tools/ci/test-production-surface-guard.py"])
    run_step("ci:frontend-surface", [py, "tools/ci/verify-frontend-surface.py"])
    run_step("ci:self-tests", [py, "-m", "unittest", "discover", "-s", "tools/ci/tests", "-v"])
    run_step("go:preflight-q00", ["go", "run", "./cmd/server", "--preflight-only"])
    run_step("go:vet", ["go", "vet", "./..."])
    run_step("go:test-groups", [py, "tools/ci/run-go-test-groups.py"])
    print("ALL OFFLINE QUALIFICATION CONTRACTS PASSED!")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
