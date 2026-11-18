package main

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractLastWinsAndFilters(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	add := func(h *tar.Header, body string) {
		h.Size = int64(len(body))
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	link := &tar.Header{Name: "etc/mtab", Typeflag: tar.TypeSymlink, Linkname: "/proc/mounts"}
	add(link, "")
	add(link, "")
	add(&tar.Header{Name: "containers/services/a/", Typeflag: tar.TypeDir, Mode: 0o755}, "")
	add(&tar.Header{Name: "containers/services/a/config.json", Mode: 0o644}, "old")
	add(&tar.Header{Name: "containers/services/a/config.json", Mode: 0o644}, "new")
	add(&tar.Header{Name: "usr/share/s6/sources/x/l", Typeflag: tar.TypeSymlink, Linkname: "run"}, "")
	add(&tar.Header{Name: "usr/share/s6/sources/x/l", Typeflag: tar.TypeSymlink, Linkname: "run"}, "")
	add(&tar.Header{Name: "containers/../evil", Mode: 0o644}, "x")
	tw.Close()

	root := t.TempDir()
	if err := extract(&buf, root); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "containers/services/a/config.json")); string(b) != "new" {
		t.Errorf("config.json = %q", b)
	}
	if l, _ := os.Readlink(filepath.Join(root, "usr/share/s6/sources/x/l")); l != "run" {
		t.Errorf("symlink = %q", l)
	}
	for _, p := range []string{"etc/mtab", "evil"} {
		if _, err := os.Lstat(filepath.Join(root, p)); !os.IsNotExist(err) {
			t.Errorf("%s extracted", p)
		}
	}
}
