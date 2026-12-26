package main

import (
	"archive/zip"
	"io"
	"os"
	"path"
	"strings"
	"testing"
)

func TestReleaseUsesAllowlistAndLinuxLineEndings(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range append([]string{"deploy/.env", "deploy/config.yaml", "build/data/pitchlab.db", "docs/private.md", "dist/main.js"}, artifacts...) {
		if err := os.MkdirAll(path.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("test\r\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := pack("test.zip"); err != nil {
			t.Fatal(err)
		}
	}
	z, err := zip.OpenReader("test.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 8 {
		t.Fatal("unexpected deliverables")
	}
	for i, f := range z.File {
		if f.Name != artifacts[i] {
			t.Fatal(f.Name)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(f.Name, "build/") && string(b) != "test\r\n" {
			t.Fatal("binary bytes altered")
		}
		if f.Name == "deploy/install.sh" && (string(b) != "test\n" || f.Mode()&0111 == 0) {
			t.Fatal("broken shell script")
		}
	}
}
