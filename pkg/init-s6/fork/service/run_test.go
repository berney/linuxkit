package main

import (
	"os"
	"reflect"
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
