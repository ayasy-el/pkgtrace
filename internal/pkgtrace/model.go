package pkgtrace

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type Package struct {
	ID                               string         `json:"id"`
	Name                             string         `json:"name"`
	Version                          *string        `json:"version"`
	Manager                          string         `json:"manager"`
	Source                           *string        `json:"source"`
	Origin                           *string        `json:"origin"`
	Reason                           string         `json:"reason"`
	Size                             *int64         `json:"size"`
	SizeBasis                        *string        `json:"size_basis"`
	Installed                        *time.Time     `json:"installed"`
	Updated                          *time.Time     `json:"updated"`
	Path                             *string        `json:"path"`
	Description                      *string        `json:"description"`
	Architecture                     *string        `json:"architecture"`
	Scope                            string         `json:"scope"`
	Active                           *bool          `json:"active"`
	Dependencies                     *int64         `json:"dependencies"`
	RequiredBy                       *int64         `json:"required_by"`
	Confidence                       string         `json:"confidence"`
	Mechanism                        string         `json:"mechanism"`
	Frontend                         *string        `json:"frontend"`
	Evidence                         []string       `json:"evidence"`
	Paths                            []PathEvidence `json:"paths"`
	native, packageBase, displayName string
	required, optional, provides     []string
}

type PathEvidence struct {
	Path  string `json:"path"`
	Basis string `json:"basis"`
}

type Coverage struct {
	Detector string `json:"detector"`
	Status   string `json:"status"`
	Packages *int64 `json:"packages"`
	Coverage string `json:"coverage"`
}

func (c Coverage) packageCount() int {
	if c.Packages == nil {
		return 0
	}
	return int(*c.Packages)
}

type envelope struct {
	Schema   string              `json:"schema_version"`
	Results  any                 `json:"results"`
	Warnings []string            `json:"warnings"`
	Coverage map[string]Coverage `json:"coverage"`
	Partial  bool                `json:"partial"`
}

func newPackage(manager, scope, name, native string) *Package {
	return &Package{
		ID:   manager + ":" + scope + ":" + native,
		Name: name, Manager: manager, Scope: scope, native: native,
		Reason: "unknown", Confidence: "unknown", Mechanism: manager,
		Evidence: []string{}, Paths: []PathEvidence{},
	}
}

func ptr[T any](v T) *T { return &v }

func optionalString(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func str(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

type runner func(context.Context, string, ...string) (string, error)

type boundedOutput struct {
	strings.Builder
	limit int
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, fmt.Errorf("command exceeded output limit")
	}
	return b.Builder.Write(p)
}

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	tool, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Env = append(cmd.Environ(), "LC_ALL=C", "LANG=C")
	cmd.WaitDelay = 200 * time.Millisecond
	limit := 16 << 20
	if name == "pacman" && len(args) > 0 && (args[0] == "-Qlq" || args[0] == "-Ql") {
		limit = 128 << 20
	}
	out := &boundedOutput{limit: limit}
	diagnostic := &boundedOutput{limit: 64 << 10}
	cmd.Stdout, cmd.Stderr = out, diagnostic
	err = cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	diagnosticText := strings.TrimSpace(diagnostic.String())
	if name == "pacman" && len(args) > 0 {
		if args[0] == "-Si" || args[0] == "-Sl" {
			if err == nil && strings.Contains(diagnosticText, "database file for") {
				err = fmt.Errorf("a sync database is unavailable")
			}
		} else {
			lines := []string{}
			for _, line := range strings.Split(diagnosticText, "\n") {
				if !strings.HasPrefix(line, "warning: database file for ") {
					lines = append(lines, line)
				}
			}
			diagnosticText = strings.Join(lines, "\n")
		}
	}
	if err != nil && diagnosticText != "" {
		err = fmt.Errorf("%w (%s)", err, diagnosticText)
	}

	return out.String(), err
}
