package lsproc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type daemonDiscoveryInfo struct {
	PID       int    `json:"pid"`
	HTTPSPort int    `json:"httpsPort"`
	HTTPPort  int    `json:"httpPort"`
	LSPPort   int    `json:"lspPort"`
	LSVersion string `json:"lsVersion"`
	CSRFToken string `json:"csrfToken"`
}

// Test seams; nil/empty in production.
var (
	daemonDirOverride  string
	daemonAliveFn      func(int) bool
	daemonVerifyPortFn func(port int, csrfToken string) bool
)

func isPathWithinDir(parent, child string) bool {
	if parent == "" || child == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(parent), filepath.Clean(child))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// daemonDiscoveryDirs returns the ordered, symlink-deduplicated list of daemon
// discovery directories to scan for {hub,ls}_*.json files. Precedence:
//  1. AGY_ANTIGRAVITY_DATA_DIR/daemon (explicit user override)
//  2. ANTIGRAVITY_APP_DATA_DIR/daemon (when within the current $HOME)
//  3. ~/.gemini/antigravity/daemon (Antigravity Desktop / primary)
//  4. ~/.gemini/antigravity-cli/daemon (Antigravity CLI / agy fallback)
func daemonDiscoveryDirs() []string {
	if daemonDirOverride != "" {
		return []string{daemonDirOverride}
	}

	home, _ := os.UserHomeDir()
	var candidates []string
	if customDir := strings.TrimSpace(os.Getenv("AGY_ANTIGRAVITY_DATA_DIR")); customDir != "" {
		candidates = append(candidates, filepath.Join(filepath.Clean(customDir), "daemon"))
	}
	if envDir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR")); envDir != "" && (home == "" || isPathWithinDir(home, envDir)) {
		candidates = append(candidates, filepath.Join(filepath.Clean(envDir), "daemon"))
	}
	if home != "" {
		candidates = append(candidates,
			filepath.Join(home, ".gemini", "antigravity", "daemon"),
			filepath.Join(home, ".gemini", "antigravity-cli", "daemon"),
		)
	}

	seen := make(map[string]struct{}, len(candidates))
	dirs := make([]string, 0, len(candidates))
	for _, dir := range candidates {
		key := filepath.Clean(dir)
		if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != "" {
			key = filepath.Clean(resolved)
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		dirs = append(dirs, dir)
	}
	return dirs
}

func daemonProcessAlive(pid int) bool {
	if daemonAliveFn != nil {
		return daemonAliveFn(pid)
	}
	return isProcessAlive(pid)
}

// resolveDaemonEndpoint returns the preferred scheme and port from a daemon
// discovery file. Antigravity 2.42.0+ desktop instances set httpsPort to 0 and
// serve strictly over httpPort.
func resolveDaemonEndpoint(d daemonDiscoveryInfo) (scheme string, port int) {
	if d.HTTPSPort > 0 {
		return "https", d.HTTPSPort
	}
	if d.HTTPPort > 0 {
		return "http", d.HTTPPort
	}
	return "", 0
}

func verifyDaemonInstance(port int, csrfToken string) bool {
	return verifyDaemonInstanceScheme("https", port, csrfToken)
}

func verifyDaemonInstanceScheme(scheme string, port int, csrfToken string) bool {
	if daemonVerifyPortFn != nil {
		return daemonVerifyPortFn(port, csrfToken)
	}
	if scheme == "" {
		scheme = "https"
	}
	return servesWebUIScheme(scheme, port) && verifyGetStatus(scheme, port, csrfToken)
}

func verifyGetStatus(scheme string, port int, csrfToken string) bool {
	if scheme == "" {
		scheme = "https"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	url := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetStatus", scheme, port)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBufferString("{}"))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if csrfToken != "" {
		req.Header.Set(CSRFHeader, csrfToken)
	}

	resp, err := probeClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode == http.StatusOK
}

