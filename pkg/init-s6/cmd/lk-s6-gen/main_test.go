package main

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"strings"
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

// hardlinkTar: a regular file at target and a hardlink to it at name.
func hardlinkTar(t *testing.T, target, name string) *bytes.Buffer {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: target, Typeflag: tar.TypeReg, Mode: 0o644}); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeLink, Linkname: target}); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	return &buf
}

func TestExtractHardlinkInitD(t *testing.T) {
	root := t.TempDir()
	if err := extract(hardlinkTar(t, "etc/init.d/010-a", "etc/init.d/020-b"), root); err != nil {
		t.Fatal(err)
	}
	_, err := Generate(root, filepath.Join(t.TempDir(), "src"))
	if err == nil || !strings.Contains(err.Error(), "/etc/init.d/020-b") {
		t.Errorf("err = %v", err)
	}
}

func TestExtractHardlinkMarker(t *testing.T) {
	root := t.TempDir()
	if err := extract(hardlinkTar(t, "usr/share/s6/sources/a/dependencies.d/x", "usr/share/s6/sources/b/dependencies.d/x"), root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "usr/share/s6/sources/b/dependencies.d/x")); err != nil {
		t.Error(err)
	}
}

func TestExtractRejects(t *testing.T) {
	// hardlink to a target outside the extracted prefixes, and a fifo in a package definition
	if err := extract(hardlinkTar(t, "bin/sh", "etc/init.d/x"), t.TempDir()); err == nil || !strings.Contains(err.Error(), "etc/init.d/x") {
		t.Errorf("hardlink outside: err = %v", err)
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	tw.WriteHeader(&tar.Header{Name: "usr/share/s6/sources/x/f", Typeflag: tar.TypeFifo, Mode: 0o644})
	tw.Close()
	if err := extract(&buf, t.TempDir()); err == nil || !strings.Contains(err.Error(), "usr/share/s6/sources/x/f") {
		t.Errorf("fifo: err = %v", err)
	}
}

// A container rootfs (device nodes and all) is not extracted and doesn't stop Generate.
func TestExtractSkipsRootfs(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range []*tar.Header{
		{Name: "containers/onboot/000-poweroff/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "containers/onboot/000-poweroff/config.json", Typeflag: tar.TypeReg, Mode: 0o644},
		{Name: "containers/onboot/000-poweroff/rootfs/dev/null", Typeflag: tar.TypeChar, Mode: 0o666, Devmajor: 1, Devminor: 3},
		{Name: "containers/onboot/000-poweroff/rootfs/bin/sh", Typeflag: tar.TypeReg, Mode: 0o755},
	} {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
	}
	tw.Close()
	root := t.TempDir()
	if err := extract(&buf, root); err != nil {
		t.Fatal(err)
	}
	exists(t, filepath.Join(root, "containers/onboot/000-poweroff/config.json"))
	if _, err := os.Lstat(filepath.Join(root, "containers/onboot/000-poweroff/rootfs")); !os.IsNotExist(err) {
		t.Errorf("rootfs extracted: %v", err)
	}
	out, _ := gen(t, root)
	exists(t, filepath.Join(out, "lk-onboot-000-poweroff/up"))
}
