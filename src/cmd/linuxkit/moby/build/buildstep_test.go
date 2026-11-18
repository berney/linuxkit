package build

import (
	"archive/tar"
	"bytes"
	"io"
	"reflect"
	"testing"

	"github.com/linuxkit/linuxkit/src/cmd/linuxkit/moby"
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
	if err := tw.WriteHeader(&tar.Header{Name: "etc/build-step-ran", Mode: 0644, Size: 2}); err != nil {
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
	if b, _ := io.ReadAll(tr); string(b) != "ok" {
		t.Fatalf("unexpected content %q", b)
	}
	if _, err := tr.Next(); err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}
