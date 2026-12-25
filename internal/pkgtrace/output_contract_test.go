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
