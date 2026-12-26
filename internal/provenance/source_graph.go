package provenance

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Package provenance implements the OwnedSourceGraph DAG and immutable
// FrozenIdentity checks modeled on fixed-installation provenance contracts.
// Every repository subsystem declares its explicit parent edges and directory
// commitment so cycles, unowned foreign roots, or stripped overlays fail closed.

const GraphSchemaVersion = "pitchlab.provenance-graph.v2"

var (
	ErrGraphCycleDetected   = errors.New("PROVENANCE_CYCLE_DETECTED: owned source graph must remain acyclic")
	ErrUnknownParentNode    = errors.New("PROVENANCE_UNKNOWN_PARENT: edge references undeclared owner node")
	ErrForeignPathDrift     = errors.New("PROVENANCE_FOREIGN_DRIFT: observed subsystem tree digest mismatches sealed provenance node")
	ErrGraphDigestMismatch  = errors.New("PROVENANCE_GRAPH_DIGEST_MISMATCH: merkle provenance root drifted from sealed baseline")
	ErrFrozenIdentityBroken = errors.New("FROZEN_IDENTITY_MISMATCH: runtime identity components drifted after owner open")
)

type SourceNode struct {
	ID         string   `json:"id"`
	OwnerRole  string   `json:"owner_role"`
	RootPath   string   `json:"root_path"`
	Parents    []string `json:"parents"`
	FileCount  int      `json:"file_count"`
	TreeSHA256 string   `json:"tree_sha256"`
	NodeSHA256 string   `json:"node_sha256"`
	Required   bool     `json:"required"`
}

type OwnedSourceGraph struct {
	SchemaVersion string       `json:"schema_version"`
	ReleaseVer    string       `json:"release_version"`
	GraphSHA256   string       `json:"graph_sha256"`
	Nodes         []SourceNode `json:"nodes"`
}

// ComputeDirectoryTreeDigest deterministically hashes all regular files under
// dirPath relative to repoRoot (sorted by forward-slash relative path).
func ComputeDirectoryTreeDigest(repoRoot, relRoot string) (digest string, count int, err error) {
	full := filepath.Join(repoRoot, filepath.FromSlash(relRoot))
	st, err := os.Stat(full)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	h.Write([]byte("pitchlab-prov-tree-v2|" + relRoot))
	if !st.IsDir() {
		raw, err := os.ReadFile(full)
		if err != nil {
			return "", 0, err
		}
		sum := sha256.Sum256(raw)
		h.Write([]byte("|" + relRoot + ":" + hex.EncodeToString(sum[:])))
		return hex.EncodeToString(h.Sum(nil)), 1, nil
	}
	var rels []string
	err = filepath.WalkDir(full, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		rel, err := filepath.Rel(repoRoot, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		// Exclude generated provenance-graph.json / sealed-manifest.json self-loops and Python bytecode caches.
		if strings.HasSuffix(rel, "provenance-graph.json") || strings.HasSuffix(rel, "sealed-manifest.json") || strings.HasSuffix(rel, "opaque-invariants.json") || strings.Contains(rel, "/__pycache__/") || strings.HasSuffix(rel, ".pyc") {
			return nil
		}
		rels = append(rels, rel)
		return nil
	})
	if err != nil {
		return "", 0, err
	}
	sort.Strings(rels)
	for _, rel := range rels {
		raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if err != nil {
			return "", 0, err
		}
		sum := sha256.Sum256(raw)
		h.Write([]byte("|" + rel + ":" + hex.EncodeToString(sum[:])))
	}
	return hex.EncodeToString(h.Sum(nil)), len(rels), nil
}

func ComputeNodeDigest(n SourceNode) string {
	parents := append([]string(nil), n.Parents...)
	sort.Strings(parents)
	h := sha256.New()
	h.Write([]byte("pitchlab-prov-node-v2|" + n.ID + "|" + n.OwnerRole + "|" + n.RootPath + "|" + n.TreeSHA256 + "|" + strings.Join(parents, ",")))
	return hex.EncodeToString(h.Sum(nil))
}

func ComputeGraphDigest(nodes []SourceNode) string {
	cp := append([]SourceNode(nil), nodes...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].ID < cp[j].ID })
	h := sha256.New()
	h.Write([]byte(GraphSchemaVersion + "|root"))
	for _, n := range cp {
		h.Write([]byte("|" + n.ID + ":" + n.NodeSHA256))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func LoadOwnedSourceGraph(path string) (*OwnedSourceGraph, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var g OwnedSourceGraph
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, err
	}
	if g.SchemaVersion != GraphSchemaVersion {
		return nil, fmt.Errorf("unexpected provenance graph schema: %q", g.SchemaVersion)
	}
	return &g, nil
}

// VerifyAcyclicAndPinned validates DAG acyclicity, parent edge existence,
// live disk SHA-256 of every owned subsystem, per-node SHA-256, and Merkle root.
func (g *OwnedSourceGraph) VerifyAcyclicAndPinned(repoRoot string) (string, error) {
	if g == nil || len(g.Nodes) == 0 {
		return "", ErrGraphDigestMismatch
	}
	byID := make(map[string]SourceNode, len(g.Nodes))
	for _, n := range g.Nodes {
		byID[n.ID] = n
	}
	// 1. Validate parent references & cycle freedom (3-color DFS).
	color := make(map[string]int, len(g.Nodes)) // 0=unvisited, 1=visiting, 2=done
	var dfs func(id string) error
	dfs = func(id string) error {
		color[id] = 1
		node := byID[id]
		for _, p := range node.Parents {
			if _, ok := byID[p]; !ok {
				return fmt.Errorf("%w: %s -> %s", ErrUnknownParentNode, id, p)
			}
			if color[p] == 1 {
				return fmt.Errorf("%w: %s -> %s", ErrGraphCycleDetected, id, p)
			}
			if color[p] == 0 {
				if err := dfs(p); err != nil {
					return err
				}
			}
		}
		color[id] = 2
		return nil
	}
	for _, n := range g.Nodes {
		if color[n.ID] == 0 {
			if err := dfs(n.ID); err != nil {
				return "", err
			}
		}
	}

	// 2. Verify live directory tree digest and node digest for every node.
	for _, n := range g.Nodes {
		treeSHA, cnt, err := ComputeDirectoryTreeDigest(repoRoot, n.RootPath)
		if err != nil {
			return "", fmt.Errorf("%w: node=%s path=%s: %v", ErrForeignPathDrift, n.ID, n.RootPath, err)
		}
		if cnt != n.FileCount || subtle.ConstantTimeCompare([]byte(treeSHA), []byte(strings.ToLower(n.TreeSHA256))) != 1 {
			return "", fmt.Errorf("%w: node=%s count=%d/%d", ErrForeignPathDrift, n.ID, cnt, n.FileCount)
		}
		wantNode := ComputeNodeDigest(n)
		if subtle.ConstantTimeCompare([]byte(wantNode), []byte(strings.ToLower(n.NodeSHA256))) != 1 {
			return "", fmt.Errorf("%w: node digest drift on %s", ErrGraphDigestMismatch, n.ID)
		}
	}

	// 3. Verify root Merkle digest.
	gotRoot := ComputeGraphDigest(g.Nodes)
	if subtle.ConstantTimeCompare([]byte(gotRoot), []byte(strings.ToLower(g.GraphSHA256))) != 1 {
		return "", ErrGraphDigestMismatch
	}
	return gotRoot, nil
}
