#!/usr/bin/env python3
"""Production Surface Guard: enforces V007 surface binding, zero stray artifacts,
and fail-closed provider ingress hygiene across the repository.
"""

from __future__ import annotations

import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
FORBIDDEN_UPSTREAM_HOSTS = (
    "webapi.sporttery.cn",
    "trade.500.com",
    "live.500.com",
    "api-sports.io",
)


def main() -> int:
    # 1. Zero stray .FullName or obfuscation markers
    strays = list(ROOT.rglob("*.FullName"))
    if strays:
        print(f"FAIL: forbidden stray artifacts: {strays[:5]}", file=sys.stderr)
        return 1

    for go_file in (ROOT / "internal").rglob("*.go"):
        txt = go_file.read_text(encoding="utf-8")
        if re.search(r"// zz[0-9a-f]{8}", txt):
            print(f"FAIL: non-canonical dead-code marker in {go_file}", file=sys.stderr)
            return 1

    # 2. Zero cleartext upstream scraper hosts in internal/providers or internal/config
    for folder in ("providers", "config"):
        for p in (ROOT / "internal" / folder).rglob("*.go"):
            txt = p.read_text(encoding="utf-8")
            for host in FORBIDDEN_UPSTREAM_HOSTS:
                if host in txt:
                    print(f"FAIL: cleartext upstream host {host!r} leaked in {p.name}", file=sys.stderr)
                    return 1

    # 3. V007 integrated surface invariants
    idx_html = (ROOT / "dist" / "index.html").read_text(encoding="utf-8")
    if "v007/portrait.css" not in idx_html:
        print("FAIL: dist/index.html missing required v007/portrait.css binding", file=sys.stderr)
        return 1
    for req in (
        "dist/v007/portrait.css",
        "edge/v007/_worker.js",
        "edge/v007/SHA256SUMS",
        "edge/v007/published.json",
        "edge/v007/wrangler.jsonc",
    ):
        if not (ROOT / req).is_file():
            print(f"FAIL: required V007 surface member missing: {req}", file=sys.stderr)
            return 1
    crests = list((ROOT / "dist" / "teams").glob("*.png"))
    if len(crests) < 130:
        print(f"FAIL: V007 team crest surface incomplete ({len(crests)} < 130)", file=sys.stderr)
        return 1

    print(f"OK: production surface guard passed (v007 crests={len(crests)}, zero leaks, zero strays)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
