package defense

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// VerifierConfig supplies startup-owned sealed paths and replay budgets. None
// of these values is accepted from HTTP headers or account state.
type VerifierConfig struct {
	ExecutablePath  string
	ConfigPath      string
	DatabasePath    string
	StaticDir       string
	ManifestPath    string
	InvariantsPath  string
	IntegrityRounds int
	ReadbackRounds  int
	DigestRounds    int
}

type sealedInput struct {
	path           string
	role           string
	expectedSHA256 string
	size           int64
}

type readbackInput struct {
	path string
	role string
}

// RuntimeVerifier owns the sealed runtime inputs, sealed surface manifest
// pins, and per-request SHA-256 readback chain.
type RuntimeVerifier struct {
	inputs          []sealedInput
	readbacks       []readbackInput
	policySHA256    string
	surfaceSHA256   string
	integrityRounds int
	readbackRounds  int
	digestRounds    int
}

func resolvedConfigPath(explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return explicit
	}
	if env := strings.TrimSpace(os.Getenv("CONFIG_PATH")); env != "" {
		return env
	}
	if _, err := os.Stat("config.yaml"); err == nil {
		return "config.yaml"
	}
	return ""
}

func uniqueAbs(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(abs)
}

func sealFileCandidate(path, role string) (sealedInput, error) {
	abs := uniqueAbs(path)
	raw, err := os.ReadFile(abs)
	if err != nil {
		return sealedInput{}, fmt.Errorf("seal %s input: %w", role, err)
	}
	return sealedInput{
		path:           abs,
		role:           role,
		expectedSHA256: Hash(raw),
		size:           int64(len(raw)),
	}, nil
}

// NewRuntimeVerifier seals startup configuration, session secrets, contract
// manifests, and static surface metadata before admitting the first request.
func NewRuntimeVerifier(cfg VerifierConfig) (*RuntimeVerifier, error) {
	if cfg.IntegrityRounds <= 0 {
		cfg.IntegrityRounds = DefaultIntegrityRounds
	}
	if cfg.ReadbackRounds <= 0 {
		cfg.ReadbackRounds = DefaultReadbackRounds
	}
	if cfg.DigestRounds <= 0 {
		cfg.DigestRounds = DefaultDigestRounds
	}
	type candidate struct {
		path string
		role string
	}
	var candidates []candidate
	if p := resolvedConfigPath(cfg.ConfigPath); p != "" {
		candidates = append(candidates, candidate{path: p, role: "configuration"})
	}
	if strings.TrimSpace(cfg.ManifestPath) != "" {
		if _, err := os.Stat(cfg.ManifestPath); err == nil {
			candidates = append(candidates, candidate{path: cfg.ManifestPath, role: "sealed-manifest"})
		}
	}
	if strings.TrimSpace(cfg.InvariantsPath) != "" {
		if _, err := os.Stat(cfg.InvariantsPath); err == nil {
			candidates = append(candidates, candidate{path: cfg.InvariantsPath, role: "opaque-invariants"})
		}
	}
	if strings.TrimSpace(cfg.DatabasePath) != "" && cfg.DatabasePath != ":memory:" && !strings.HasPrefix(cfg.DatabasePath, "file:") {
		secretPath := filepath.Join(filepath.Dir(cfg.DatabasePath), ".jwt_secret")
		if _, err := os.Stat(secretPath); err == nil {
			candidates = append(candidates, candidate{path: secretPath, role: "session-secret"})
		}
	}
	// If no disk config/manifest is present (e.g. isolated unit test), seal executable metadata fallback.
	if len(candidates) == 0 && strings.TrimSpace(cfg.ExecutablePath) != "" {
		candidates = append(candidates, candidate{path: cfg.ExecutablePath, role: "executable"})
	}

	seen := map[string]bool{}
	v := &RuntimeVerifier{
		integrityRounds: cfg.IntegrityRounds,
		readbackRounds:  cfg.ReadbackRounds,
		digestRounds:    cfg.DigestRounds,
	}
	for _, c := range candidates {
		abs := uniqueAbs(c.path)
		if abs == "" || seen[abs] {
			continue
		}
		in, err := sealFileCandidate(abs, c.role)
		if err != nil {
			return nil, err
		}
		seen[abs] = true
		v.inputs = append(v.inputs, in)
	}
	sort.Slice(v.inputs, func(i, j int) bool { return v.inputs[i].path < v.inputs[j].path })

	if strings.TrimSpace(cfg.DatabasePath) != "" && cfg.DatabasePath != ":memory:" && !strings.HasPrefix(cfg.DatabasePath, "file:") {
		v.readbacks = append(v.readbacks, readbackInput{path: uniqueAbs(cfg.DatabasePath), role: "durable-sqlite-store"})
	} else {
		v.readbacks = append(v.readbacks, readbackInput{path: "", role: "ephemeral-store"})
	}

	// Compute sealed static surface digest if StaticDir exists.
	surfaceH := sha256.New()
	surfaceH.Write([]byte("pitchlab-surface-v2"))
	if strings.TrimSpace(cfg.StaticDir) != "" {
		if st, err := os.Stat(cfg.StaticDir); err == nil && st.IsDir() {
			var rels []string
			_ = filepath.WalkDir(cfg.StaticDir, func(p string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				if rel, err := filepath.Rel(cfg.StaticDir, p); err == nil {
					rels = append(rels, filepath.ToSlash(rel))
				}
				return nil
			})
			sort.Strings(rels)
			for _, rel := range rels {
				if raw, err := os.ReadFile(filepath.Join(cfg.StaticDir, filepath.FromSlash(rel))); err == nil {
					surfaceH.Write([]byte("|" + rel + ":" + Hash(raw)))
				}
			}
		}
	}
	v.surfaceSHA256 = hex.EncodeToString(surfaceH.Sum(nil))

	polH := sha256.New()
	polH.Write([]byte(Scope + "|" + strconv.Itoa(v.integrityRounds) + "|" + strconv.Itoa(v.readbackRounds) + "|" + strconv.Itoa(v.digestRounds) + "|" + v.surfaceSHA256))
	for _, in := range v.inputs {
		polH.Write([]byte("|" + in.role + ":" + in.expectedSHA256))
	}
	v.policySHA256 = hex.EncodeToString(polH.Sum(nil))
	return v, nil
}

