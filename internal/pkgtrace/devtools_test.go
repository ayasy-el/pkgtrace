package pkgtrace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCargoDetectorCrates2AndToml(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cargoHome := filepath.Join(home, ".cargo")
	binDir := filepath.Join(cargoHome, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bin := range []string{"alpha", "beta", "gamma"} {
		if err := os.WriteFile(filepath.Join(binDir, bin), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CARGO_HOME", cargoHome)
	t.Setenv("PATH", binDir)

	manifest := `{"installs":{` +
		`"alpha 1.2.3 (registry+https://github.com/rust-lang/crates.io-index)":{"bins":["alpha"]},` +
		`"beta 0.1.0 (git+https://example.com/beta#abc123)":{"bins":["beta"]},` +
		`"gamma 0.5.0 (path+/tmp/gamma)":{"bins":["gamma"]}}}`
	if err := os.WriteFile(filepath.Join(cargoHome, ".crates2.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	d := cargoDetector(context.Background())
	if d.coverage.Status != "available" || d.coverage.Coverage != "complete" || len(d.packages) != 3 {
		t.Fatalf("unexpected cargo discovery: status=%s cov=%s count=%d warnings=%v",
			d.coverage.Status, d.coverage.Coverage, len(d.packages), d.warnings)
	}
	want := map[string]struct{ version, source string }{
		"alpha": {"1.2.3", "crates.io"},
		"beta":  {"0.1.0", "git"},
		"gamma": {"0.5.0", "local"},
	}
	for _, p := range d.packages {
		exp, ok := want[p.Name]
		if !ok {
			t.Fatalf("unexpected package %s", p.Name)
		}
		if str(p.Version) != exp.version || str(p.Source) != exp.source || p.Reason != "explicit" || p.Scope != "user" {
			t.Fatalf("unexpected package %s: %+v", p.Name, p)
		}
		if p.Path == nil || p.Active == nil || !*p.Active {
			t.Fatalf("expected active path for %s: path=%v active=%v", p.Name, p.Path, p.Active)
		}
	}

	// Verify .crates.toml fallback when .crates2.json is absent.
	if err := os.Remove(filepath.Join(cargoHome, ".crates2.json")); err != nil {
		t.Fatal(err)
	}
	toml := "[v1]\n\"alpha 2.0.0 (registry+https://github.com/rust-lang/crates.io-index)\" = [\"alpha\"]\n"
	if err := os.WriteFile(filepath.Join(cargoHome, ".crates.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	d2 := cargoDetector(context.Background())
	if len(d2.packages) != 1 || str(d2.packages[0].Version) != "2.0.0" {
		t.Fatalf("unexpected toml fallback: %+v", d2)
	}
}

func TestCargoDetectorMalformedManifest(t *testing.T) {
	cargoHome := t.TempDir()
	t.Setenv("CARGO_HOME", cargoHome)
	if err := os.WriteFile(filepath.Join(cargoHome, ".crates2.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := cargoDetector(context.Background())
	if d.coverage.Coverage != "partial" || len(d.warnings) == 0 {
		t.Fatalf("expected partial coverage with warning, got %+v", d)
	}
}

func TestNPMDetectorRegularAndScoped(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	prefix := filepath.Join(home, ".npm-global")
	binDir := filepath.Join(prefix, "bin")
	modulesDir := filepath.Join(prefix, "lib", "node_modules")
	t.Setenv("NPM_CONFIG_PREFIX", prefix)
	t.Setenv("PATH", binDir)

	pkgA := filepath.Join(modulesDir, "tool-a")
	pkgB := filepath.Join(modulesDir, "@scope", "tool-b")
	for _, dir := range []string{binDir, pkgA, pkgB} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	entryA := filepath.Join(pkgA, "cli.js")
	entryB := filepath.Join(pkgB, "index.js")
	for _, f := range []string{entryA, entryB} {
		if err := os.WriteFile(f, []byte("#!/usr/bin/env node\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(pkgA, "package.json"), []byte(`{"name":"tool-a","version":"1.0.0","description":"Tool A","bin":{"ta":"cli.js"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgB, "package.json"), []byte(`{"name":"@scope/tool-b","version":"2.3.4","bin":"index.js"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(entryA, filepath.Join(binDir, "ta")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(entryB, filepath.Join(binDir, "tool-b")); err != nil {
		t.Fatal(err)
	}

	d := npmDetector(context.Background())
	if d.coverage.Status != "available" {
		t.Fatalf("expected npm available, got %+v", d.coverage)
	}
	found := map[string]*Package{}
	for _, p := range d.packages {
		found[p.Name] = p
	}
	a := found["tool-a"]
	if a == nil || str(a.Version) != "1.0.0" || str(a.Description) != "Tool A" || a.Scope != "user" || a.Path == nil || !strings.HasSuffix(*a.Path, "/ta") {
		t.Fatalf("unexpected tool-a: %+v", a)
	}
	b := found["@scope/tool-b"]
	if b == nil || str(b.Version) != "2.3.4" || b.Path == nil || !strings.HasSuffix(*b.Path, "/tool-b") {
		t.Fatalf("unexpected @scope/tool-b: %+v", b)
	}
}

func TestGoDetectorMissingAndScriptIgnored(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GOPATH", filepath.Join(home, "gopath"))
	gobin := filepath.Join(home, "gobin")
	t.Setenv("GOBIN", gobin)

	d := goDetector(context.Background())
	if d.coverage.Status != "unavailable" {
		t.Fatalf("expected unavailable when GOBIN missing, got %+v", d.coverage)
	}
	if err := os.MkdirAll(gobin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gobin, "script.sh"), []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	d2 := goDetector(context.Background())
	if d2.coverage.Status != "available" || len(d2.packages) != 0 {
		t.Fatalf("expected non-Go script ignored, got status=%s count=%d", d2.coverage.Status, len(d2.packages))
	}
}
