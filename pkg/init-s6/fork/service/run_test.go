package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type fakeKill struct {
	mu    sync.Mutex
	calls []string
	ch    chan string
}

func newFakeKill() *fakeKill { return &fakeKill{ch: make(chan string, 4)} }

func (f *fakeKill) kill(sig string) error {
	f.mu.Lock()
	f.calls = append(f.calls, sig)
	f.mu.Unlock()
	f.ch <- sig
	return nil
}

func (f *fakeKill) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func TestWaitOrKillNormalExit(t *testing.T) {
	k := newFakeKill()
	sigs := make(chan os.Signal, 1)
	if got := waitOrKill(func() (int, error) { return 3, nil }, k.kill, sigs, time.Second); got != 3 {
		t.Fatalf("status = %d, want 3", got)
	}
	if c := k.got(); len(c) != 0 {
		t.Fatalf("kill called: %v", c)
	}
}

func TestWaitOrKillTermThenExit(t *testing.T) {
	k := newFakeKill()
	sigs := make(chan os.Signal, 1)
	sigs <- syscall.SIGTERM
	wait := func() (int, error) {
		<-k.ch // exits once TERM is delivered
		return 143, nil
	}
	if got := waitOrKill(wait, k.kill, sigs, 5*time.Second); got != 143 {
		t.Fatalf("status = %d, want 143", got)
	}
	if c := k.got(); !reflect.DeepEqual(c, []string{"TERM"}) {
		t.Fatalf("kill calls = %v, want [TERM]", c)
	}
}

func TestWaitOrKillTermIgnored(t *testing.T) {
	k := newFakeKill()
	sigs := make(chan os.Signal, 1)
	sigs <- syscall.SIGTERM
	wait := func() (int, error) {
		for s := range k.ch {
			if s == "KILL" {
				return 137, nil
			}
		}
		return 0, nil
	}
	if got := waitOrKill(wait, k.kill, sigs, 50*time.Millisecond); got != 137 {
		t.Fatalf("status = %d, want 137", got)
	}
	if c := k.got(); !reflect.DeepEqual(c, []string{"TERM", "KILL"}) {
		t.Fatalf("kill calls = %v, want [TERM KILL]", c)
	}
}

// An orphan reparented to us (subreaper) is reaped while we wait for the container pid.
func TestReapUntilReapsOrphans(t *testing.T) {
	if err := setSubreaper(1); err != nil {
		t.Fatal(err)
	}
	// sh exits at once; its background sleep becomes our child and exits before main does
	orphaner := exec.Command("sh", "-c", "sleep 0.2 & exit 0")
	main := exec.Command("sh", "-c", "sleep 1; exit 3")
	if err := orphaner.Start(); err != nil {
		t.Fatal(err)
	}
	if err := main.Start(); err != nil {
		t.Fatal(err)
	}
	status, err := reapUntil(main.Process.Pid)
	if err != nil || status != 3 {
		t.Fatalf("reapUntil = %d, %v; want 3, nil", status, err)
	}
	// no children left, not even zombies
	if _, err := syscall.Wait4(-1, nil, syscall.WNOHANG, nil); err != syscall.ECHILD {
		t.Fatalf("children remain after reapUntil: Wait4 err = %v", err)
	}
}

// A malformed runtime.json makes upstream getRuntimeConfig log.Fatal; oneshot must still exit 0.
func TestOneshotMalformedRuntimeExitsZero(t *testing.T) {
	if dir := os.Getenv("ONESHOT_TEST_DIR"); dir != "" {
		os.Exit(oneshotCmd([]string{dir}))
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "runtime.json"), []byte("{not json"), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestOneshotMalformedRuntimeExitsZero$")
	cmd.Env = append(os.Environ(), "ONESHOT_TEST_DIR="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("oneshot exited non-zero: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "Cannot parse runtime config") {
		t.Fatalf("expected the fatal message to be logged, got:\n%s", out)
	}
}
