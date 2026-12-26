package web

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// CoreSurfaceFiles enumerates the frontend entrypoints whose byte digests are
// folded into the runtime parameter derivation and frame-sealing key.
var CoreSurfaceFiles = []string{
	"index.html",
	"api.js",
	"engine.js",
	"main.js",
	"v007/portrait.css",
}

// ResolveLiveSurfaceFS selects the active static surface filesystem for runtime
// key derivation (explicit staticDir -> workspace dist/ -> embedded dist_prod).
func ResolveLiveSurfaceFS(staticDir string) fs.FS {
	if dir := strings.TrimSpace(staticDir); dir != "" {
		return os.DirFS(dir)
	}
	if _, err := os.Stat(filepath.Join("dist", "index.html")); err == nil {
		return os.DirFS("dist")
	}
	sub, err := FS()
	if err != nil {
		return os.DirFS("dist")
	}
	return sub
}

// ComputeSurfaceRuntimeKey derives the deterministic 32-byte SHA-256 surface
// key across CoreSurfaceFiles. Any byte modification to the frontend surface
// alters the derived key consumed by downstream quantitative and frame layers.
func ComputeSurfaceRuntimeKey(fsys fs.FS) (string, error) {
	if fsys == nil {
		return "", fs.ErrInvalid
	}
	h := sha256.New()
	h.Write([]byte("pitchlab-surface-runtime-v1"))
	for _, rel := range CoreSurfaceFiles {
		raw, err := fs.ReadFile(fsys, rel)
		if err != nil {
			return "", err
		}
		// Normalize CRLF/LF so git checkout line-ending policies do not perturb the surface key.
		norm := strings.ReplaceAll(string(raw), "\r\n", "\n")
		fh := sha256.Sum256([]byte(norm))
		h.Write([]byte("|" + rel + ":" + hex.EncodeToString(fh[:])))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