func (v *RuntimeVerifier) PolicySHA256() string  { return v.policySHA256 }
func (v *RuntimeVerifier) SurfaceSHA256() string { return v.surfaceSHA256 }
func (v *RuntimeVerifier) InputCount() int       { return len(v.inputs) }

// Verify re-reads sealed runtime inputs and durable-store metadata, compares
// constant-time SHA-256 digests against boot-time seals, and computes the
// chained per-request attestation receipt.
func (v *RuntimeVerifier) Verify(ctx context.Context, method, target, remote, agent string, body []byte, now time.Time) (Attestation, error) {
	requestSHA := RequestDigest(method, target, remote, agent, body)
	runtimeHash := sha256.New()
	runtimeHash.Write([]byte(v.policySHA256))
	for round := 0; round < v.integrityRounds; round++ {
		if err := ctx.Err(); err != nil {
			return Attestation{}, err
		}
		for _, in := range v.inputs {
			raw, err := os.ReadFile(in.path)
			if err != nil {
				return Attestation{}, fmt.Errorf("%w: %s", ErrRuntimeUnavailable, in.role)
			}
			got := Hash(raw)
			if !ConstantTimeDigestEqual(got, in.expectedSHA256) {
				return Attestation{}, fmt.Errorf("%w: %s", ErrIntegrityMismatch, in.role)
			}
			runtimeHash.Write([]byte(got))
		}
	}

	readbackHash := sha256.New()
	for round := 0; round < v.readbackRounds; round++ {
		if err := ctx.Err(); err != nil {
			return Attestation{}, err
		}
		for _, r := range v.readbacks {
			if r.path == "" {
				readbackHash.Write([]byte("NO-DURABLE-STORE"))
				continue
			}
			st, err := os.Stat(r.path)
			if err != nil {
				if os.IsNotExist(err) {
					readbackHash.Write([]byte("ABSENT:" + r.role))
					continue
				}
				return Attestation{}, fmt.Errorf("%w: %s", ErrRuntimeUnavailable, r.role)
			}
			// Read durable SQLite header (page 1, 4096 bytes) + exact byte size for fast, genuine readback identity.
			f, err := os.Open(r.path)
			if err != nil {
				return Attestation{}, fmt.Errorf("%w: %s", ErrRuntimeUnavailable, r.role)
			}
			buf := make([]byte, 4096)
			n, _ := f.Read(buf)
			_ = f.Close()
			readbackHash.Write([]byte(Hash(buf[:n]) + "|" + strconv.FormatInt(st.Size(), 10)))
		}
	}

	runtimeSHA := hex.EncodeToString(runtimeHash.Sum(nil))
	readbackSHA := hex.EncodeToString(readbackHash.Sum(nil))
	chain := DigestChain(v.policySHA256+"|"+requestSHA, []byte(runtimeSHA+"|"+v.surfaceSHA256+"|"+readbackSHA), v.digestRounds)
	out := Attestation{
		Version:               Version,
		Scope:                 Scope,
		RequestSHA256:         requestSHA,
		PolicySHA256:          v.policySHA256,
		RuntimeSHA256:         runtimeSHA,
		SurfaceSHA256:         v.surfaceSHA256,
		DurableReadbackSHA256: readbackSHA,
		ChainSHA256:           chain,
		IntegrityRounds:       v.integrityRounds,
		ReadbackRounds:        v.readbackRounds,
		DigestRounds:          v.digestRounds,
		ObservedAtUTC:         now.UTC().Format(time.RFC3339Nano),
	}
	if !out.Valid() {
		return Attestation{}, ErrAttestationIncomplete
	}
	return out, nil
}
