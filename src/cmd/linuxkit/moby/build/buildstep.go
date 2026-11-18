package build

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/containerd/containerd/v2/pkg/reference"
	"github.com/linuxkit/linuxkit/src/cmd/linuxkit/docker"
	"github.com/linuxkit/linuxkit/src/cmd/linuxkit/dockercontext"
	"github.com/linuxkit/linuxkit/src/cmd/linuxkit/moby"
	lktspec "github.com/linuxkit/linuxkit/src/cmd/linuxkit/spec"
	log "github.com/sirupsen/logrus"
)

// buildStepLabel on an init image holds a JSON array argv run at build time;
// stdin is the image assembled so far as a tar, stdout a tar of files to add.
const buildStepLabel = "org.mobyproject.build-step"

type buildStep struct {
	location string
	ref      *reference.Spec
	src      lktspec.ImageSource
	args     []string
}

// buildStepArgs returns the argv from the build step label, or nil if there is none.
func buildStepArgs(labels map[string]string) ([]string, error) {
	v, ok := labels[buildStepLabel]
	if !ok {
		return nil, nil
	}
	var args []string
	if err := json.Unmarshal([]byte(v), &args); err != nil {
		return nil, fmt.Errorf("invalid %s label %q: %w", buildStepLabel, v, err)
	}
	if len(args) == 0 {
		return nil, fmt.Errorf("invalid %s label %q: empty command", buildStepLabel, v)
	}
	return args, nil
}

// teeWriter copies everything written to w into tee once tee is set.
type teeWriter struct {
	w   io.Writer
	tee *os.File
}

func (t *teeWriter) Write(p []byte) (int, error) {
	if t.tee != nil {
		if _, err := t.tee.Write(p); err != nil {
			return 0, err
		}
	}
	return t.w.Write(p)
}

// runBuildStep feeds the tar entries recorded in sofar (terminated here) to the step
// and appends the entries of the tar it writes to iw.
func runBuildStep(step buildStep, dockerContext string, sofar *os.File, iw *tar.Writer) error {
	ref := step.ref.String()
	log.Infof("Run build step of %s: %v", ref, step.args)
	selection, err := dockercontext.Resolve(dockerContext)
	if err != nil {
		return err
	}
	// run exactly the image whose files went into init, wherever it came from
	if _, inDocker := step.src.(docker.ImageSource); !inDocker {
		img, err := step.src.V1TarReader(ref)
		if err != nil {
			return fmt.Errorf("failed to export %s for its build step: %w", ref, err)
		}
		defer func() { _ = img.Close() }()
		if err := selection.Run(context.Background(), img, io.Discard, nil, "image", "load"); err != nil {
			return fmt.Errorf("failed to load %s for its build step: %w", ref, err)
		}
	}
	// pad the last entry, so the recorded stream ends on a block boundary
	if err := iw.Flush(); err != nil {
		return err
	}
	size, err := sofar.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	stdin := io.MultiReader(io.NewSectionReader(sofar, 0, size), bytes.NewReader(make([]byte, 2*512)))
	// shortcut: step output is buffered in memory, stream it if steps ever emit large trees
	var stdout, stderr bytes.Buffer
	err = dockerRunImage(selection, stdin, &stdout, &stderr, ref, nil, step.args...)
	if stderr.Len() > 0 {
		log.Infof("build step of %s: %s", ref, strings.TrimSpace(stderr.String()))
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("build step of %s failed: %v: %s", ref, exitErr, strings.TrimSpace(stderr.String()))
		}
		return fmt.Errorf("build step of %s failed: %w", ref, err)
	}
	return appendBuildStepOutput(iw, &stdout, step.location)
}

// appendBuildStepOutput copies the entries of the tar in r to iw, marking them as build step output.
func appendBuildStepOutput(iw *tar.Writer, r io.Reader, location string) error {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("failed to read build step output for %s: %w", location, err)
		}
		hdr.Format = tar.FormatPAX
		if hdr.PAXRecords == nil {
			hdr.PAXRecords = map[string]string{}
		}
		hdr.PAXRecords[moby.PaxRecordLinuxkitSource] = "linuxkit.build-step"
		hdr.PAXRecords[moby.PaxRecordLinuxkitLocation] = location
		if err := iw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := io.Copy(iw, tr); err != nil {
			return err
		}
	}
}
