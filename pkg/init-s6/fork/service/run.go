package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	log "github.com/sirupsen/logrus"
)

// runCmd runs one service container in the foreground for an s6 longrun:
// the container inherits our stdout/stderr and we exit with its status.
func runCmd(args []string) int {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	stopTimeout := fs.Duration("stop-timeout", 10*time.Second, "time between TERM and KILL when stopping")
	fs.Usage = func() {
		fmt.Printf("USAGE: %s run [-stop-timeout duration] <name>\n\n", filepath.Base(os.Args[0]))
		fmt.Printf("Run /containers/services/<name> in the foreground until it exits\n\n")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)
	if fs.NArg() != 1 {
		fs.Usage()
		return 1
	}
	name := fs.Arg(0)
	path := filepath.Join(defaultServicesPath, name)

	// catch TERM before anything starts so s6 can always stop us
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM)

	// the container init reparents to us once runc create exits
	if err := setSubreaper(1); err != nil {
		log.Errorf("Cannot set as subreaper: %v", err)
		return 1
	}

	// leftovers from a previous run that died without cleaning up
	_ = exec.Command(runcBinary, "delete", "-f", name).Run()
	cleanup(path)
	runtimeConfig := getRuntimeConfig(path) // may log.Fatal: before anything needs cleaning up

	tmpdir, err := os.MkdirTemp("", "service-"+name)
	if err != nil {
		log.Errorf("Cannot create temporary directory: %v", err)
		return 1
	}
	defer func() {
		_ = exec.Command(runcBinary, "delete", "-f", name).Run()
		cleanup(path)
		_ = os.RemoveAll(tmpdir)
	}()

	if err := prepareFilesystem(path, runtimeConfig); err != nil {
		log.Errorf("Error preparing %s: %v", name, err)
		return 1
	}
	pidfile := filepath.Join(tmpdir, "pid")
	if err := runc("create", "--bundle", path, "--pid-file", pidfile, name); err != nil {
		log.Errorf("Error creating %s: %v", name, err)
		return 1
	}
	pf, err := os.ReadFile(pidfile)
	if err != nil {
		log.Errorf("Cannot read pidfile: %v", err)
		return 1
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pf)))
	if err != nil {
		log.Errorf("Cannot parse pid from pidfile: %v", err)
		return 1
	}
	if err := prepareProcess(pid, runtimeConfig); err != nil {
		log.Errorf("Cannot prepare process: %v", err)
		return 1
	}
	if err := runc("start", name); err != nil {
		log.Errorf("Error starting %s: %v", name, err)
		return 1
	}

	wait := func() (int, error) { return reapUntil(pid) }
	kill := func(sig string) error { return syscall.Kill(pid, killSignals[sig]) }
	return waitOrKill(wait, kill, sigs, *stopTimeout)
}

var killSignals = map[string]syscall.Signal{"TERM": syscall.SIGTERM, "KILL": syscall.SIGKILL}

// runc runs runc with our stdio, adding --debug when linuxkit.runc_debug=1.
func runc(a ...string) error {
	if dt, err := os.ReadFile("/proc/cmdline"); err == nil {
		for _, s := range strings.Fields(string(dt)) {
			if s == "linuxkit.runc_debug=1" {
				a = append([]string{"--debug"}, a...)
				break
			}
		}
	}
	cmd := exec.Command(runcBinary, a...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// reapUntil reaps every child (we are a subreaper, so orphans of the container land here)
// and returns pid's exit status, 128+signal if it was killed.
// Nothing else may wait for children meanwhile.
func reapUntil(pid int) (int, error) {
	for {
		var ws syscall.WaitStatus
		wpid, err := syscall.Wait4(-1, &ws, 0, nil)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return 1, fmt.Errorf("waiting for pid %d: %v", pid, err)
		}
		if wpid != pid {
			continue
		}
		if ws.Signaled() {
			return 128 + int(ws.Signal()), nil
		}
		return ws.ExitStatus(), nil
	}
}

// waitOrKill returns wait's status; a signal on sigs sends TERM, then KILL after stopTimeout.
func waitOrKill(wait func() (int, error), kill func(sig string) error, sigs <-chan os.Signal, stopTimeout time.Duration) int {
	done := make(chan int, 1)
	go func() {
		status, err := wait()
		if err != nil {
			log.Errorf("Wait error: %v", err)
		}
		done <- status
	}()

	select {
	case status := <-done:
		return status
	case <-sigs:
	}
	if err := kill("TERM"); err != nil {
		log.Errorf("Cannot send TERM: %v", err)
	}
	select {
	case status := <-done:
		return status
	case <-time.After(stopTimeout):
	}
	if err := kill("KILL"); err != nil {
		log.Errorf("Cannot send KILL: %v", err)
	}
	return <-done
}
