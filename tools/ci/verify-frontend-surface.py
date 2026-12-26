#!/usr/bin/env python3
"""Verify frontend request-envelope wiring, V007 surface bindings, and build readback contract."""

from __future__ import annotations

import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]


def main() -> int:
    api_js = (ROOT / "dist" / "api.js").read_text(encoding="utf-8")
    engine_js = (ROOT / "dist" / "engine.js").read_text(encoding="utf-8")
    index_html = (ROOT / "dist" / "index.html").read_text(encoding="utf-8")
    build_mjs = (ROOT / "tools" / "build-deploy.mjs").read_text(encoding="utf-8")

    checks = [
        ("dist/api.js", "setEnvelopeProvider", api_js),
        ("dist/api.js", "X-PitchLab-Execution-Epoch", api_js),
        ("dist/api.js", "X-PitchLab-Route-Token", api_js),
        ("dist/engine.js", "API.setEnvelopeProvider", engine_js),
        ("dist/engine.js", "X-PitchLab-Expected-State", engine_js),
        ("dist/engine.js", "X-PitchLab-Execution-Epoch", engine_js),
        ("dist/engine.js", "X-PitchLab-Route-Token", engine_js),
        ("dist/engine.js", "X-PitchLab-Client-Envelope", engine_js),
        ("dist/engine.js", "pitchlab-client-envelope-v5|", engine_js),
        ("dist/index.html", "v007/portrait.css", index_html),
        ("tools/build-deploy.mjs", "pitchlab.surface-readback.v3", build_mjs),
        ("tools/build-deploy.mjs", "surface-readback.json", build_mjs),
    ]
    for path_label, token, content in checks:
        if token not in content:
            print(f"FAIL: {path_label} missing required surface binding {token!r}", file=sys.stderr)
            return 1

    print(f"OK: frontend surface & client request-envelope contract verified ({len(checks)} invariants)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
