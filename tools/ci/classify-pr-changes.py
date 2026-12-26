#!/usr/bin/env python3
"""Classify repository paths into strict ownership scopes (fail-closed)."""

from __future__ import annotations

import json
import sys

PREFIX_RULES = (
    ("contracts/ivkp/v1/", "contracts"),
    ("deploy/d00/", "deploy"),
    ("deploy/", "deploy"),
    ("dist/v007/", "v007_surface"),
    ("dist/teams/", "v007_surface"),
    ("edge/v007/", "v007_surface"),
    ("dist/", "frontend"),
    ("internal/defense/", "security"),
    ("internal/strictcodec/", "security"),
    ("internal/ledgerfence/", "security"),
    ("internal/auth/", "security"),
    ("internal/web/", "frontend"),
    ("internal/qualification/", "controlplane"),
    ("internal/provenance/", "controlplane"),
    ("internal/opsrelease/", "controlplane"),
    ("internal/admission/", "controlplane"),
    ("internal/controlplane/", "controlplane"),
    ("internal/cas/", "controlplane"),
    ("internal/policyeval/", "controlplane"),
    ("internal/dispatch/", "controlplane"),
    ("internal/clearing/", "service_core"),
    ("internal/exposure/", "service_core"),
    ("internal/quotebook/", "service_core"),
    ("internal/riskgate/", "service_core"),
    ("internal/stategraph/", "service_core"),
    ("internal/reconcile/", "service_core"),
    ("internal/providers/", "providers"),
    ("internal/api/", "service_core"),
    ("internal/service/", "service_core"),
    ("internal/db/", "service_core"),
    ("internal/quant/", "service_core"),
    ("internal/config/", "service_core"),
    ("cmd/server/", "service_core"),
    ("scripts/", "deploy"),
    ("tools/ci/", "ci_toolchain"),
    ("tools/", "frontend"),
    (".github/workflows/", "ci_toolchain"),
    ("docs/", "docs"),
)

EXACT_RULES = {
    "README.md": "docs",
    "MEDIA.md": "docs",
    "AGENTS.md": "docs",
    "CLAUDE.md": "docs",
    ".github/copilot-instructions.md": "ci_toolchain",
    "RELEASE_VERSION": "contracts",
    ".gitattributes": "contracts",
    ".gitignore": "ci_toolchain",
    "go.mod": "service_core",
    "go.sum": "service_core",
    "package.json": "frontend",
    "package-lock.json": "frontend",
}


def classify_paths(paths: list[str]) -> dict:
    scopes: set[str] = set()
    unclassified: list[str] = []
    for raw in paths:
        p = raw.strip().replace("\\", "/")
        if not p:
            continue
        if p in EXACT_RULES:
            scopes.add(EXACT_RULES[p])
            continue
        matched = False
        for pref, sc in PREFIX_RULES:
            if p.startswith(pref):
                scopes.add(sc)
                matched = True
                break
        if not matched:
            unclassified.append(p)
    return {
        "scopes": sorted(scopes),
        "unclassified": sorted(unclassified),
        "ok": len(unclassified) == 0,
    }


def main() -> int:
    paths = [a for a in sys.argv[1:] if a.strip()]
    res = classify_paths(paths)
    print(json.dumps(res, indent=2))
    return 0 if res["ok"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
