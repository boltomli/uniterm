package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSupplyChainPolicy guards the dependency policy documented in
// third_party/README.md:
//   - go.mod may only replace modules with in-repo copies under third_party/;
//   - every replaced module has a third_party/modules.json entry with upstream
//     provenance and a matching module path;
//   - frontend dependencies never point at remote personal forks / git URLs,
//     and @ys-ll/* packages are only allowed as vendored file: tarballs.
//
// This is intentionally a plain Go test so it runs on every go test ./...
// without needing Python or network access.
func TestSupplyChainPolicy(t *testing.T) {
	goModBytes, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	replaced := map[string]string{} // module -> local dir (e.g. third_party/ftp)
	for _, raw := range strings.Split(string(goModBytes), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "module ") {
			continue
		}
		if strings.Contains(line, "github.com/ys-ll/") {
			t.Errorf("go.mod must not depend on a personal ys-ll fork: %q", line)
		}
		if !strings.HasPrefix(line, "replace ") {
			continue
		}
		fields := strings.Fields(line)
		arrow := -1
		for i, f := range fields {
			if f == "=>" {
				arrow = i
				break
			}
		}
		if arrow < 1 || arrow+1 >= len(fields) {
			t.Fatalf("unparsable replace directive: %q", line)
		}
		module := fields[1]
		target := fields[arrow+1]
		rightVersion := ""
		if arrow+2 < len(fields) {
			rightVersion = fields[arrow+2]
		}
		if !strings.HasPrefix(target, "./third_party/") || rightVersion != "" {
			t.Errorf("replace must target an in-repo third_party copy, got: %q", line)
			continue
		}
		replaced[module] = strings.TrimPrefix(target, "./")
	}

	var manifest struct {
		Modules []struct {
			Module          string   `json:"module"`
			Dir             string   `json:"dir"`
			Upstream        string   `json:"upstream"`
			UpstreamVersion string   `json:"upstream_version"`
			UpstreamCommit  string   `json:"upstream_commit"`
			License         string   `json:"license"`
			Patches         []string `json:"patches"`
		} `json:"modules"`
	}
	manifestBytes, err := os.ReadFile(filepath.Join("third_party", "modules.json"))
	if err != nil {
		t.Fatalf("read third_party/modules.json: %v", err)
	}
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("parse third_party/modules.json: %v", err)
	}
	manifestDirs := map[string]string{}
	for _, m := range manifest.Modules {
		if m.Module == "" || m.Dir == "" || m.Upstream == "" || m.UpstreamVersion == "" || m.License == "" {
			t.Errorf("incomplete third_party/modules.json entry: %+v", m)
			continue
		}
		if !strings.HasPrefix(m.UpstreamVersion, "v") {
			t.Errorf("%s: upstream_version %q must look like a Go version", m.Module, m.UpstreamVersion)
		}
		if _, ok := manifestDirs[m.Module]; ok {
			t.Errorf("duplicate modules.json entry for %s", m.Module)
		}
		manifestDirs[m.Module] = m.Dir
		if replaced[m.Module] != m.Dir {
			t.Errorf("replace target for %s is %q, manifest says %q", m.Module, replaced[m.Module], m.Dir)
		}
		if strings.Contains(m.Dir, "ys-ll") {
			t.Errorf("third_party dir must not be named after a personal fork: %q", m.Dir)
		}
		modPath := filepath.Join(filepath.FromSlash(m.Dir), "go.mod")
		b, err := os.ReadFile(modPath)
		if err != nil {
			t.Errorf("%s: missing %s: %v", m.Module, modPath, err)
			continue
		}
		modText := strings.ReplaceAll(string(b), "\r\n", "\n")
		if !strings.Contains(modText, "module "+m.Module+"\n") {
			t.Errorf("%s: %s does not declare module %s", m.Module, modPath, m.Module)
		}
	}
	for module, dir := range replaced {
		if _, ok := manifestDirs[module]; !ok {
			t.Errorf("replace %s => ./%s has no third_party/modules.json entry", module, dir)
		}
	}

	// Frontend dependency specs.
	pkgBytes, err := os.ReadFile(filepath.Join("frontend", "package.json"))
	if err != nil {
		t.Fatalf("read frontend/package.json: %v", err)
	}
	var pkg struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if err := json.Unmarshal(pkgBytes, &pkg); err != nil {
		t.Fatalf("parse frontend/package.json: %v", err)
	}
	sections := map[string]map[string]string{
		"dependencies":         pkg.Dependencies,
		"devDependencies":      pkg.DevDependencies,
		"optionalDependencies": pkg.OptionalDependencies,
	}
	for section, deps := range sections {
		for name, spec := range deps {
			lower := strings.ToLower(spec)
			for _, forbidden := range []string{"github:", "git+", "http://", "https://", "git://"} {
				if strings.HasPrefix(lower, forbidden) {
					t.Errorf("frontend %s %s uses remote non-registry spec %q", section, name, spec)
				}
			}
			if strings.HasPrefix(name, "@ys-ll/") && !strings.HasPrefix(spec, "file:vendor/") {
				t.Errorf("frontend %s %s must be a vendored file: tarball, got %q", section, name, spec)
			}
			if strings.HasPrefix(spec, "file:") {
				target := filepath.Join("frontend", filepath.FromSlash(strings.TrimPrefix(spec, "file:")))
				if !strings.HasSuffix(target, ".tgz") {
					t.Errorf("frontend %s %s: file: spec must point at a .tgz tarball: %q", section, name, spec)
				}
				if _, err := os.Stat(target); err != nil {
					t.Errorf("frontend %s %s: vendored tarball missing: %v", section, name, err)
				}
			}
		}
	}
}
