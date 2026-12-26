package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func digestHex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestVerifySurfaceReadbackValidAndTampered(t *testing.T) {
	app := "console.log('ok');"
	idx := "<html><link rel=\"stylesheet\" href=\"v007/portrait.css\"></html>"
	v007 := ".portrait{display:block}"
	doc := SurfaceReadback{
		SchemaVersion:      "pitchlab.surface-readback.v3",
		RecordOwner:        "build:frontend-deploy",
		FenceState:         "ACTIVE",
		AppBundle:          "app.abc123.js",
		AppBundleSHA256:    digestHex(app),
		IndexHTMLSHA256:    digestHex(idx),
		V007PortraitSHA256: digestHex(v007),
	}
	doc.ReadbackSHA256 = digestHex(strings.Join([]string{
		"pitchlab-surface-readback-v3",
		doc.AppBundle,
		doc.AppBundleSHA256,
		doc.IndexHTMLSHA256,
		doc.V007PortraitSHA256,
	}, "|"))
	raw, _ := json.Marshal(doc)

	mem := fstest.MapFS{
		"app.abc123.js":         {Data: []byte(app)},
		"index.html":            {Data: []byte(idx)},
		"v007/portrait.css":     {Data: []byte(v007)},
		"surface-readback.json": {Data: raw},
	}
	got, err := VerifySurfaceReadback(mem)
	if err != nil || got == nil || got.ReadbackSHA256 != doc.ReadbackSHA256 {
		t.Fatalf("expected valid surface readback, got=%+v err=%v", got, err)
	}

	// Tampering v007/portrait.css must fail closed.
	mem["v007/portrait.css"] = &fstest.MapFile{Data: []byte(".portrait{display:none}")}
	if _, err := VerifySurfaceReadback(mem); !errors.Is(err, ErrSurfaceReadbackInvalid) {
		t.Fatalf("expected ErrSurfaceReadbackInvalid after tamper, got %v", err)
	}
}
