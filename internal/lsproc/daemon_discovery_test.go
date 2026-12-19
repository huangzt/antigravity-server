package lsproc

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func writeDaemonFile(t *testing.T, dir, name string, info daemonDiscoveryInfo, modTime time.Time) string {
	t.Helper()
	data, err := json.Marshal(info)
	if err != nil {
		t.Fatalf("marshal daemon info: %v", err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	if !modTime.IsZero() {
		if err := os.Chtimes(p, modTime, modTime); err != nil {
			t.Fatalf("chtimes %s: %v", p, err)
		}
	}
	return p
}

func TestFindFromDaemonPrecedenceAndStaleSkip(t *testing.T) {
	dir := t.TempDir()
	oldOverride := daemonDirOverride
	oldAlive := daemonAliveFn
	oldVerify := daemonVerifyPortFn
	t.Cleanup(func() {
		daemonDirOverride = oldOverride
		daemonAliveFn = oldAlive
		daemonVerifyPortFn = oldVerify
	})
	daemonDirOverride = dir

	now := time.Now()
	// Stale dead hub file (newest, but PID 101 is dead)
	writeDaemonFile(t, dir, "hub_10001.json", daemonDiscoveryInfo{
		PID: 101, HTTPSPort: 10000, CSRFToken: "dead-tok",
	}, now)
	// Alive ls file (newer than live hub, but hub_* takes priority over ls_*)
	writeDaemonFile(t, dir, "ls_20001.json", daemonDiscoveryInfo{
		PID: 202, HTTPSPort: 20000, CSRFToken: "ls-tok",
	}, now.Add(-time.Minute))
	// Alive hub file
	writeDaemonFile(t, dir, "hub_30001.json", daemonDiscoveryInfo{
		PID: 303, HTTPSPort: 30000, CSRFToken: "hub-tok",
	}, now.Add(-2*time.Minute))

	daemonAliveFn = func(pid int) bool {
		return pid == 202 || pid == 303
	}
	daemonVerifyPortFn = func(port int, csrfToken string) bool {
		return (port == 20000 && csrfToken == "ls-tok") || (port == 30000 && csrfToken == "hub-tok")
	}

	got := findFromDaemon(Filter{})
	if got == nil {
		t.Fatal("expected daemon instance, got nil")
	}
	if got.PID != 303 || got.Port != 30000 || got.CSRFToken != "hub-tok" {
		t.Fatalf("got %+v, want PID=303 Port=30000 CSRFToken=hub-tok", got)
	}

	// PID filter selects ls_20001
	gotPID := findFromDaemon(Filter{PID: 202})
	if gotPID == nil || gotPID.PID != 202 || gotPID.Port != 20000 || gotPID.CSRFToken != "ls-tok" {
		t.Fatalf("PID filter got %+v, want PID=202", gotPID)
	}

	// BinaryPath filter skips daemon discovery so serve mode does not hijack desktop app
	if gotBin := findFromDaemon(Filter{BinaryPath: "/opt/agy-server/language_server"}); gotBin != nil {
		t.Fatalf("BinaryPath filter should skip daemon discovery, got %+v", gotBin)
	}
}

func TestVerifyDaemonInstanceChecksWebUIAndCSRF(t *testing.T) {
	const wantToken = "test-daemon-csrf-token"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><script>window.__APP_CONFIG__={};</script>`))
		case "/exa.language_server_pb.LanguageServerService/GetStatus":
			if r.Header.Get(CSRFHeader) != wantToken {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	port := srv.Listener.Addr().(*net.TCPAddr).Port

	if !verifyDaemonInstance(port, wantToken) {
		t.Fatal("expected valid token + WebUI server to verify")
	}
	if verifyDaemonInstance(port, "wrong-token") {
		t.Fatal("expected wrong CSRF token to fail verification")
	}
}

func TestFindFromDaemonHTTPOnlyFallback(t *testing.T) {
	const wantToken = "http-only-daemon-token"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><script>window.__APP_CONFIG__={};</script>`))
		case "/exa.language_server_pb.LanguageServerService/GetStatus":
			if r.Header.Get(CSRFHeader) != wantToken {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	port := srv.Listener.Addr().(*net.TCPAddr).Port

	dir := t.TempDir()
	oldOverride := daemonDirOverride
	oldAlive := daemonAliveFn
	oldVerify := daemonVerifyPortFn
	t.Cleanup(func() {
		daemonDirOverride = oldOverride
		daemonAliveFn = oldAlive
		daemonVerifyPortFn = oldVerify
	})
	daemonDirOverride = dir
	daemonAliveFn = func(pid int) bool { return pid == 777 }
	daemonVerifyPortFn = nil

	writeDaemonFile(t, dir, "hub_777.json", daemonDiscoveryInfo{
		PID: 777, HTTPSPort: 0, HTTPPort: port, LSVersion: "2.42.0", CSRFToken: wantToken,
	}, time.Now())

	got := findFromDaemon(Filter{})
	if got == nil {
		t.Fatal("expected HTTP-only daemon instance to be discovered")
	}
	if got.PID != 777 || got.Port != port || got.Scheme != "http" || got.CSRFToken != wantToken {
		t.Fatalf("got %+v, want PID=777 Port=%d Scheme=http CSRFToken=%s", got, port, wantToken)
	}
	wantURL := "http://127.0.0.1:" + srv.Listener.Addr().String()[len("127.0.0.1:"):]
	if got.BaseURL() != wantURL {
		t.Fatalf("BaseURL() = %q, want %q", got.BaseURL(), wantURL)
	}

	// Steady state should match without treating the HTTP instance as a replacement.
	if hasNewerDaemonInstance(got) {
		t.Fatal("hasNewerDaemonInstance returned true for the same HTTP-only instance")
	}
	// Switching scheme with the same PID/Port/Token must count as a replacement.
	httpsCopy := *got
	httpsCopy.Scheme = "https"
	if !hasNewerDaemonInstance(&httpsCopy) {
		t.Fatal("hasNewerDaemonInstance returned false when scheme changed from https to http")
	}
}

func TestWatchInstanceDetectsPIDExitAndReplacement(t *testing.T) {
	dir := t.TempDir()
	oldOverride := daemonDirOverride
	oldAlive := daemonAliveFn
	oldVerify := daemonVerifyPortFn
	t.Cleanup(func() {
		daemonDirOverride = oldOverride
		daemonAliveFn = oldAlive
		daemonVerifyPortFn = oldVerify
	})
	daemonDirOverride = dir

	now := time.Now()
	writeDaemonFile(t, dir, "hub_50001.json", daemonDiscoveryInfo{
		PID: 500, HTTPSPort: 50000, CSRFToken: "tok-old",
	}, now)

	var pid500Alive atomic.Bool
	pid500Alive.Store(true)
	var verifyCalls atomic.Int32
	daemonAliveFn = func(pid int) bool {
		if pid == 500 {
			return pid500Alive.Load()
		}
		return pid == 600
	}
	daemonVerifyPortFn = func(port int, csrfToken string) bool {
		verifyCalls.Add(1)
		return port == 60000 && csrfToken == "tok-new"
	}

	// Case 1: Steady state should NOT trigger and should NOT hit verifyPort.
	ctx1, cancel1 := context.WithCancel(context.Background())
	current := &Instance{PID: 500, Port: 50000, CSRFToken: "tok-old"}
	ch1 := WatchInstance(ctx1, current, 15*time.Millisecond)
	select {
	case <-ch1:
		t.Fatal("WatchInstance fired unexpectedly while instance was unchanged")
	case <-time.After(50 * time.Millisecond):
	}
	if calls := verifyCalls.Load(); calls != 0 {
		t.Fatalf("expected 0 verify calls in steady state, got %d", calls)
	}

	// Now simulate desktop restart with a newer hub file before PID 500 even dies.
	writeDaemonFile(t, dir, "hub_60001.json", daemonDiscoveryInfo{
		PID: 600, HTTPSPort: 60000, CSRFToken: "tok-new",
	}, now.Add(time.Second))

	select {
	case <-ch1:
	case <-time.After(time.Second):
		t.Fatal("WatchInstance did not detect newer daemon discovery instance")
	}
	cancel1()

	// Case 2: Detect PID exit directly.
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	ch2 := WatchInstance(ctx2, &Instance{PID: 500, Port: 50000, CSRFToken: "tok-old"}, 15*time.Millisecond)
	pid500Alive.Store(false)
	select {
	case <-ch2:
	case <-time.After(time.Second):
		t.Fatal("WatchInstance did not detect PID exit")
	}
}
