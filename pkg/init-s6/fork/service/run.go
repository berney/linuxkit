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

	runc := func(a ...string) error {
		cmd := exec.Command(runcBinary, a...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	// leftovers from a previous run that died without cleaning up
	_ = exec.Command(runcBinary, "delete", "-f", name).Run()
	cleanup(path)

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

	runtimeConfig := getRuntimeConfig(path)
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

	wait := func() (int, error) {
		var ws syscall.WaitStatus
		if _, err := syscall.Wait4(pid, &ws, 0, nil); err != nil {
			return 1, err
		}
		if ws.Signaled() {
			return 128 + int(ws.Signal()), nil
		}
		return ws.ExitStatus(), nil
	}
	kill := func(sig string) error { return runc("kill", name, sig) }
	return waitOrKill(wait, kill, sigs, *stopTimeout)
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
