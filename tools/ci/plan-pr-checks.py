#!/usr/bin/env python3
"""Plan mandatory CI check lanes from classified repository change scopes."""

from __future__ import annotations

import importlib.util
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent


def load_classifier():
    spec = importlib.util.spec_from_file_location("classify_pr_changes", HERE / "classify-pr-changes.py")
    mod = importlib.util.module_from_spec(spec)
    assert spec and spec.loader
    spec.loader.exec_module(mod)
    return mod


ESCALATE_ALL_SCOPES = {"contracts", "security", "controlplane", "v007_surface", "ci_toolchain", "deploy"}


def plan_checks(paths: list[str]) -> dict:
    cls = load_classifier().classify_paths(paths)
    if not cls["ok"]:
        return {"ok": False, "reason": "UNCLASSIFIED_PATHS_BLOCKED", **cls}
    scopes = set(cls["scopes"])
    full_qual = bool(scopes & ESCALATE_ALL_SCOPES) or not scopes
    go_groups: set[str] = set()
    if full_qual:
        go_groups.update(["contracts", "controlplane", "security", "relay_mesh", "data_and_quant", "api_and_service", "release"])
    else:
        if "service_core" in scopes:
            go_groups.update(["api_and_service", "relay_mesh", "data_and_quant", "security", "contracts"])
        if "providers" in scopes:
            go_groups.update(["data_and_quant", "contracts"])
        if "frontend" in scopes:
            go_groups.update(["contracts", "security"])
    return {
        "ok": True,
        "scopes": sorted(scopes),
        "full_qualification_required": full_qual,
        "run_python_guards": True,
        "run_frontend_surface": full_qual or ("frontend" in scopes) or ("v007_surface" in scopes),
        "go_test_groups": sorted(go_groups),
    }


def main() -> int:
    res = plan_checks(sys.argv[1:])
    print(json.dumps(res, indent=2))
    return 0 if res["ok"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
