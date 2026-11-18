package build

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/containerd/containerd/v2/pkg/reference"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/linuxkit/linuxkit/src/cmd/linuxkit/moby"
	lktspec "github.com/linuxkit/linuxkit/src/cmd/linuxkit/spec"
	imagespec "github.com/opencontainers/image-spec/specs-go/v1"
)

func TestBuildStepArgsAbsent(t *testing.T) {
	args, err := buildStepArgs(map[string]string{"other": "x"})
	if args != nil || err != nil {
		t.Fatalf("expected nil, nil; got %v, %v", args, err)
	}
}

func TestBuildStepArgsValid(t *testing.T) {
	args, err := buildStepArgs(map[string]string{buildStepLabel: `["/usr/libexec/lk-s6/build-step","--verbose"]`})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"/usr/libexec/lk-s6/build-step", "--verbose"}; !reflect.DeepEqual(args, want) {
		t.Fatalf("got %v, want %v", args, want)
	}
}

func TestBuildStepArgsInvalid(t *testing.T) {
	for _, v := range []string{"not json", "[]"} {
		if _, err := buildStepArgs(map[string]string{buildStepLabel: v}); err == nil {
			t.Errorf("%q: expected error", v)
		}
	}
}

func TestBuildStepAppendOutput(t *testing.T) {
	var in bytes.Buffer
	tw := tar.NewWriter(&in)
	// the step's own times, as PAX records too: the output must not keep them
	now := time.Now()
	if err := tw.WriteHeader(&tar.Header{Name: "etc/build-step-ran", Mode: 0644, Size: 2, ModTime: now, AccessTime: now, ChangeTime: now, Format: tar.FormatPAX}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	iw := tar.NewWriter(&out)
	if err := appendBuildStepOutput(iw, &in, "init[1]"); err != nil {
		t.Fatal(err)
	}
	if err := iw.Close(); err != nil {
		t.Fatal(err)
	}

	tr := tar.NewReader(&out)
	hdr, err := tr.Next()
	if err != nil {
		t.Fatal(err)
	}
	if hdr.Name != "etc/build-step-ran" || hdr.PAXRecords[moby.PaxRecordLinuxkitSource] != "linuxkit.build-step" || hdr.PAXRecords[moby.PaxRecordLinuxkitLocation] != "init[1]" {
		t.Fatalf("unexpected header %+v", hdr)
	}
	if !hdr.ModTime.Equal(defaultModTime) || !hdr.AccessTime.IsZero() || !hdr.ChangeTime.IsZero() {
		t.Fatalf("times not clamped: mtime %v atime %v ctime %v", hdr.ModTime, hdr.AccessTime, hdr.ChangeTime)
	}
	for _, k := range []string{"mtime", "atime", "ctime"} {
		if _, ok := hdr.PAXRecords[k]; ok {
			t.Fatalf("PAX record %s kept: %v", k, hdr.PAXRecords)
		}
	}
	if b, _ := io.ReadAll(tr); string(b) != "ok" {
		t.Fatalf("unexpected content %q", b)
	}
	if _, err := tr.Next(); err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}

// fakeSource is an init image with one file and the given labels.
type fakeSource struct{ labels map[string]string }

func (f fakeSource) Descriptor() *v1.Descriptor { return nil }
func (f fakeSource) Config() (imagespec.ImageConfig, error) {
	return imagespec.ImageConfig{Labels: f.labels}, nil
}
func (f fakeSource) TarReader() (io.ReadCloser, error) {
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	if err := tw.WriteHeader(&tar.Header{Name: "bin/fake", Mode: 0755, Typeflag: tar.TypeReg}); err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return io.NopCloser(&b), nil
}
func (f fakeSource) V1TarReader(string) (io.ReadCloser, error)  { return nil, errors.New("unused") }
func (f fakeSource) OCITarReader(string) (io.ReadCloser, error) { return nil, errors.New("unused") }
func (f fakeSource) SBoMs() ([]io.ReadCloser, error)            { return nil, nil }

// countResolutions replaces imageSource for the test with a fake returning src.
func countResolutions(t *testing.T, src lktspec.ImageSource) *int {
	n := new(int)
	orig := imageSource
	imageSource = func(*reference.Spec, bool, string, bool, string, imagespec.Platform) (lktspec.ImageSource, error) {
		*n++
		return src, nil
	}
	t.Cleanup(func() { imageSource = orig })
	return n
}

const stepTestYAML = `init:
  - linuxkit/fake-init:1
files:
  - path: etc/linuxkit.yml
    metadata: yaml
`

func TestBuildStepNoStepResolvesInitOnce(t *testing.T) {
	MobyDir = t.TempDir()
	m, err := moby.NewConfig([]byte(stepTestYAML), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := countResolutions(t, fakeSource{})
	if err := Build(m, io.Discard, BuildOpts{Arch: "amd64"}); err != nil {
		t.Fatal(err)
	}
	if *n != 1 {
		t.Fatalf("resolved init image %d times, want 1", *n)
	}
}

func TestBuildStepNoStepInputTarDoesNotResolve(t *testing.T) {
	MobyDir = t.TempDir()
	m, err := moby.NewConfig([]byte(stepTestYAML), nil)
	if err != nil {
		t.Fatal(err)
	}
	inputTar := filepath.Join(t.TempDir(), "in.tar")
	f, err := os.Create(inputTar)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(f)
	for _, e := range []struct {
		hdr  tar.Header
		body string
	}{
		{tar.Header{Name: "etc/linuxkit.yml", Mode: 0644, Size: int64(len(stepTestYAML))}, stepTestYAML},
		{tar.Header{Name: "bin/fake", Mode: 0755, PAXRecords: map[string]string{
			moby.PaxRecordLinuxkitSource:   "docker.io/linuxkit/fake-init:1",
			moby.PaxRecordLinuxkitLocation: "init[0]",
		}}, ""},
	} {
		if err := tw.WriteHeader(&e.hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	n := countResolutions(t, fakeSource{})
	var out bytes.Buffer
	if err := Build(m, &out, BuildOpts{Arch: "amd64", InputTar: inputTar}); err != nil {
		t.Fatal(err)
	}
	if *n != 0 {
		t.Fatalf("resolved init image %d times, want 0", *n)
	}
	if !bytes.Contains(out.Bytes(), []byte("bin/fake")) {
		t.Fatal("reused init entry missing from output")
	}
}

func TestBuildStepRecordedForInputTar(t *testing.T) {
	ref, err := reference.Parse("docker.io/linuxkit/fake-init:1")
	if err != nil {
		t.Fatal(err)
	}
	label := `["/build-step"]`

	// first build: the step is resolved from the image config and recorded on its entries
	n := countResolutions(t, fakeSource{labels: map[string]string{buildStepLabel: label}})
	steps, srcs, err := findBuildSteps([]*reference.Spec{&ref}, nil, nil, BuildOpts{Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if *n != 1 || steps[0] == nil || srcs[0] == nil || steps[0].label != label {
		t.Fatalf("first build: resolutions %d, steps %+v", *n, steps)
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "in.tar"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	iw := tar.NewWriter(f)
	if err := imageTar("init[0]", &ref, srcs[0], "", buildStepMarker{tarWriter: iw, label: steps[0].label}, "", BuildOpts{}); err != nil {
		t.Fatal(err)
	}
	if err := iw.Close(); err != nil {
		t.Fatal(err)
	}

	// second build reusing the entries: the step comes from the tar, the image is not resolved
	*n = 0
	steps, srcs, err = findBuildSteps([]*reference.Spec{&ref}, []*reference.Spec{&ref}, f, BuildOpts{Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if *n != 0 || srcs[0] != nil || steps[0] == nil || !reflect.DeepEqual(steps[0].args, []string{"/build-step"}) || steps[0].location != "init[0]" {
		t.Fatalf("second build: resolutions %d, steps %+v", *n, steps)
	}
}
