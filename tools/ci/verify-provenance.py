#!/usr/bin/env python3
"""Offline Provenance DAG & Sealed Surface Verifier (IVKP-v1 / Q-00).

Validates acyclicity, exact file counts, per-subsystem SHA-256 tree digests,
and Merkle root commitments in contracts/ivkp/v1/provenance-graph.json against
the live repository working tree. Fails closed on any drift or foreign file.
"""

from __future__ import annotations

import hashlib
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
GRAPH_PATH = ROOT / "contracts" / "ivkp" / "v1" / "provenance-graph.json"
MANIFEST_PATH = ROOT / "contracts" / "ivkp" / "v1" / "sealed-manifest.json"
EXCLUDED_SUFFIXES = ("provenance-graph.json", "sealed-manifest.json", "opaque-invariants.json", ".pyc")


def compute_dir_tree(rel_root: str) -> tuple[str, int]:
    full = ROOT / pathlib.Path(rel_root)
    if not full.exists():
        raise RuntimeError(f"PROVENANCE_MISSING_ROOT: {rel_root}")
    h = hashlib.sha256(f"pitchlab-prov-tree-v2|{rel_root}".encode("utf-8"))
    if full.is_file():
        digest = hashlib.sha256(full.read_bytes()).hexdigest()
        h.update(f"|{rel_root}:{digest}".encode("utf-8"))
        return h.hexdigest(), 1
    rels: list[str] = []
    for p in full.rglob("*"):
        if not p.is_file():
            continue
        rel = p.relative_to(ROOT).as_posix()
        if "/__pycache__/" in rel or any(rel.endswith(s) for s in EXCLUDED_SUFFIXES):
            continue
        rels.append(rel)
    rels.sort()
    for rel in rels:
        digest = hashlib.sha256((ROOT / rel).read_bytes()).hexdigest()
        h.update(f"|{rel}:{digest}".encode("utf-8"))
    return h.hexdigest(), len(rels)


def main() -> int:
    graph = json.loads(GRAPH_PATH.read_text(encoding="utf-8"))
    if graph.get("schema_version") != "pitchlab.provenance-graph.v2":
        print("FAIL: unexpected provenance schema version", file=sys.stderr)
        return 1
    nodes = graph.get("nodes", [])
    by_id = {n["id"]: n for n in nodes}
    if not nodes:
        print("FAIL: empty provenance graph", file=sys.stderr)
        return 1

    # 3-color cycle check
    color: dict[str, int] = {}

    def dfs(nid: str) -> None:
        color[nid] = 1
        for parent in by_id[nid].get("parents", []):
            if parent not in by_id:
                raise RuntimeError(f"PROVENANCE_UNKNOWN_PARENT: {nid} -> {parent}")
            if color.get(parent, 0) == 1:
                raise RuntimeError(f"PROVENANCE_CYCLE_DETECTED: {nid} -> {parent}")
            if color.get(parent, 0) == 0:
                dfs(parent)
        color[nid] = 2

    for n in nodes:
        if color.get(n["id"], 0) == 0:
            dfs(n["id"])

    for n in nodes:
        tree_sha, cnt = compute_dir_tree(n["root_path"])
        if cnt != n["file_count"] or tree_sha != n["tree_sha256"]:
            print(
                f"FAIL: provenance drift on {n['id']} ({n['root_path']}): "
                f"count={cnt}/{n['file_count']} sha={tree_sha[:16]}/{n['tree_sha256'][:16]}",
                file=sys.stderr,
            )
            return 1
        parents = ",".join(sorted(n.get("parents", [])))
        want_node = hashlib.sha256(
            f"pitchlab-prov-node-v2|{n['id']}|{n['owner_role']}|{n['root_path']}|{n['tree_sha256']}|{parents}".encode("utf-8")
        ).hexdigest()
        if want_node != n["node_sha256"]:
            print(f"FAIL: node_sha256 mismatch on {n['id']}", file=sys.stderr)
            return 1

    root_h = hashlib.sha256(b"pitchlab.provenance-graph.v2|root")
    for n in sorted(nodes, key=lambda x: x["id"]):
        root_h.update(f"|{n['id']}:{n['node_sha256']}".encode("utf-8"))
    if root_h.hexdigest() != graph["graph_sha256"]:
        print("FAIL: provenance graph_sha256 root mismatch", file=sys.stderr)
        return 1

    manifest = json.loads(MANIFEST_PATH.read_text(encoding="utf-8"))
    for entry in manifest["entries"]:
        p = ROOT / entry["path"]
        if not p.is_file():
            print(f"FAIL: missing sealed manifest entry {entry['path']}", file=sys.stderr)
            return 1
        raw = p.read_bytes()
        if len(raw) != entry["bytes"] or hashlib.sha256(raw).hexdigest() != entry["sha256"]:
            print(f"FAIL: sealed manifest drift on {entry['path']}", file=sys.stderr)
            return 1

    print(
        f"OK: provenance DAG ({len(nodes)} nodes, root={graph['graph_sha256'][:16]}) "
        f"& sealed manifest ({manifest['sealed_file_count']} files) verified"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
