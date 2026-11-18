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
	"time"

	"github.com/containerd/containerd/v2/pkg/reference"
	"github.com/linuxkit/linuxkit/src/cmd/linuxkit/docker"
	"github.com/linuxkit/linuxkit/src/cmd/linuxkit/dockercontext"
	"github.com/linuxkit/linuxkit/src/cmd/linuxkit/moby"
	lktspec "github.com/linuxkit/linuxkit/src/cmd/linuxkit/spec"
	imagespec "github.com/opencontainers/image-spec/specs-go/v1"
	log "github.com/sirupsen/logrus"
)

// buildStepLabel on an init image holds a JSON array argv run at build time;
// stdin is the image assembled so far as a tar, stdout a tar of files to add.
const buildStepLabel = "org.mobyproject.build-step"

// paxRecordBuildStep carries the build step label on the entries of an init image, so a build
// reusing them from --input-tar knows the step without resolving the image.
const paxRecordBuildStep = "LINUXKIT.build-step"

type buildStep struct {
	location string
	ref      *reference.Spec
	src      lktspec.ImageSource // nil when the init image was reused from the input tar
	label    string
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

// findBuildSteps returns the build step of each init image (nil if it has none) and the source
// of each init image not reused from the input tar, resolved here so imageTar does not resolve it again.
func findBuildSteps(initRefs, oldInitRefs []*reference.Spec, in *os.File, opts BuildOpts) ([]*buildStep, []lktspec.ImageSource, error) {
	steps := make([]*buildStep, len(initRefs))
	srcs := make([]lktspec.ImageSource, len(initRefs))
	var old map[string]string
	for i, ii := range initRefs {
		location := fmt.Sprintf("init[%d]", i)
		labels := map[string]string{}
		if len(oldInitRefs) > i && oldInitRefs[i].String() == ii.String() {
			if old == nil {
				var err error
				if old, err = buildStepsInTar(in); err != nil {
					return nil, nil, err
				}
			}
			if v, ok := old[location]; ok {
				labels[buildStepLabel] = v
			}
		} else {
			src, err := imageSource(ii, opts.Pull, opts.CacheDir, opts.DockerCache, opts.DockerContext, imagespec.Platform{OS: "linux", Architecture: opts.Arch})
			if err != nil {
				return nil, nil, fmt.Errorf("could not pull image %s: %v", ii, err)
			}
			config, err := src.Config()
			if err != nil {
				return nil, nil, fmt.Errorf("failed to retrieve config for %s: %v", ii, err)
			}
			srcs[i], labels = src, config.Labels
		}
		args, err := buildStepArgs(labels)
		if err != nil {
			return nil, nil, fmt.Errorf("init image %s: %v", ii, err)
		}
		if args != nil {
			steps[i] = &buildStep{location: location, ref: ii, src: srcs[i], label: labels[buildStepLabel], args: args}
		}
	}
	return steps, srcs, nil
}

// buildStepsInTar maps location to build step label for the init entries of a previous build.
func buildStepsInTar(in *os.File) (map[string]string, error) {
	if _, err := in.Seek(0, 0); err != nil {
		return nil, fmt.Errorf("failed to seek to beginning of input tar: %w", err)
	}
	steps := map[string]string{}
	tr := tar.NewReader(in)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return steps, nil
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read input tar: %w", err)
		}
		if v, ok := hdr.PAXRecords[paxRecordBuildStep]; ok {
			steps[hdr.PAXRecords[moby.PaxRecordLinuxkitLocation]] = v
		}
	}
}

// buildStepMarker records an init image's build step label on each entry written for it.
type buildStepMarker struct {
	tarWriter
	label string
}

func (b buildStepMarker) WriteHeader(hdr *tar.Header) error {
	if hdr.PAXRecords == nil {
		hdr.PAXRecords = map[string]string{}
	}
	hdr.PAXRecords[paxRecordBuildStep] = b.label
	return b.tarWriter.WriteHeader(hdr)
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
func runBuildStep(step *buildStep, opts BuildOpts, sofar *os.File, iw *tar.Writer) error {
	ref := step.ref.String()
	platform := imagespec.Platform{OS: "linux", Architecture: opts.Arch}
	log.Infof("Run build step of %s for linux/%s: %v", ref, opts.Arch, step.args)
	selection, err := dockercontext.Resolve(opts.DockerContext)
	if err != nil {
		return err
	}
	src := step.src
	if src == nil {
		if src, err = imageSource(step.ref, opts.Pull, opts.CacheDir, opts.DockerCache, opts.DockerContext, platform); err != nil {
			return fmt.Errorf("could not pull image %s: %v", ref, err)
		}
	}
	// run exactly the image, for the target arch, whose files went into init, wherever it came from
	if _, inDocker := src.(docker.ImageSource); !inDocker {
		img, err := src.V1TarReader(ref)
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
	err = dockerRunImage(selection, stdin, &stdout, &stderr, "linux/"+opts.Arch, ref, nil, step.args...)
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
		// reproducible builds: clamp times as for every other file linuxkit creates
		hdr.ModTime, hdr.AccessTime, hdr.ChangeTime = defaultModTime, time.Time{}, time.Time{}
		delete(hdr.PAXRecords, "mtime")
		delete(hdr.PAXRecords, "atime")
		delete(hdr.PAXRecords, "ctime")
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
