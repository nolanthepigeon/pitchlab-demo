package ivkp_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"pitchlab/deploy/d00"
	"pitchlab/internal/admission"
	"pitchlab/internal/defense"
	"pitchlab/internal/ledgerfence"
	"pitchlab/internal/opsrelease"
	"pitchlab/internal/provenance"
	"pitchlab/internal/providers"
	"pitchlab/internal/qualification"
	"pitchlab/internal/quant"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return abs
}

func fileSHA256(t *testing.T, p string) string {
	t.Helper()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func TestSealedManifestBundleProofAndProvenanceDAG(t *testing.T) {
	root := repoRoot(t)
	manifestPath := filepath.Join(root, "contracts", "ivkp", "v1", "sealed-manifest.json")
	proof, m, err := opsrelease.VerifyAndMintProof(context.Background(), root, manifestPath)
	if err != nil {
		t.Fatalf("mint bundle proof failed: %v", err)
	}
	if err := opsrelease.RecheckInstalledBundleProof(context.Background(), root, m, proof); err != nil {
		t.Fatalf("recheck installed bundle proof failed: %v", err)
	}
	if m.SealedFileCount < 280 {
		t.Fatalf("expected >=280 sealed artifacts, got %d", m.SealedFileCount)
	}

	graphPath := filepath.Join(root, "contracts", "ivkp", "v1", "provenance-graph.json")
	g, err := provenance.LoadOwnedSourceGraph(graphPath)
	if err != nil {
		t.Fatalf("load provenance graph: %v", err)
	}
	if len(g.Nodes) < 29 {
		t.Fatalf("expected >=29 provenance nodes, got %d", len(g.Nodes))
	}
	if _, err := g.VerifyAcyclicAndPinned(root); err != nil {
		t.Fatalf("provenance DAG verification failed: %v", err)
	}

	pinned := make(map[string]string, len(m.Entries))
	v007Count := 0
	for _, e := range m.Entries {
		pinned[e.Path] = e.Group
		if e.Group == "v007" {
			v007Count++
		}
	}
	if v007Count < 240 {
		t.Fatalf("V007 integrated surface incomplete: pinned=%d", v007Count)
	}
	for _, req := range []string{
		"RELEASE_VERSION",
		"dist/index.html",
		"dist/api.js",
		"dist/engine.js",
		"dist/v007/portrait.css",
		"dist/v007/profile.js",
		"dist/v007/packages.js",
		"dist/v007/my_account.js",
		"dist/v007/ticker.js",
		"edge/v007/_worker.js",
		"edge/v007/SHA256SUMS",
		"edge/v007/published.json",
		"edge/v007/wrangler.jsonc",
		"deploy/Caddyfile",
		"deploy/config.example.yaml",
		"deploy/install.sh",
		"tools/build-deploy.mjs",
		"tools/ci/go-test-groups.json",
		"tools/ci/classify-pr-changes.py",
		"tools/ci/plan-pr-checks.py",
		"tools/ci/run-go-test-groups.py",
		"tools/ci/summarize-go-packages.py",
		"tools/ci/verify-provenance.py",
		"tools/ci/verify-current-product-formats.py",
		"tools/ci/test-production-surface-guard.py",
		"tools/ci/verify-frontend-surface.py",
		"tools/ci/run-affected-contracts.py",
		".github/workflows/full-offline-qualification.yml",
		".github/workflows/ivkp-surface-contract.yml",
		".github/workflows/ci-change-scope.yml",
		".github/workflows/pr-affected.yml",
		".github/workflows/i01-control-plane.yml",
		".github/workflows/admin-frontend.yml",
	} {
		if _, ok := pinned[req]; !ok {
			t.Fatalf("required artifact missing from sealed manifest: %s", req)
		}
	}
}

func TestThirtyFiveOpaqueInvariantCommitmentsAgainstLiveRepository(t *testing.T) {
	root := repoRoot(t)
	m, err := qualification.LoadSealedManifest(filepath.Join(root, "contracts", "ivkp", "v1", "sealed-manifest.json"))
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	rootSHA, v007SHA, err := m.VerifyTree(root)
	if err != nil {
		t.Fatalf("verify tree: %v", err)
	}
	g, err := provenance.LoadOwnedSourceGraph(filepath.Join(root, "contracts", "ivkp", "v1", "provenance-graph.json"))
	if err != nil {
		t.Fatalf("load provenance graph: %v", err)
	}
	graphSHA, err := g.VerifyAcyclicAndPinned(root)
	if err != nil {
		t.Fatalf("verify provenance graph: %v", err)
	}
	tbl, err := qualification.LoadOpaqueCommitmentTable(filepath.Join(root, "contracts", "ivkp", "v1", "opaque-invariants.json"))
	if err != nil {
		t.Fatalf("load opaque commitment table: %v", err)
	}
	if len(tbl.Commitments) != 35 {
		t.Fatalf("expected 35 opaque commitments, got %d", len(tbl.Commitments))
	}

	classify := func(method, path string) string {
		sc, restricted := defense.RequiredScope(method, path)
		if !restricted {
			return method + ":" + path + "=>core.whitelisted"
		}
		return method + ":" + path + "=>" + sc
	}
	routeMatrix := strings.Join([]string{
		classify("POST", "/api/agent/chat"),
		classify("POST", "/api/plans/evaluate"),
		classify("POST", "/api/admin/sync"),
		classify("POST", "/api/admin/config"),
		classify("POST", "/api/admin/matches/5/result"),
		classify("POST", "/api/admin/llm/test"),
		classify("POST", "/api/unknown/mutate"),
		classify("GET", "/api/health"),
	}, "|")

	nodeSHA := map[string]string{}
	for _, n := range g.Nodes {
		nodeSHA[n.ID] = n.NodeSHA256
	}

	relVerRaw, err := os.ReadFile(filepath.Join(root, "RELEASE_VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	relVer := strings.TrimSpace(string(relVerRaw))

	calSHA, err := quant.VerifyCalibrationSeal()
	if err != nil {
		t.Fatalf("verify quant calibration seal: %v", err)
	}
	promptSHA, err := providers.VerifyPromptSeal()
	if err != nil {
		t.Fatalf("verify editorial prompt seal: %v", err)
	}
	observed := map[string]string{
		"inv.01.root.tree":          rootSHA,
		"inv.02.v007.tree":          v007SHA,
		"inv.03.frontend.tree":      m.FrontendSHA256,
		"inv.04.deploy.tree":        m.DeploySHA256,
		"inv.05.v007.portrait":      fileSHA256(t, filepath.Join(root, "dist", "index.html")) + "|" + fileSHA256(t, filepath.Join(root, "dist", "v007", "portrait.css")),
		"inv.06.v007.edge":          fileSHA256(t, filepath.Join(root, "edge", "v007", "SHA256SUMS")) + "|" + fileSHA256(t, filepath.Join(root, "edge", "v007", "published.json")),
		"inv.07.provider.policy":    providers.IngressPolicyDigest(),
		"inv.08.defense.routes":     routeMatrix,
		"inv.09.release.version":    relVer,
		"inv.10.provenance.root":    graphSHA,
		"inv.11.node.defense":       nodeSHA["pkg.defense"],
		"inv.12.node.qualification": nodeSHA["pkg.qualification"],
		"inv.13.node.provenance":    nodeSHA["pkg.provenance"],
		"inv.14.node.opsrelease":    nodeSHA["pkg.opsrelease"],
		"inv.15.node.admission":     nodeSHA["pkg.admission"],
		"inv.16.node.controlplane":  nodeSHA["pkg.controlplane"],
		"inv.17.node.ledgerfence":   nodeSHA["pkg.ledgerfence"],
		"inv.18.node.strictcodec":   nodeSHA["pkg.strictcodec"],
		"inv.19.node.cas":           nodeSHA["pkg.cas"],
		"inv.20.node.d00":           nodeSHA["pkg.deploy.d00"],
		"inv.21.node.v007.edge":     nodeSHA["surface.v007.edge"],
		"inv.22.ci.toolchain":       nodeSHA["tools.ci"],
		"inv.23.admission.contract": strconv.Itoa(admission.CurrentSchemaVersion) + "|" + admission.CurrentFormatVersion + "|" + string(d00.OpUpdate),
		"inv.24.ledger.fence":       ledgerfence.ComplianceScopeValue + "|" + ledgerfence.MandatoryDisclaimerVersion,
		"inv.25.node.db":            nodeSHA["pkg.db"],
		"inv.26.node.web":           nodeSHA["pkg.web"],
		"inv.27.frontend.envelope":  fileSHA256(t, filepath.Join(root, "dist", "api.js")) + "|" + fileSHA256(t, filepath.Join(root, "dist", "engine.js")),
		"inv.28.quant.weights":      calSHA,
		"inv.29.llm.prompts":        promptSHA,
		"inv.30.node.quant":         nodeSHA["pkg.quant"],
		"inv.31.node.auth":          nodeSHA["pkg.auth"],
		"inv.32.node.policyeval":    nodeSHA["pkg.policyeval"],
		"inv.33.node.dispatch":      nodeSHA["pkg.dispatch"],
		"inv.34.node.reconcile":     nodeSHA["pkg.reconcile"],
		"inv.35.node.clearing":      nodeSHA["pkg.clearing"],
	}
	if err := tbl.VerifyObserved(observed); err != nil {
		t.Fatalf("opaque commitment verification failed: %v", err)
	}

	verdict := qualification.EvaluatePreflight(qualification.PreflightObservation{
		Surface:               qualification.SurfaceGoAndV007Overlay,
		HasSealedManifest:     true,
		HasOpaqueCommitments:  true,
		ManifestVerified:      true,
		V007OverlayVerified:   true,
		OpaqueInvariantsValid: true,
		ProviderPolicySealed:  len(providers.IngressPolicyDigest()) == 64,
	})
	if !verdict.Admitted || verdict.Decision != qualification.DecisionQualified {
		t.Fatalf("Q-00 preflight failed on live repository: %+v", verdict)
	}
}

func TestFrontendIndexBindsV007PortraitSurface(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "dist", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "v007/portrait.css") {
		t.Fatal("dist/index.html must retain the integrated v007/portrait.css binding")
	}
}
