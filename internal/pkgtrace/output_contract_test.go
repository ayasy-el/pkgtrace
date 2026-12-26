package pkgtrace

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestTableOutputContracts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		o     options
		color bool
	}{
		{"automatic pipe", options{}, false},
		{"terminal rendering", options{color: true}, true},
		{"tsv", options{color: true, plain: true}, false},
		{"csv", options{color: true, csv: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := table(&out, []string{"name", "source"}, [][]string{{"some\x1b[31m", "uv"}}, tc.o); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "\x1b[31m") || strings.Contains(out.String(), "\x1b[") != tc.color {
				t.Fatalf("unexpected escaping or color: %q", out.String())
			}
		})
	}
}

func TestPortableMissingExplicitRoot(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	var out, diagnostics bytes.Buffer
	code := Run(context.Background(), []string{"list", "--manager", "none", "--root", filepath.Join(t.TempDir(), "missing"), "--json", "--strict"}, strings.NewReader(""), &out, &diagnostics)
	if code != 5 || !strings.Contains(out.String(), `"partial":true`) || !strings.Contains(diagnostics.String(), "missing") {
		t.Fatalf("code=%d output=%s diagnostics=%s", code, &out, &diagnostics)
	}
}

func TestShortFlagAliasesVerboseVersionAndFull(t *testing.T) {
	o, err := parseOptions([]string{"inspect", "pacman:bash", "-v", "-f", "--aur-match", "version"})
	if err != nil {
		t.Fatalf("parseOptions failed: %v", err)
	}
	if !o.verbose || !o.full || !o.aurOnline || o.aurMatchName {
		t.Fatalf("unexpected options: verbose=%v full=%v aurOnline=%v aurMatchName=%v", o.verbose, o.full, o.aurOnline, o.aurMatchName)
	}
	if _, err := parseOptions([]string{"inspect", "pacman:bash", "-a"}); err == nil {
		t.Fatal("expected removed -a shorthand to fail")
	}
	vo, err := parseOptions([]string{"-V"})
	if err != nil || !vo.version || vo.command != "version" {
		t.Fatalf("expected -V to select version, got err=%v version=%v command=%q", err, vo.version, vo.command)
	}
}

func TestFzfInputFormattingAndColumns(t *testing.T) {
	rows := []*Package{
		{ID: "pacman:system:bash", Name: "bash", Version: ptr("5.3-1"), Manager: "pacman", Source: ptr("core"), Reason: "dependency", Scope: "system"},
		{ID: "pacman:system:acl", Name: "acl", Version: ptr("2.4-1"), Manager: "pacman", Source: ptr("core"), Reason: "explicit", Scope: "system"},
	}
	header, data := fzfInput(rows, options{}, false)
	if !strings.HasPrefix(header, "NAME") || !strings.Contains(header, "VERSION") || !strings.Contains(header, "MANAGER") {
		t.Fatalf("unexpected header: %q", header)
	}
	lines := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	for i, line := range lines {
		if strings.Count(line, "\t") != 1 {
			t.Fatalf("expected single tab separating index on line %d: %q", i, line)
		}
		if strings.Contains(line, "\x1b[") {
			t.Fatalf("unexpected ANSI escape in plain mode: %q", line)
		}
	}
	if strings.Index(lines[0], "core") != strings.Index(lines[1], "core") {
		t.Fatalf("columns not aligned:\n%q\n%q", lines[0], lines[1])
	}
	colorHeader, colorData := fzfInput(rows, options{columns: []string{"name", "source"}}, true)
	if !strings.Contains(colorHeader, "\x1b[") || !strings.Contains(colorData, "\x1b[") || strings.Contains(colorHeader, "VERSION") {
		t.Fatalf("unexpected colored custom-column output: header=%q data=%q", colorHeader, colorData)
	}
}

func TestInteractiveSearchKeepsFullInventory(t *testing.T) {
	packages := []*Package{
		{ID: "pacman:system:bash", Name: "bash", Manager: "pacman", Source: ptr("core"), Reason: "dependency", Scope: "system"},
		{ID: "pacman:system:onlyoffice-bin", Name: "onlyoffice-bin", Manager: "pacman", Source: ptr("foreign"), Reason: "explicit", Scope: "system"},
	}
	e := envelope{Results: packages, Coverage: map[string]Coverage{}}
	inventory(context.Background(), nil, &e, options{command: "search", targets: []string{"office"}, interactive: true})
	if got := len(e.Results.([]*Package)); got != 2 {
		t.Fatalf("expected interactive search to keep all 2 packages for fzf --query, got %d", got)
	}
	e2 := envelope{Results: packages, Coverage: map[string]Coverage{}}
	inventory(context.Background(), nil, &e2, options{command: "search", targets: []string{"bash"}, interactive: true, exact: true})
	if got := len(e2.Results.([]*Package)); got != 1 {
		t.Fatalf("expected exact interactive search to filter to 1 package, got %d", got)
	}
}
