package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// pathGrantSet records filesystem paths the user explicitly chose: through a
// native file dialog, an OS file drop, or the persisted zmodem download
// directory loaded from disk. The raw file bindings (ReadFileBase64 and
// friends) refuse anything else, so those bindings cannot read or write
// files the user never selected — the dialogs, drops, and persisted settings
// are the trust boundary. Containment under a granted directory is lexical,
// so a remote-controlled transfer filename containing "../" cannot escape
// the chosen folder.
//
// Scope: this model covers only the raw dialog/drop-driven bindings. The
// SFTP local pane (the two-pane file manager: browse, edit, transfer) is a
// separate session-scoped feature whose paths come from the pane's own
// navigation; it operates outside the grant set by design.
type pathGrantSet struct {
	mu    sync.Mutex
	files map[string]struct{}
	dirs  map[string]struct{}
}

var fileGrants = pathGrantSet{
	files: map[string]struct{}{},
	dirs:  map[string]struct{}{},
}

// addFile grants exact file paths (dialog results, dropped files).
func (g *pathGrantSet) addFile(paths ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, p := range paths {
		if p == "" {
			continue
		}
		g.files[filepath.Clean(p)] = struct{}{}
	}
}

// addDir grants every path lexically contained in dir (directory dialogs,
// the configured zmodem download directory).
func (g *pathGrantSet) addDir(dir string) {
	if dir == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.dirs[filepath.Clean(dir)] = struct{}{}
}

// allows reports whether path is granted: an exact file grant, or a path
// strictly inside a granted directory.
func (g *pathGrantSet) allows(path string) bool {
	clean := filepath.Clean(path)
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.files[clean]; ok {
		return true
	}
	for dir := range g.dirs {
		rel, err := filepath.Rel(dir, clean)
		if err != nil {
			continue
		}
		if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		return true
	}
	return false
}

// requireFileGrant gates a raw file binding before it touches the disk.
func requireFileGrant(path string) error {
	if path == "" {
		return fmt.Errorf("empty path")
	}
	if !fileGrants.allows(path) {
		return fmt.Errorf("path not selected by a file dialog: %s", path)
	}
	return nil
}

// requireDesktopFileGrant is requireFileGrant for the raw-path bindings that
// also serve the headless server build (DB export/import preview, container
// image load). On desktop and Android the path names a file on the operator's
// own disk, so the dialog/drop grant set is the boundary (X-39e51c9820). The
// server build has no operator dialog — a browser upload is staged into the
// tenant home by the worker — so it relies on tenant path confinement
// (app_confine.go) instead.
func requireDesktopFileGrant(path string) error {
	if serverMode {
		return nil
	}
	return requireFileGrant(path)
}

// dirList snapshots the granted directories (F-04): callers re-check
// containment against them after resolving symlinks.
func (g *pathGrantSet) dirList() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]string, 0, len(g.dirs))
	for d := range g.dirs {
		out = append(out, d)
	}
	return out
}

// allowsExactFile reports whether path is an exact file grant (dialog/drop
// picked this very file), independent of any directory containment.
func (g *pathGrantSet) allowsExactFile(path string) bool {
	clean := filepath.Clean(path)
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.files[clean]
	return ok
}

// isLocalRootDir reports whether dir is a filesystem / share root: "/",
// "C:\\" or a UNC share root. Granting one of those would grant the whole
// disk, so directory dialogs refuse to hand them out (F-04).
func isLocalRootDir(dir string) bool {
	clean := filepath.Clean(dir)
	vol := filepath.VolumeName(clean)
	rest := strings.TrimPrefix(clean, vol)
	return rest == "" || rest == "/" || rest == string(filepath.Separator)
}

// allowsDir reports whether dir is a granted directory itself or lexically
// inside one. Unlike allows (files must sit strictly inside a granted dir),
// the granted directory itself counts: directory-scoped bindings configure
// the directory the user picked, not a file within it.
func (g *pathGrantSet) allowsDir(dir string) bool {
	clean := filepath.Clean(dir)
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.files[clean]; ok {
		return true
	}
	for d := range g.dirs {
		rel, err := filepath.Rel(d, clean)
		if err != nil {
			continue
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		return true
	}
	return false
}

// requireDirGrant gates a binding that configures or writes into a whole
// directory (the session-log directory override, a caller-pinned log dir).
func requireDirGrant(dir string) error {
	if dir == "" {
		return fmt.Errorf("empty path")
	}
	if !fileGrants.allowsDir(dir) {
		return fmt.Errorf("path not selected by a file dialog: %s", dir)
	}
	return nil
}

// rejectDotDotPath refuses any path containing a ".." segment. Transfer
// bindings that join a remote-controlled filename onto a chosen local
// directory (SftpGet) or a browsed pane directory cannot rely on grants
// alone — the crafted name itself must not walk out of its base directory.
func rejectDotDotPath(path string) error {
	for _, seg := range strings.Split(filepath.ToSlash(path), "/") {
		if seg == ".." {
			return fmt.Errorf("path contains .. segment: %s", path)
		}
	}
	return nil
}

// sameCleanPath compares two paths after cleaning, case-insensitively on the
// platforms whose filesystems are case-insensitive. Used to tell "the value the
// operator already picked is unchanged" apart from "the caller is trying to
// repoint a trusted directory" (X-12c4c50c90).
func sameCleanPath(a, b string) bool {
	ca, cb := filepath.Clean(strings.TrimSpace(a)), filepath.Clean(strings.TrimSpace(b))
	if ca == cb {
		return true
	}
	switch runtime.GOOS {
	case "windows", "darwin":
		return strings.EqualFold(ca, cb)
	}
	return false
}
