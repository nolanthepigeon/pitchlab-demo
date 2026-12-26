package web

import (
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed all:dist_prod
var embedded embed.FS

var (
	ErrSurfaceReadbackInvalid = errors.New("SURFACE_READBACK_MISMATCH: embedded frontend surface drifted from build readback seal")
)

// SurfaceReadback records the deterministic build-time SHA-256 readback emitted
// by tools/build-deploy.mjs into surface-readback.json.
type SurfaceReadback struct {
	SchemaVersion      string `json:"schema_version"`
	RecordOwner        string `json:"record_owner"`
	FenceState         string `json:"fence_state"`
	AppBundle          string `json:"app_bundle"`
	AppBundleSHA256    string `json:"app_bundle_sha256"`
	IndexHTMLSHA256    string `json:"index_html_sha256"`
	V007PortraitSHA256 string `json:"v007_portrait_sha256"`
	ReadbackSHA256     string `json:"readback_sha256"`
}

func FS() (fs.FS, error) {
	return fs.Sub(embedded, "dist_prod")
}

func sha256File(fsys fs.FS, name string) (string, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// VerifySurfaceReadback verifies surface-readback.json against the live static
// filesystem whenever a production build manifest is present.
func VerifySurfaceReadback(fsys fs.FS) (*SurfaceReadback, error) {
	raw, err := fs.ReadFile(fsys, "surface-readback.json")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var doc SurfaceReadback
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%w: invalid json: %v", ErrSurfaceReadbackInvalid, err)
	}
	if doc.SchemaVersion != "pitchlab.surface-readback.v3" || doc.FenceState != "ACTIVE" || doc.RecordOwner == "" {
		return nil, fmt.Errorf("%w: invalid envelope metadata", ErrSurfaceReadbackInvalid)
	}
	appSHA, err := sha256File(fsys, doc.AppBundle)
	if err != nil || subtle.ConstantTimeCompare([]byte(appSHA), []byte(strings.ToLower(doc.AppBundleSHA256))) != 1 {
		return nil, fmt.Errorf("%w: app bundle digest mismatch", ErrSurfaceReadbackInvalid)
	}
	idxSHA, err := sha256File(fsys, "index.html")
	if err != nil || subtle.ConstantTimeCompare([]byte(idxSHA), []byte(strings.ToLower(doc.IndexHTMLSHA256))) != 1 {
		return nil, fmt.Errorf("%w: index.html digest mismatch", ErrSurfaceReadbackInvalid)
	}
	v007SHA, err := sha256File(fsys, "v007/portrait.css")
	if err != nil || subtle.ConstantTimeCompare([]byte(v007SHA), []byte(strings.ToLower(doc.V007PortraitSHA256))) != 1 {
		return nil, fmt.Errorf("%w: v007/portrait.css digest mismatch", ErrSurfaceReadbackInvalid)
	}
	seed := strings.Join([]string{
		"pitchlab-surface-readback-v3",
		doc.AppBundle,
		doc.AppBundleSHA256,
		doc.IndexHTMLSHA256,
		doc.V007PortraitSHA256,
	}, "|")
	sum := sha256.Sum256([]byte(seed))
	want := hex.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(want), []byte(strings.ToLower(doc.ReadbackSHA256))) != 1 {
		return nil, fmt.Errorf("%w: readback root mismatch", ErrSurfaceReadbackInvalid)
	}
	return &doc, nil
}
