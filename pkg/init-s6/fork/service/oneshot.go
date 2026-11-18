package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	log "github.com/sirupsen/logrus"
)

// oneshotCmd runs one onboot/onshutdown bundle to completion, as one iteration of runcInit.
// Output goes to our stdout/stderr. Always returns 0: a failed onboot step must not block boot.
func oneshotCmd(args []string) int {
	// upstream helpers (getRuntimeConfig) log.Fatal on bad config; still exit 0
	log.StandardLogger().ExitFunc = func(int) { os.Exit(0) }
	if len(args) != 1 {
		fmt.Printf("USAGE: %s oneshot <bundle-dir>\n", filepath.Base(os.Args[0]))
		return 0
	}
	if err := oneshot(args[0]); err != nil {
		log.Errorf("%s: %v", args[0], err)
	}
	return 0
}

func oneshot(path string) error {
	name := filepath.Base(path)
	log.Printf("oneshot %s: from %s", name, path)
	runtimeConfig := getRuntimeConfig(path) // may log.Fatal: before anything needs cleaning up

	// need to set ourselves as a child subreaper or we cannot wait for runc as reparents to init
	if err := setSubreaper(1); err != nil {
		return fmt.Errorf("cannot set as subreaper: %v", err)
	}
	tmpdir, err := os.MkdirTemp("", "oneshot-"+name)
	if err != nil {
		return fmt.Errorf("cannot create temporary directory: %v", err)
	}
	defer os.RemoveAll(tmpdir)

	if err := prepareFilesystem(path, runtimeConfig); err != nil {
		return fmt.Errorf("error preparing: %v", err)
	}
	pidfile := filepath.Join(tmpdir, "pid")
	if err := runc("create", "--bundle", path, "--pid-file", pidfile, name); err != nil {
		// skip cleanup on error for debug, as runcInit does
		return fmt.Errorf("error creating: %v", err)
	}
	pf, err := os.ReadFile(pidfile)
	if err != nil {
		return fmt.Errorf("cannot read pidfile: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pf)))
	if err != nil {
		return fmt.Errorf("cannot parse pid from pidfile: %v", err)
	}
	if err := prepareProcess(pid, runtimeConfig); err != nil {
		return fmt.Errorf("cannot prepare process: %v", err)
	}

	waitFor := make(chan *os.ProcessState)
	go func() {
		// never errors in Unix
		p, _ := os.FindProcess(pid)
		state, err := p.Wait()
		if err != nil {
			log.Printf("Process wait error: %v", err)
		}
		waitFor <- state
	}()

	if err := runc("start", name); err != nil {
		return fmt.Errorf("error starting: %v", err)
	}
	state := <-waitFor
	cleanup(path)
	if state != nil && !state.Success() {
		return fmt.Errorf("exited: %v", state)
	}
	return nil
}
