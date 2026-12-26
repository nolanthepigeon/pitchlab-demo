package provenance

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOwnedSourceGraphRejectsCyclesAndForeignDrift(t *testing.T) {
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "a"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tmp, "b"), 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(tmp, "a", "x.txt"), []byte("alpha"), 0644)
	_ = os.WriteFile(filepath.Join(tmp, "b", "y.txt"), []byte("beta"), 0644)

	shaA, cntA, err := ComputeDirectoryTreeDigest(tmp, "a")
	if err != nil {
		t.Fatal(err)
	}
	shaB, cntB, err := ComputeDirectoryTreeDigest(tmp, "b")
	if err != nil {
		t.Fatal(err)
	}
	nA := SourceNode{ID: "node.a", OwnerRole: "core", RootPath: "a", FileCount: cntA, TreeSHA256: shaA, Required: true}
	nA.NodeSHA256 = ComputeNodeDigest(nA)
	nB := SourceNode{ID: "node.b", OwnerRole: "overlay", RootPath: "b", Parents: []string{"node.a"}, FileCount: cntB, TreeSHA256: shaB, Required: true}
	nB.NodeSHA256 = ComputeNodeDigest(nB)

	g := &OwnedSourceGraph{
		SchemaVersion: GraphSchemaVersion,
		ReleaseVer:    "test",
		Nodes:         []SourceNode{nA, nB},
	}
	g.GraphSHA256 = ComputeGraphDigest(g.Nodes)

	if _, err := g.VerifyAcyclicAndPinned(tmp); err != nil {
		t.Fatalf("valid provenance graph rejected: %v", err)
	}

	// Introduce cycle: node.a -> node.b -> node.a
	gCycle := *g
	nAC := nA
	nAC.Parents = []string{"node.b"}
	gCycle.Nodes = []SourceNode{nAC, nB}
	if _, err := gCycle.VerifyAcyclicAndPinned(tmp); !errors.Is(err, ErrGraphCycleDetected) {
		t.Fatalf("expected cycle rejection, got %v", err)
	}

	// Introduce foreign file drift in b/
	_ = os.WriteFile(filepath.Join(tmp, "b", "foreign.txt"), []byte("unowned"), 0644)
	if _, err := g.VerifyAcyclicAndPinned(tmp); !errors.Is(err, ErrForeignPathDrift) {
		t.Fatalf("expected foreign drift error, got %v", err)
	}
}

func TestFrozenIdentityDetectsConstituentDrift(t *testing.T) {
	fi := FreezeIdentity(FrozenIdentity{
		ReleaseVersion:     "2026.12.26-qualified.v2",
		BinarySHA256:       strings.Repeat("1", 64),
		ManifestRootSHA256: strings.Repeat("2", 64),
		V007SurfaceSHA256:  strings.Repeat("3", 64),
		ProvenanceSHA256:   strings.Repeat("4", 64),
		ProviderPolicySHA:  strings.Repeat("5", 64),
		SchemaDigestSHA256: strings.Repeat("6", 64),
		BundleProofSHA256:  strings.Repeat("7", 64),
	})
	if err := fi.VerifySelf(); err != nil {
		t.Fatalf("valid frozen identity rejected: %v", err)
	}
	fi.V007SurfaceSHA256 = strings.Repeat("f", 64)
	if err := fi.VerifySelf(); !errors.Is(err, ErrFrozenIdentityBroken) {
		t.Fatalf("drifted frozen identity must fail closed, got %v", err)
	}
}
