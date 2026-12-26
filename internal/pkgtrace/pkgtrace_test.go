package pkgtrace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name, data string, mode os.FileMode) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestPacmanLocalRecordAndSnapshot(t *testing.T) {
	root := t.TempDir()
	fixture(t, filepath.Join(root, "example-tool-2-1", "desc"), "%NAME%\nexample-tool\n\n%VERSION%\n2-1\n\n%REASON%\n1\n\n%SIZE%\n32\n\n%INSTALLDATE%\n1700000000\n\n%DEPENDS%\nlib>=1\n\n%OPTDEPENDS%\nviewer: preview files\n\n%PROVIDES%\nvirtual=2\n", 0600)
	packages, changed, err := scanPacman(context.Background(), root, map[string]bool{"example-tool": true})
	if err != nil || changed || len(packages) != 1 {
		t.Fatalf("scan: %v, changed=%t, packages=%d", err, changed, len(packages))
	}
	p := packages[0]
	if p.ID != "pacman:system:example-tool" || p.Reason != "dependency" ||
		*p.Size != 32 || p.Installed != nil || p.Updated.Unix() != 1700000000 ||
		!reflect.DeepEqual(p.optional, []string{"viewer: preview files"}) {
		t.Fatalf("unexpected package: %+v", p)
	}
	if p.Source != nil {
		t.Fatal("local record alone does not establish repository")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := scanPacman(ctx, root, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestFlatpakRefAndScope(t *testing.T) {
	fixture(t, filepath.Join(t.TempDir(), "bin", "flatpak"), "", 0700)
	dir := t.TempDir()
	fixture(t, filepath.Join(dir, "flatpak"), "", 0700)
	t.Setenv("PATH", dir)
	run := func(_ context.Context, name string, args ...string) (string, error) {
		if name != "flatpak" || len(args) != 4 {
			t.Fatalf("%s %v", name, args)
		}
		if args[1] == "--user" && args[2] == "--app" {
			return "org.example.Tool/x86_64/stable\tExample Tool\t1.2\tcustom\t210 B\tuser\tA sample tool\n", nil
		}
		if args[1] == "--system" && args[2] == "--runtime" {
			return "runtime/org.example.Tool/x86_64/stable\tExample Runtime\t\tcustom\t35.4\u00a0MB\tsystem\n", nil
		}
		return "", nil
	}
	result := flatpak(context.Background(), run)
	if len(result.packages) != 2 || len(result.warnings) != 0 {
		t.Fatalf("%+v", result)
	}
	app, runtime := result.packages[0], result.packages[1]
	if app.ID != "flatpak:user:user:app/org.example.Tool/x86_64/stable" || str(app.Architecture) != "x86_64" || app.Size == nil || *app.Size != 210 || str(app.Description) != "A sample tool" || !targetMatches(app, "Example Tool") {
		t.Fatalf("unexpected app: %+v", app)
	}
	if runtime.Scope != "system" || runtime.Size != nil || runtime.Version != nil {
		t.Fatalf("unexpected runtime: %+v", runtime)
	}
}

func TestDesktopExecutable(t *testing.T) {
	tests := map[string]string{
		"[Desktop Entry]\nExec=\n":                             "",
		"[Desktop Entry]\nExec=\"/opt/My Tool.AppImage\" %f\n": "/opt/My Tool.AppImage",
		"[Desktop Entry]\nExec=\"/opt/unfinished\n":            "",
		"[Desktop Entry]\nExec=/opt/tool.AppImage %U\n":        "/opt/tool.AppImage",
		"[Desktop Action Other]\nExec=/opt/other\n":            "",
		"[Desktop Entry]\nExec=/opt/% unexpected\n":            "",
	}
	for input, want := range tests {
		if got := desktopExecutable(input); got != want {
			t.Errorf("%q: got %q, want %q", input, got, want)
		}
	}
}

func TestPortableInspectAndOutputSafety(t *testing.T) {
	path := fixture(t, filepath.Join(t.TempDir(), "demo space.AppImage"), "\x7fELF\x02\x01\x01\x00AI\x02", 0700)
	t.Setenv("PATH", t.TempDir())
	var output, diagnostics bytes.Buffer
	if code := Run(context.Background(), []string{"inspect", path, "--json"}, strings.NewReader(""), &output, &diagnostics); code != 0 {
		t.Fatalf("inspect got %d: %s", code, &diagnostics)
	}
	var response struct {
		Schema  string    `json:"schema_version"`
		Results []Package `json:"results"`
	}
	if err := json.Unmarshal(output.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Schema != "1.0" || len(response.Results) != 1 || response.Results[0].Mechanism != "appimage" ||
		str(response.Results[0].Path) != path || response.Results[0].Version != nil {
		t.Fatalf("%+v", response)
	}
	output.Reset()
	if err := table(&output, []string{"name"}, [][]string{{"x\ty\nz\\\x1b"}}, options{plain: true}); err != nil {
		t.Fatal(err)
	}
	if output.String() != "NAME\nx\\ty\\nz\\\\�\n" {
		t.Fatalf("%q", output.String())
	}
}

func TestSearchAndValidation(t *testing.T) {
	if score("firfeox", "firefox", false) == 0 || score("firfeox", "firefox", true) != 0 ||
		score("firefox", "firefox", false) <= score("firefox", "firefox-dev", false) {
		t.Fatal("unexpected relevance")
	}
	for _, args := range [][]string{
		{"list", "--json", "-o", "name"}, {"list", "--sort", "relevance"}, {"list", "--orphans", "--duplicates"},
		{"deps", "bash", "--depth", "2"}, {"list", "--scope", "bad"}, {"search", "  "},
		{"list", "--min-size", "2MiB", "--max-size", "2MB"}, {"list", "-o", "name,NAME"},
	} {
		if _, err := parseOptions(args); err == nil {
			t.Errorf("%v should fail", args)
		}
	}
	o, err := parseOptions([]string{"--plain", "search", "bash", "--scope", "user", "--scope", "system", "--min-size", "2MiB"})
	if err != nil || o.command != "search" || len(o.scopes) != 2 || *o.minSize != 2097152 {
		t.Fatalf("%+v, %v", o, err)
	}
}

func TestGraphPathsAndProviders(t *testing.T) {
	mk := func(name string, req ...string) *Package {
		p := newPackage("pacman", "system", name, name)
		p.Version, p.required = ptr("1"), req
		return p
	}
	a, b, c, d := mk("a", "c", "b", "virtual>=2", "lost"), mk("b", "d"), mk("c", "d"), mk("d", "a")
	a.optional = []string{"helper: optional"}
	one, two, old, helper := mk("one"), mk("two"), mk("old"), mk("helper")
	one.provides, two.provides, old.provides = []string{"virtual=2"}, []string{"virtual=3"}, []string{"virtual=1"}
	ctx := context.Background()
	cmp := func(_ context.Context, _ string, args ...string) (string, error) {
		x, _ := strconv.Atoi(args[0])
		y, _ := strconv.Atoi(args[1])
		if x < y {
			return "-1", nil
		}
		if x > y {
			return "1", nil
		}
		return "0", nil
	}
	g := makeGraph(ctx, cmp, []*Package{a, b, c, d, one, two, old, helper}, false)
	if len(g.forward[a.ID]) != 4 || len(g.backward[d.ID]) != 2 || len(g.backward[helper.ID]) != 0 {
		t.Fatalf("unexpected graph: %+v", g)
	}
	for _, e := range g.forward[a.ID] {
		switch e.Requirement {
		case "virtual":
			if e.Status != "ambiguous" || !reflect.DeepEqual(e.Alternatives, []string{one.ID, two.ID}) {
				t.Fatalf("%+v", e)
			}
		case "lost":
			if e.Status != "unresolved" || e.To != nil {
				t.Fatalf("%+v", e)
			}
		}
	}
	shortestPath, truncated := shortest(ctx, g, a.ID, d.ID, 2)
	if truncated || !reflect.DeepEqual(shortestPath, [][]string{{a.ID, b.ID, d.ID}}) {
		t.Fatalf("%v %t", shortestPath, truncated)
	}
	all, truncated := paths(ctx, g, a.ID, func(id string) bool { return id == d.ID }, false, 4, 10)
	if truncated || len(all) != 2 {
		t.Fatalf("%v %t", all, truncated)
	}
	_, truncated = paths(ctx, g, a.ID, func(id string) bool { return id == d.ID }, false, 4, 1)
	if !truncated {
		t.Fatal("expected path limit to be reported")
	}
	opt := makeGraph(ctx, cmp, []*Package{a, b, c, d, one, two, old, helper}, true)
	if len(opt.backward[helper.ID]) != 1 || opt.backward[helper.ID][0].Kind != "optional" {
		t.Fatal("optional edge missing")
	}
}

func TestCommandBounds(t *testing.T) {
	bounded := &boundedOutput{limit: 2}
	if n, err := bounded.Write([]byte("abc")); n != 0 || err == nil {
		t.Fatalf("limit: %d %v", n, err)
	}
	path := filepath.Join(t.TempDir(), "waiter")
	fixture(t, path, "#!/bin/sh\nexec sleep 10\n", 0700)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := runCommand(ctx, path); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
}

func TestGoldenListWithoutDetectors(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var output bytes.Buffer
	code := Run(context.Background(), []string{"list", "-m", "pacman", "--json"}, strings.NewReader(""), &output, io.Discard)
	want := "{\"schema_version\":\"1.0\",\"results\":[],\"warnings\":[],\"coverage\":{\"apk\":{\"detector\":\"apk\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"appimage\":{\"detector\":\"appimage\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"brew\":{\"detector\":\"brew\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"bun\":{\"detector\":\"bun\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"cargo\":{\"detector\":\"cargo\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"dpkg\":{\"detector\":\"dpkg\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"flatpak\":{\"detector\":\"flatpak\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"go\":{\"detector\":\"go\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"manual\":{\"detector\":\"manual\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"mise\":{\"detector\":\"mise\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"nix\":{\"detector\":\"nix\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"npm\":{\"detector\":\"npm\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"pacman\":{\"detector\":\"pacman\",\"status\":\"unavailable\",\"packages\":null,\"coverage\":\"none\"},\"pipx\":{\"detector\":\"pipx\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"pkg\":{\"detector\":\"pkg\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"pnpm\":{\"detector\":\"pnpm\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"rpm\":{\"detector\":\"rpm\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"snap\":{\"detector\":\"snap\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"uv\":{\"detector\":\"uv\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"},\"yarn\":{\"detector\":\"yarn\",\"status\":\"disabled\",\"packages\":null,\"coverage\":\"none\"}},\"partial\":false}\n"
	if code != 0 || output.String() != want {
		t.Fatalf("code=%d output=%s", code, &output)
	}
}

func FuzzDesktopExecutable(f *testing.F) {
	f.Add("[Desktop Entry]\nExec=\n")
	f.Add("[Desktop Entry]\nExec=\"/opt/My App\" %U\n")
	f.Fuzz(func(t *testing.T, input string) { desktopExecutable(input) })
}

func FuzzPacmanRecord(f *testing.F) {
	f.Add("%NAME%\nexample\n\n%VERSION%\n1-1\n\n%DEPENDS%\nexample2\n")
	f.Fuzz(func(t *testing.T, input string) { pacmanRecord(input) })
}

func TestOwnerDoesNotUseVirtualName(t *testing.T) {
	path := fixture(t, filepath.Join(t.TempDir(), "virtual"), "", 0700)
	run := func(_ context.Context, _ string, args ...string) (string, error) {
		switch args[0] {
		case "-Ql":
			return "provider " + path + "\n", nil
		case "-Qoq":
			return "provider\n", nil
		default:
			t.Fatalf("unexpected arguments: %v", args)
			return "", nil
		}
	}
	names, err := owner(context.Background(), run, path)
	if err != nil || !reflect.DeepEqual(names, map[string]bool{"provider": true}) {
		t.Fatalf("ownership: %v %v", names, err)
	}
}

func TestPacmanInstallReason(t *testing.T) {
	for _, tc := range []struct{ field, want string }{
		{"", "explicit"},
		{"%REASON%\n0\n", "explicit"},
		{"%REASON%\n1\n", "dependency"},
		{"%REASON%\n2\n", "unknown"},
	} {
		p := pacmanRecord("%NAME%\nexample\n\n%VERSION%\n1-1\n\n" + tc.field)
		if p.Reason != tc.want {
			t.Errorf("reason field %q: got %q, want %q", tc.field, p.Reason, tc.want)
		}
	}
}
