// Command scripts builds a source-free release from a fixed list of deliverables.
package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"path"
)

var artifacts = []string{
	"build/pitchlab-server-linux-amd64",
	"build/pitchlab-server-windows-amd64.exe",
	"deploy/install.sh",
	"deploy/config.example.yaml",
	"deploy/.env.example",
	"deploy/Caddyfile",
	"docs/用户端使用说明.md",
	"docs/后台管理与服务器一键部署指南.md",
}

func main() {
	if err := pack("build/pitchlab-release.zip"); err != nil {
		log.Fatal(err)
	}
}

func pack(out string) error {
	f, err := os.CreateTemp(path.Dir(out), "release-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	z := zip.NewWriter(f)
	for _, name := range artifacts {
		if err := add(z, name); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), out)
}

func add(z *zip.Writer, name string) error {
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("expected a non-empty regular file")
	}
	h := &zip.FileHeader{Name: name, Method: zip.Deflate}
	h.SetMode(0o644)
	if path.Dir(name) == "build" || path.Ext(name) == ".sh" {
		h.SetMode(0o755)
	}
	w, err := z.CreateHeader(h)
	if err != nil {
		return err
	}
	if path.Dir(name) != "build" {
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		// A Windows checkout may use CRLF even for the Linux installer.
		_, err = w.Write(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")))
		return err
	}
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}
