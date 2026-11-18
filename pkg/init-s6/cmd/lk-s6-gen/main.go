// lk-s6-gen writes the s6-rc source definitions for an assembled LinuxKit image.
//
// Usage: lk-s6-gen <root> <out> <compile> < image.tar
//
// The parts of the image tar on stdin that Generate reads are extracted to <root>.
// Generated definitions go to <out>. <compile> gets symlinks to them and to every
// package definition in <root>/usr/share/s6/sources (minus default.d), so a single
// s6-rc-compile source directory sees all definitions.
package main

import (
	"archive/tar"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: lk-s6-gen <root> <out> <compile> < image.tar")
		os.Exit(100)
	}
	root, out, compile := os.Args[1], os.Args[2], os.Args[3]
	err := extract(os.Stdin, root)
	if err == nil {
		var warnings []string
		warnings, err = Generate(root, out)
		for _, w := range warnings {
			fmt.Fprintln(os.Stderr, "lk-s6-gen: warning:", w)
		}
	}
	if err == nil {
		err = link(compile, out, filepath.Join(root, "usr/share/s6/sources"))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "lk-s6-gen: fatal:", err)
		os.Exit(1)
	}
}

// extracted: the only parts of the image Generate reads. Under containers/ only the
// <kind>/<name>/ directories and their config.json and runtime.json (see bundleFile).
var extracted = []string{"containers/", "etc/init.d/", "etc/shutdown.d/", "usr/share/s6/sources/"}

// bundleFile reports whether a containers/ entry is one Generate reads; the rest
// (rootfs contents, with device nodes and the like) is skipped.
func bundleFile(name string) bool {
	parts := strings.Split(strings.TrimSuffix(name, "/"), "/")
	return len(parts) <= 3 || len(parts) == 4 && (parts[3] == "config.json" || parts[3] == "runtime.json")
}

// extract writes directories, regular files and symlinks under the extracted prefixes
// from the tar r into root. The image tar repeats paths across layers; the last entry wins
// (busybox tar can't replace an existing symlink).
func extract(r io.Reader, root string) error {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := path.Clean(strings.TrimPrefix(hdr.Name, "./"))
		if hdr.Typeflag == tar.TypeDir {
			name += "/"
		}
		keep := false
		for _, p := range extracted {
			keep = keep || strings.HasPrefix(name, p)
		}
		if !keep || strings.Contains(name, "..") || strings.HasPrefix(name, "containers/") && !bundleFile(name) {
			continue
		}
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeDir {
			if err := os.RemoveAll(p); err != nil {
				return err
			}
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(p, 0o755)
		case tar.TypeReg:
			err = writeFile(p, tr, hdr.FileInfo().Mode())
		case tar.TypeSymlink:
			err = os.Symlink(hdr.Linkname, p)
		case tar.TypeLink:
			target := path.Clean(strings.TrimPrefix(hdr.Linkname, "./"))
			if strings.Contains(target, "..") {
				return fmt.Errorf("%s: hardlink target %s outside the image", name, hdr.Linkname)
			}
			if err = os.Link(filepath.Join(root, target), p); err != nil {
				return fmt.Errorf("%s: hardlink to %s, which is not under %v: %w", name, hdr.Linkname, extracted, err)
			}
		default:
			return fmt.Errorf("%s: unsupported tar entry type %q", name, hdr.Typeflag)
		}
		if err != nil {
			return err
		}
	}
}

func writeFile(p string, r io.Reader, mode os.FileMode) error {
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func link(compile string, dirs ...string) error {
	if err := os.MkdirAll(compile, 0o755); err != nil {
		return err
	}
	for _, d := range dirs {
		ns, err := names(d)
		if err != nil {
			return err
		}
		for _, n := range ns {
			if n == "default.d" {
				continue
			}
			abs, err := filepath.Abs(filepath.Join(d, n))
			if err != nil {
				return err
			}
			if err := os.Symlink(abs, filepath.Join(compile, n)); err != nil {
				return err
			}
		}
	}
	return nil
}
