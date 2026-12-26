package pkgtrace

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestParseDPKGStatusAndAPTStates(t *testing.T) {
	dir := t.TempDir()
	extPath := filepath.Join(dir, "extended_states")
	if err := os.WriteFile(extPath, []byte("Package: libfoo\nArchitecture: amd64\nAuto-Installed: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	auto, ok := readAPTExtendedStates(extPath)
	if !ok || !auto["libfoo"] || !auto["libfoo:amd64"] {
		t.Fatalf("unexpected extended_states parse: ok=%v auto=%v", ok, auto)
	}
	status := `Package: bash
Status: install ok installed
Section: shells
Installed-Size: 100
Architecture: amd64
Version: 5.2-1
Description: GNU Bourne Again SHell
 Extended description line.

Package: removed-pkg
Status: deinstall ok config-files
Architecture: amd64
Version: 1.0-1
Description: Removed

Package: libfoo
Status: install ok installed
Architecture: amd64
Multi-Arch: same
Version: 1.0-1
Description: Foo library (64-bit)

Package: libfoo
Status: install ok installed
Architecture: i386
Multi-Arch: same
Version: 1.0-1
Description: Foo library (32-bit)
`
	pkgs := parseDPKGStatus(status, auto, ok, context.Background())
	if len(pkgs) != 3 {
		t.Fatalf("expected 3 installed packages (skipping config-files), got %d", len(pkgs))
	}
	if pkgs[0].Name != "bash" || pkgs[0].Reason != "explicit" || *pkgs[0].Size != 100*1024 || str(pkgs[0].Description) != "GNU Bourne Again SHell" {
		t.Fatalf("unexpected bash package: %+v", pkgs[0])
	}
	if pkgs[1].ID == pkgs[2].ID || pkgs[1].Reason != "dependency" || pkgs[2].Reason != "dependency" {
		t.Fatalf("expected distinct multi-arch IDs and dependency reason: %+v %+v", pkgs[1], pkgs[2])
	}
}

func TestParseRPMQuery(t *testing.T) {
	input := "bash" + recordSep + "0" + recordSep + "5.2.37-1.fc42" + recordSep + "x86_64" + recordSep + "8192" + recordSep + "1700000000" + recordSep + "Fedora Project" + recordSep + "The GNU Bourne Again shell\n" +
		"kernel-core" + recordSep + "1" + recordSep + "6.14.1-1.fc42" + recordSep + "x86_64" + recordSep + "1000" + recordSep + "1700000000" + recordSep + "(none)" + recordSep + "Linux kernel\n" +
		"kernel-core" + recordSep + "1" + recordSep + "6.14.2-1.fc42" + recordSep + "x86_64" + recordSep + "2000" + recordSep + "1700000100" + recordSep + "(none)" + recordSep + "Linux kernel\n"
	pkgs := parseRPMQuery(input)
	if len(pkgs) != 3 {
		t.Fatalf("expected 3 rpm packages, got %d", len(pkgs))
	}
	if str(pkgs[0].Version) != "5.2.37-1.fc42" || pkgs[0].Reason != "unknown" || *pkgs[0].Size != 8192 {
		t.Fatalf("unexpected bash rpm: %+v", pkgs[0])
	}
	if str(pkgs[1].Version) != "1:6.14.1-1.fc42" || pkgs[1].ID == pkgs[2].ID {
		t.Fatalf("expected epoch prefix and distinct kernel IDs: %+v %+v", pkgs[1], pkgs[2])
	}
}

func TestParseAPKInstalledAndWorld(t *testing.T) {
	dir := t.TempDir()
	worldPath := filepath.Join(dir, "world")
	if err := os.WriteFile(worldPath, []byte("busybox>=1.36\nalpine-baselayout\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	world, ok := readAPKWorld(worldPath)
	if !ok || !world["busybox"] || !world["alpine-baselayout"] {
		t.Fatalf("unexpected world map: ok=%v world=%v", ok, world)
	}
	installed := `P:busybox
V:1.37.0-r0
A:x86_64
I:900000
T:Size optimized toolbox
t:1700000000

P:musl
V:1.2.5-r0
A:x86_64
I:600000
T:the musl c library
`
	pkgs := parseAPKInstalled(installed, world, ok, context.Background())
	if len(pkgs) != 2 {
		t.Fatalf("expected 2 apk packages, got %d", len(pkgs))
	}
	if pkgs[0].Reason != "explicit" || *pkgs[0].Size != 900000 || pkgs[1].Reason != "dependency" {
		t.Fatalf("unexpected apk reasons/sizes: %+v %+v", pkgs[0], pkgs[1])
	}
}

func TestParseFreeBSDPkgQuery(t *testing.T) {
	input := "curl" + recordSep + "8.12.0" + recordSep + "FreeBSD:14:amd64" + recordSep + "4096" + recordSep + "1700000000" + recordSep + "0" + recordSep + "FreeBSD" + recordSep + "Command line tool for transferring data\n" +
		"ca_root_nss" + recordSep + "3.104" + recordSep + "FreeBSD:14:amd64" + recordSep + "2048" + recordSep + "1700000000" + recordSep + "1" + recordSep + "FreeBSD" + recordSep + "Root certificates\n"
	pkgs := parseFreeBSDPkgQuery(input)
	if len(pkgs) != 2 {
		t.Fatalf("expected 2 pkg records, got %d", len(pkgs))
	}
	if pkgs[0].Reason != "explicit" || str(pkgs[0].Source) != "FreeBSD" || pkgs[1].Reason != "dependency" {
		t.Fatalf("unexpected pkg records: %+v %+v", pkgs[0], pkgs[1])
	}
}
