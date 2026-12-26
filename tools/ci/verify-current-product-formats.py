#!/usr/bin/env python3
"""Verify current product contract formats and opaque SHA-256 commitment table."""

from __future__ import annotations

import hashlib
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
CONTRACTS = ROOT / "contracts" / "ivkp" / "v1"


def main() -> int:
    rel_ver = (ROOT / "RELEASE_VERSION").read_text(encoding="utf-8").strip()
    if not rel_ver.startswith("2026.12.26-qualified."):
        print(f"FAIL: unexpected RELEASE_VERSION {rel_ver!r}", file=sys.stderr)
        return 1

    manifest = json.loads((CONTRACTS / "sealed-manifest.json").read_text(encoding="utf-8"))
    if manifest.get("schema_version") != "pitchlab.sealed-manifest.v1":
        print("FAIL: bad sealed-manifest schema_version", file=sys.stderr)
        return 1
    if manifest.get("release_version") != rel_ver:
        print("FAIL: manifest release_version mismatch", file=sys.stderr)
        return 1

    vectors = json.loads((CONTRACTS / "vectors" / "raw-json-negatives.json").read_text(encoding="utf-8"))
    if vectors.get("schema_version") != "pitchlab.ivkp.raw-json-negatives.v1" or len(vectors.get("cases", [])) < 8:
        print("FAIL: incomplete negative JSON qualification vectors", file=sys.stderr)
        return 1

    opaque = json.loads((CONTRACTS / "opaque-invariants.json").read_text(encoding="utf-8"))
    if opaque.get("schema_version") != "pitchlab.opaque-invariants.v1":
        print("FAIL: bad opaque-invariants schema_version", file=sys.stderr)
        return 1
    commits = opaque.get("commitments", [])
    if len(commits) < 24:
        print(f"FAIL: expected >=24 opaque commitments, got {len(commits)}", file=sys.stderr)
        return 1

    # Verify table_digest and ensure zero cleartext target fields exist in opaque-invariants.json
    th = hashlib.sha256(b"pitchlab.opaque-invariants.v1|table")
    allowed_keys = {"id", "scope", "domain_salt", "expected_sha256"}
    for c in sorted(commits, key=lambda x: x["id"]):
        if set(c.keys()) != allowed_keys:
            print(f"FAIL: non-canonical keys in commitment {c.get('id')}: {set(c.keys())}", file=sys.stderr)
            return 1
        if len(c["expected_sha256"]) != 64:
            print(f"FAIL: invalid sha256 length in {c['id']}", file=sys.stderr)
            return 1
        th.update(f"|{c['id']}:{c['scope']}:{c['domain_salt']}:{c['expected_sha256']}".encode("utf-8"))
    if th.hexdigest() != opaque.get("table_digest"):
        print("FAIL: opaque-invariants table_digest mismatch", file=sys.stderr)
        return 1

    print(
        f"OK: current product formats qualified (release={rel_ver}, "
        f"opaque_commitments={len(commits)}, vectors={len(vectors['cases'])})"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
