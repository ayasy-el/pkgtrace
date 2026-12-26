package pkgtrace

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestNixManifestAndStoreParsing(t *testing.T) {
	name, ver := parseNixStoreName("/nix/store/0123456789abcdefghijklmnopqrstuv-ripgrep-14.1.1")
	if name != "ripgrep" || ver != "14.1.1" {
		t.Fatalf("unexpected nix store parse: name=%q ver=%q", name, ver)
	}
	dir := t.TempDir()
	manifest := filepath.Join(dir, "manifest.json")
	content := `{"elements":{"ripgrep":{"attrPath":"legacyPackages.x86_64-linux.ripgrep","originalUrl":"flake:nixpkgs","storePaths":["/nix/store/0123456789abcdefghijklmnopqrstuv-ripgrep-14.1.1"]}}}`
	if err := os.WriteFile(manifest, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	pkgs, ok := readNixManifest(manifest, "user")
	if !ok || len(pkgs) != 1 || pkgs[0].Name != "ripgrep" || str(pkgs[0].Version) != "14.1.1" {
		t.Fatalf("unexpected manifest parse: ok=%v pkgs=%+v", ok, pkgs)
	}
}

func TestBrewDetectorCellarAndCask(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	prefix := filepath.Join(home, ".linuxbrew")
	t.Setenv("HOMEBREW_PREFIX", prefix)
	keg := filepath.Join(prefix, "Cellar", "jq", "1.7.1")
	cask := filepath.Join(prefix, "Caskroom", "firefox", "130.0")
	for _, dir := range []string{filepath.Join(keg, "bin"), filepath.Join(prefix, "bin"), cask} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(keg, "INSTALL_RECEIPT.json"), []byte(`{"installed_on_request":true,"source":{"tap":"homebrew/core"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(keg, "bin", "jq"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := brewDetector(context.Background())
	if d.coverage.Status != "available" || len(d.packages) != 2 {
		t.Fatalf("unexpected brew discovery: %+v", d)
	}
	found := map[string]*Package{}
	for _, p := range d.packages {
		found[p.Name] = p
	}
	if found["jq"] == nil || found["jq"].Reason != "explicit" || str(found["jq"].Source) != "homebrew/core" {
		t.Fatalf("unexpected jq formula: %+v", found["jq"])
	}
	if found["firefox"] == nil || str(found["firefox"].Source) != "cask" {
		t.Fatalf("unexpected firefox cask: %+v", found["firefox"])
	}
}

func TestPnpmBunAndMiseDetectors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))

	pnpmPkg := filepath.Join(home, "pnpm", "global", "5", "node_modules", "prettier")
	t.Setenv("PNPM_HOME", filepath.Join(home, "pnpm"))
	if err := os.MkdirAll(pnpmPkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pnpmPkg, "package.json"), []byte(`{"name":"prettier","version":"3.5.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	pd := pnpmDetector(context.Background())
	if len(pd.packages) != 1 || pd.packages[0].Manager != "pnpm" || str(pd.packages[0].Version) != "3.5.0" {
		t.Fatalf("unexpected pnpm discovery: %+v", pd)
	}

	bunGlobal := filepath.Join(home, ".bun", "install", "global")
	bunPkg := filepath.Join(bunGlobal, "node_modules", "tsc")
	bunDep := filepath.Join(bunGlobal, "node_modules", "transitive-dep")
	t.Setenv("BUN_INSTALL", filepath.Join(home, ".bun"))
	for _, dir := range []string{bunPkg, bunDep} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bunGlobal, "package.json"), []byte(`{"dependencies":{"tsc":"5.8.0"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bunPkg, "package.json"), []byte(`{"name":"tsc","version":"5.8.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bunDep, "package.json"), []byte(`{"name":"transitive-dep","version":"1.0.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	bd := bunDetector(context.Background())
	if len(bd.packages) != 1 || bd.packages[0].Manager != "bun" || str(bd.packages[0].Version) != "5.8.0" {
		t.Fatalf("unexpected bun discovery (should filter to top-level): %+v", bd)
	}

	yarnGlobal := filepath.Join(home, "yarn", "global")
	yarnPkg := filepath.Join(yarnGlobal, "node_modules", "eslint")
	t.Setenv("YARN_GLOBAL_FOLDER", yarnGlobal)
	if err := os.MkdirAll(yarnPkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(yarnGlobal, "package.json"), []byte(`{"dependencies":{"eslint":"^9.0.0"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(yarnPkg, "package.json"), []byte(`{"name":"eslint","version":"9.20.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	yd := yarnDetector(context.Background())
	if len(yd.packages) != 1 || yd.packages[0].Manager != "yarn" || str(yd.packages[0].Version) != "9.20.0" {
		t.Fatalf("unexpected yarn discovery: %+v", yd)
	}

	miseRoot := filepath.Join(home, "mise")
	t.Setenv("MISE_DATA_DIR", miseRoot)
	verDir := filepath.Join(miseRoot, "installs", "node", "22.14.0")
	if err := os.MkdirAll(filepath.Join(verDir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(verDir, filepath.Join(miseRoot, "installs", "node", "latest")); err != nil {
		t.Fatal(err)
	}
	md := miseDetector(context.Background())
	if len(md.packages) != 1 || md.packages[0].Name != "node" || str(md.packages[0].Version) != "22.14.0" {
		t.Fatalf("unexpected mise discovery (should skip latest symlink): %+v", md)
	}
}

func TestSnapOwnerLookupAndDNF5Reasons(t *testing.T) {
	if owners := snapOwnerLookup("/snap/bin/autopsy.gui"); !owners["autopsy"] {
		t.Fatalf("expected snap owner autopsy, got %v", owners)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "packages.toml")
	content := "version = \"1.0\"\n\n[packages]\n\"bash.x86_64\" = {reason = \"User\"}\n\"glibc.x86_64\" = {reason = \"Dependency\"}\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	reasons, ok := readDNF5Reasons(path)
	if !ok || reasons["bash.x86_64"] != "User" || reasons["glibc.x86_64"] != "Dependency" {
		t.Fatalf("unexpected libdnf5 reasons: ok=%v reasons=%v", ok, reasons)
	}
}

func TestCrossDistroGraphDPKGAndAPK(t *testing.T) {
	dpkgStatus := `Package: bash
Status: install ok installed
Architecture: amd64
Version: 5.2-1
Depends: libc6 (>= 2.34), libtinfo6 | libncurses6

Package: libc6
Status: install ok installed
Architecture: amd64
Version: 2.36-1

Package: libtinfo6
Status: install ok installed
Architecture: amd64
Version: 6.4-1
`
	pkgs := parseDPKGStatus(dpkgStatus, map[string]bool{"libc6": true, "libtinfo6": true}, true, context.Background())
	g := makeGraph(context.Background(), nil, pkgs, false)
	deps := collectDeps(context.Background(), g, "dpkg:system:bash", options{depth: 3})
	if len(deps.Edges) != 2 {
		t.Fatalf("expected 2 dpkg edges for bash, got %+v", deps.Edges)
	}
	if str(deps.Edges[0].To) != "dpkg:system:libc6" || str(deps.Edges[1].To) != "dpkg:system:libtinfo6" {
		t.Fatalf("unexpected dpkg edges: %+v", deps.Edges)
	}

	apkInstalled := `P:busybox-binsh
V:1.37.0-r0
D:busybox=1.37.0-r0
p:/bin/sh

P:busybox
V:1.37.0-r0
D:so:libc.musl-x86_64.so.1

P:musl
V:1.2.5-r0
p:so:libc.musl-x86_64.so.1=1.2.5-r0
`
	apkPkgs := parseAPKInstalled(apkInstalled, map[string]bool{"busybox": true}, true, context.Background())
	ag := makeGraph(context.Background(), nil, apkPkgs, false)
	trace := graphPaths(context.Background(), ag, "apk:system:busybox-binsh", apkPkgs[2], options{depth: 5, limit: 5})
	if trace.Status != "known" || len(trace.Paths) != 1 || len(trace.Paths[0]) != 3 {
		t.Fatalf("expected busybox-binsh -> busybox -> musl, got %+v", trace)
	}
}
