package build

import (
	"context"
	"io"

	"github.com/linuxkit/linuxkit/src/cmd/linuxkit/dockercontext"
)

// dockerRun pins both pull and run to the same explicitly resolved context.
// runEnv supplies container environment variables, not endpoint overrides.
func dockerRun(dockerContext string, input io.Reader, output io.Writer, img string, runEnv []string, imageArgs ...string) error {
	selection, err := dockercontext.Resolve(dockerContext)
	if err != nil {
		return err
	}
	if err := selection.Run(context.Background(), nil, nil, nil, "pull", img); err != nil {
		return err
	}
	return dockerRunImage(selection, input, output, nil, "", img, runEnv, imageArgs...)
}

// dockerRunImage runs img, which must already be present in the selected context.
// stderr, if not nil, also receives the container's stderr; platform, if not empty, selects the image variant.
func dockerRunImage(selection dockercontext.Selection, input io.Reader, output, stderr io.Writer, platform, img string, runEnv []string, imageArgs ...string) error {
	args := []string{"run", "--network=none", "--log-driver=none", "--rm", "-i"}
	if platform != "" {
		args = append(args, "--platform", platform)
	}
	for _, e := range runEnv {
		args = append(args, "-e", e)
	}
	args = append(args, img)
	args = append(args, imageArgs...)
	return selection.Run(context.Background(), input, output, stderr, args...)
}
