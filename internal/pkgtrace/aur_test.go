package pkgtrace

import (
	"context"
	"path/filepath"
	"testing"
)

func TestAURCheckoutEvidence(t *testing.T) {
	cache := t.TempDir()
	remote := "[remote \"origin\"]\n url = https://aur.archlinux.org/split-tool\n"
	info := "pkgbase = split-tool\n epoch = 2\n pkgver = 3.1\n pkgrel = 4\npkgname = split-tool-cli\npkgname = split-tool-docs\n"
	checkout := filepath.Join(cache, "paru", "clone", "split-tool")
	fixture(t, filepath.Join(checkout, ".git", "config"), remote, 0600)
	fixture(t, filepath.Join(checkout, ".SRCINFO"), info, 0600)
	for _, test := range []struct{ name, version, source, want, confidence string }{
		{"split-tool-cli", "2:3.1-4", "foreign", "AUR", "inferred"},
		{"split-tool-docs", "2:3.1-4", "extra", "extra", "unknown"},
		{"split-tool-docs", "2:3.1-3", "foreign", "AUR", "unknown"},
		{"different", "2:3.1-4", "foreign", "foreign", "unknown"},
	} {
		p := newPackage("pacman", "system", test.name, test.name)
		p.packageBase, p.Version, p.Source = "split-tool", ptr(test.version), ptr(test.source)
		aurEvidence(context.Background(), []*Package{p}, cache)
		if str(p.Source) != test.want || p.Frontend != nil {
			t.Fatalf("%+v: unexpected source or frontend: %+v", test, p)
		}
		if test.want == "AUR" && (p.Confidence != test.confidence || len(p.Evidence) != 1) {
			t.Fatalf("missing matching evidence: %+v", p)
		}
	}
}

func TestAUROriginRejectsOtherRemotes(t *testing.T) {
	for _, remote := range []string{
		"https://aur.archlinux.org.example/split-tool.git",
		"https://aur.archlinux.org@other.example/split-tool.git",
		"https://aur.archlinux.org/unrelated.git",
		"https://aur.archlinux.org/split-tool.git?next=other",
	} {
		if aurOrigin("[remote \"origin\"]\nurl = "+remote, "split-tool") {
			t.Errorf("accepted %q", remote)
		}
	}
}
