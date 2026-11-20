package goss

import (
    "log"
    "net/http"
    "net/http/httptest"
    "path/filepath"
    "runtime"
    "strings"
    "sync"
    "sync/atomic"
    "testing"
    "time"

    "github.com/goss-org/goss/util"
)

type refreshLog struct {
    mu *sync.Mutex
    refreshes atomic.Int32
    unlocked atomic.Bool
}

func (l *refreshLog) Write(p []byte) (int, error) {
    if strings.Contains(string(p), "Stale cache[res]") {
        l.refreshes.Add(1)
        // This makes the regression deterministic even if the scheduler serializes requests.
        if l.mu.TryLock() {
            l.mu.Unlock()
            l.unlocked.Store(true)
        }
    }
    return len(p), nil
}

func TestServeConcurrentExpiry(t *testing.T) {
    cfg, err := util.NewConfig(
        util.WithSpecFile(filepath.Join("testdata", "passing.goss.yaml")),
        util.WithCache(5*time.Second),
        util.WithOutputFormat("json"),
    )
    if err != nil { t.Fatal(err) }
    h, err := newHealthHandler(cfg)
    if err != nil { t.Fatal(err) }
    record := &refreshLog{mu: h.gossMu}
    old := log.Writer()
    log.SetOutput(record)
    defer log.SetOutput(old)

    warm := httptest.NewRecorder()
    h.ServeHTTP(warm, httptest.NewRequest("GET", cfg.Endpoint, nil))
    if warm.Code != http.StatusOK { t.Fatalf("warm response: %d", warm.Code) }
    cached, ok := h.cache.Get("res")
    if !ok { t.Fatal("warm result not cached") }
    // Expire a real positive-TTL entry, rather than treating zero TTL as uncached.
    h.cache.Set("res", cached, time.Nanosecond)
    deadline := time.Now().Add(time.Second)
    for {
        if _, ok := h.cache.Get("res"); !ok { break }
        if time.Now().After(deadline) { t.Fatal("cache did not expire") }
        runtime.Gosched()
    }
    record.refreshes.Store(0)
    record.unlocked.Store(false)
    const clients = 32
    start := make(chan struct{})
    codes := make(chan int, clients)
    var wg sync.WaitGroup
    for i := 0; i < clients; i++ {
        wg.Add(1)
        go func() {
            defer wg.Done()
            <-start
            response := httptest.NewRecorder()
            h.ServeHTTP(response, httptest.NewRequest("GET", cfg.Endpoint, nil))
            codes <- response.Code
        }()
    }
    close(start)
    wg.Wait()
    close(codes)
    for code := range codes {
        if code != http.StatusOK { t.Errorf("concurrent response: %d", code) }
    }
    if record.unlocked.Load() { t.Fatal("cache refresh ran outside shared mutex") }
    if n := record.refreshes.Load(); n != 1 { t.Fatalf("expired cache refreshed %d times, want 1", n) }
}