// findFromDaemon inspects {hub,ls}_*.json discovery files written under
// ~/.gemini/antigravity/daemon (and ~/.gemini/antigravity-cli/daemon) by the
// Antigravity desktop app and daemon modes. Since Antigravity 2.34.0, the
// desktop app no longer exposes --csrf_token on the command line, but still
// writes its pid, port, and user-private csrfToken to these 0600 files.
//
// When filter.BinaryPath is set (serve mode targeting a specific managed
// binary), daemon discovery is skipped so serve mode does not adopt a desktop
// app's language server.
func findFromDaemon(filter Filter) *Instance {
	if filter.BinaryPath != "" {
		return nil
	}

	daemonDirs := daemonDiscoveryDirs()
	if len(daemonDirs) == 0 {
		return nil
	}

	type fileEntry struct {
		path       string
		sourceRank int
		isHub      bool
		modTime    time.Time
	}

	seenFiles := make(map[string]struct{})
	var entries []fileEntry
	for rank, daemonDir := range daemonDirs {
		for _, pattern := range []string{"hub_*.json", "ls_*.json"} {
			matches, err := filepath.Glob(filepath.Join(daemonDir, pattern))
			if err != nil {
				continue
			}
			for _, f := range matches {
				key := filepath.Clean(f)
				if resolved, err := filepath.EvalSymlinks(f); err == nil && resolved != "" {
					key = filepath.Clean(resolved)
				}
				if _, dup := seenFiles[key]; dup {
					continue
				}
				seenFiles[key] = struct{}{}

				st, err := os.Stat(f)
				if err != nil || st.IsDir() {
					continue
				}
				entries = append(entries, fileEntry{
					path:       f,
					sourceRank: rank,
					isHub:      strings.HasPrefix(filepath.Base(f), "hub_"),
					modTime:    st.ModTime(),
				})
			}
		}
	}
	if len(entries) == 0 {
		return nil
	}

	sort.Slice(entries, func(a, b int) bool {
		if entries[a].sourceRank != entries[b].sourceRank {
			return entries[a].sourceRank < entries[b].sourceRank
		}
		if entries[a].isHub != entries[b].isHub {
			return entries[a].isHub
		}
		return entries[a].modTime.After(entries[b].modTime)
	})

	for _, entry := range entries {
		data, err := os.ReadFile(entry.path)
		if err != nil {
			continue
		}
		var d daemonDiscoveryInfo
		if err := json.Unmarshal(data, &d); err != nil {
			continue
		}
		scheme, port := resolveDaemonEndpoint(d)
		if port <= 0 || d.CSRFToken == "" {
			continue
		}
		if filter.PID != 0 && d.PID != filter.PID {
			continue
		}
		if d.PID > 0 && !daemonProcessAlive(d.PID) {
			continue
		}
		if verifyDaemonInstanceScheme(scheme, port, d.CSRFToken) {
			return &Instance{
				PID:       d.PID,
				Port:      port,
				CSRFToken: d.CSRFToken,
				Scheme:    scheme,
			}
		}
	}
	return nil
}

// hasNewerDaemonInstance reports whether a live, verified daemon discovery file
// now points to a different (PID, Port, CSRFToken) than current. In the common
// steady-state case where the top live file matches current, it returns false
// without making any network calls.
func hasNewerDaemonInstance(current *Instance) bool {
	if current == nil {
		return false
	}

	daemonDirs := daemonDiscoveryDirs()
	if len(daemonDirs) == 0 {
		return false
	}

	type fileEntry struct {
		path       string
		sourceRank int
		isHub      bool
		modTime    time.Time
	}

	seenFiles := make(map[string]struct{})
	var entries []fileEntry
	for rank, daemonDir := range daemonDirs {
		for _, pattern := range []string{"hub_*.json", "ls_*.json"} {
			matches, err := filepath.Glob(filepath.Join(daemonDir, pattern))
			if err != nil {
				continue
			}
			for _, f := range matches {
				key := filepath.Clean(f)
				if resolved, err := filepath.EvalSymlinks(f); err == nil && resolved != "" {
					key = filepath.Clean(resolved)
				}
				if _, dup := seenFiles[key]; dup {
					continue
				}
				seenFiles[key] = struct{}{}

				st, err := os.Stat(f)
				if err != nil || st.IsDir() {
					continue
				}
				entries = append(entries, fileEntry{
					path:       f,
					sourceRank: rank,
					isHub:      strings.HasPrefix(filepath.Base(f), "hub_"),
					modTime:    st.ModTime(),
				})
			}
		}
	}
	if len(entries) == 0 {
		return false
	}

	sort.Slice(entries, func(a, b int) bool {
		if entries[a].sourceRank != entries[b].sourceRank {
			return entries[a].sourceRank < entries[b].sourceRank
		}
		if entries[a].isHub != entries[b].isHub {
			return entries[a].isHub
		}
		return entries[a].modTime.After(entries[b].modTime)
	})

	for _, entry := range entries {
		data, err := os.ReadFile(entry.path)
		if err != nil {
			continue
		}
		var d daemonDiscoveryInfo
		if err := json.Unmarshal(data, &d); err != nil {
			continue
		}
		scheme, port := resolveDaemonEndpoint(d)
		if port <= 0 || d.CSRFToken == "" {
			continue
		}
		if d.PID > 0 && !daemonProcessAlive(d.PID) {
			continue
		}
		if d.PID == current.PID && port == current.Port && scheme == current.EffectiveScheme() && d.CSRFToken == current.CSRFToken {
			return false
		}
		if verifyDaemonInstanceScheme(scheme, port, d.CSRFToken) {
			return true
		}
	}
	return false
}

// WatchInstance monitors a desktop language server instance and closes the
// returned channel when the process exits or a newer verified daemon discovery
// instance replaces it. When ctx is cancelled first, the goroutine exits
// without closing the channel.
func WatchInstance(ctx context.Context, current *Instance, pollInterval time.Duration) <-chan struct{} {
	if current == nil {
		return nil
	}
	if pollInterval <= 0 {
		pollInterval = 2 * time.Second
	}
	changed := func() bool {
		if current.PID > 0 && !daemonProcessAlive(current.PID) {
			return true
		}
		return hasNewerDaemonInstance(current)
	}

	done := make(chan struct{})
	go func() {
		if changed() {
			close(done)
			return
		}
		ticker := time.NewTicker(pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if changed() {
					close(done)
					return
				}
			}
		}
	}()
	return done
}
