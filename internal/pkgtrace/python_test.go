package pkgtrace

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPythonInventory(t *testing.T) {
	home := t.TempDir()
	env := filepath.Join(home, "venvs", "sample")
	launcher := fixture(t, filepath.Join(env, "bin", "sample"), "", 0700)
	fixture(t, filepath.Join(env, "pipx_metadata.json"), `{"main_package":{"package":"sample","package_version":"1.0","app_paths":[{"__Path__":"`+launcher+`"}]}}`, 0600)
	pipx, warnings := pipxTools(context.Background(), home, "user")
	if len(pipx) != 1 || len(warnings) != 0 || str(pipx[0].Path) != launcher {
		t.Fatalf("pipx: %+v %v", pipx, warnings)
	}
	uv, warnings := parseUVTools("sample v2.0 (" + env + ")\n- sample (" + launcher + ")\n")
	if len(uv) != 1 || len(warnings) != 0 || str(uv[0].Path) != launcher || pipx[0].ID == uv[0].ID {
		t.Fatalf("uv: %+v %v", uv, warnings)
	}
	e := envelope{Results: []*Package{pipx[0], uv[0]}}
	found := resolve(context.Background(), nil, &e, launcher, options{}, false, nil)
	if len(found) != 2 {
		t.Fatalf("owners: %v", found)
	}
}

func TestPipxMovedAndShadowedLaunchers(t *testing.T) {
	home := t.TempDir()
	env := filepath.Join(home, "venvs", "sample")
	target := fixture(t, filepath.Join(env, "bin", "sample"), "", 0700)
	injected := fixture(t, filepath.Join(env, "bin", "plugin"), "", 0700)
	shadow := fixture(t, filepath.Join(home, "first", "sample"), "", 0700)
	exposed := filepath.Join(home, "second", "sample")
	if err := os.MkdirAll(filepath.Dir(exposed), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, exposed); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(env, "missing"), filepath.Join(filepath.Dir(exposed), "broken")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(shadow)+string(os.PathListSeparator)+filepath.Dir(exposed))
	fixture(t, filepath.Join(env, "pipx_metadata.json"), `{"main_package":{"package":"sample","package_version":"1","app_paths":[{"__Path__":"`+target+`"},{"__Path__":"/old/venvs/sample/bin/sample"}]},"injected_packages":{"plugin":{"package":"plugin","app_paths":[{"__Path__":"`+injected+`"}]}}}`, 0600)
	fixture(t, filepath.Join(home, "venvs", "damaged", "pipx_metadata.json"), "{", 0600)
	rows, warnings := pipxTools(context.Background(), home, "user")
	if len(rows) != 2 || len(warnings) != 1 {
		t.Fatalf("rows=%v warnings=%v", rows, warnings)
	}
	e := envelope{Results: rows}
	found := resolve(context.Background(), nil, &e, exposed, options{}, false, nil)
	if len(found) != 1 || found[0].Active == nil || *found[0].Active {
		t.Fatalf("expected an owned but shadowed executable: %+v", found)
	}
	if result := resolve(context.Background(), nil, &e, filepath.Join(filepath.Dir(exposed), "broken"), options{}, false, nil); len(result) != 0 {
		t.Fatalf("unexpected owner of broken symlink: %v", result)
	}
}

func TestUVMalformedRowsPreserveValidInventory(t *testing.T) {
	path := fixture(t, filepath.Join(t.TempDir(), "bin", "sample"), "", 0700)
	rows, warnings := parseUVTools("sample v1 (/env/sample)\n- sample (" + path + ")\ninvalid record\n- ghost (/tmp/ghost)\n")
	if len(rows) != 1 || len(warnings) != 1 || str(rows[0].Path) != path || len(rows[0].Paths) != 1 {
		t.Fatalf("rows=%v warnings=%v", rows, warnings)
	}
}
