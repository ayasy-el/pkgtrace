package pkgtrace

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func pythonDetector(ctx context.Context, run runner, id string) discovery {
	if _, err := exec.LookPath(id); err != nil {
		return detected(id, "unavailable", "none", nil, nil)
	}
	var packages []*Package
	var warnings []string
	if id == "uv" {
		output, err := run(ctx, "uv", "--offline", "--no-cache", "tool", "list", "--show-paths")
		if err != nil {
			return detected(id, "failed", "partial", nil, []string{"uv tool inventory: " + err.Error()})
		}
		packages, warnings = parseUVTools(output)
	} else {
		for _, scope := range []string{"user", "system"} {
			args := []string{"environment", "--value", "PIPX_HOME"}
			if scope == "system" {
				args = append(args, "--global")
			}
			result, err := run(ctx, "pipx", args...)
			home := strings.TrimSpace(result)
			if err != nil || !filepath.IsAbs(home) || strings.Contains(home, "\n") {
				warnings = append(warnings, "pipx "+scope+": cannot determine installation directory")
				continue
			}
			rows, issues := pipxTools(ctx, home, scope)
			packages = append(packages, rows...)
			warnings = append(warnings, issues...)
		}
	}
	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected(id, "available", coverage, packages, unique(warnings))
}

func parseUVTools(output string) ([]*Package, []string) {
	packages := []*Package{}
	warnings := []string{}
	var p *Package
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "No tools installed" {
			continue
		}
		title, path, ok := strings.Cut(line, " (")
		path = strings.TrimSuffix(path, ")")
		if !ok || !strings.HasSuffix(line, ")") || !filepath.IsAbs(path) {
			warnings = append(warnings, "uv: unrecognized tool inventory row")
			p = nil
			continue
		}
		if strings.HasPrefix(title, "- ") {
			if p != nil {
				addToolPath(p, path)
			}
			continue
		}
		name, version, valid := strings.Cut(title, " v")
		if !valid || name == "" || version == "" {
			warnings = append(warnings, "uv: malformed tool metadata")
			p = nil
			continue
		}
		p = newPackage("uv", "user", name, path)
		p.Source, p.Version, p.Reason, p.Confidence = ptr("uv"), ptr(version), "explicit", "verified"
		p.Evidence = append(p.Evidence, "uv installed tool environment")
		packages = append(packages, p)
	}
	return packages, unique(warnings)
}

type pipxPackage struct {
	Name     string `json:"package"`
	Version  string `json:"package_version"`
	AppPaths []struct {
		Path string `json:"__Path__"`
	} `json:"app_paths"`
}

func pipxTools(ctx context.Context, home, scope string) ([]*Package, []string) {
	root := filepath.Join(home, "venvs")
	dirs, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, []string{"pipx " + scope + ": " + err.Error()}
	}
	packages := []*Package{}
	warnings := []string{}
	for _, dir := range dirs {
		if ctx.Err() != nil {
			warnings = append(warnings, "pipx: "+ctx.Err().Error())
			break
		}
		if !dir.IsDir() {
			continue
		}
		env := filepath.Join(root, dir.Name())
		var record struct {
			Main     pipxPackage            `json:"main_package"`
			Injected map[string]pipxPackage `json:"injected_packages"`
		}
		data, err := readBounded(filepath.Join(env, "pipx_metadata.json"), 1<<20)
		if err != nil || json.Unmarshal(data, &record) != nil || record.Main.Name == "" {
			warnings = append(warnings, "pipx "+scope+": metadata unavailable for "+dir.Name())
			continue
		}
		add := func(tool pipxPackage) {
			if tool.Name == "" {
				return
			}
			p := newPackage("pipx", scope, tool.Name, env+":"+tool.Name)
			p.Source, p.Version, p.Reason, p.Confidence = ptr("pipx"), optionalString(tool.Version), "explicit", "verified"
			p.Evidence = append(p.Evidence, "pipx installed environment metadata")
			for _, app := range tool.AppPaths {
				path := filepath.Clean(app.Path)
				if !strings.HasPrefix(path, env+string(filepath.Separator)) {
					continue
				}
				addToolPath(p, path)
				target, err := filepath.EvalSymlinks(path)
				if err != nil {
					continue
				}
				for _, candidate := range pathCandidates(filepath.Base(path)) {
					if resolved, err := filepath.EvalSymlinks(candidate.path); err == nil && resolved == target {
						attachPath(p, []PathEvidence{{candidate.path, "pipx exposed executable"}}, candidate.active)
					}
				}
			}
			packages = append(packages, p)
		}
		add(record.Main)
		for _, tool := range record.Injected {
			add(tool)
		}
	}
	return packages, warnings
}

func addToolPath(p *Package, path string) {
	if _, err := regularExecutable(path); err != nil {
		return
	}
	active := false
	for _, candidate := range pathCandidates(filepath.Base(path)) {
		if candidate.path == path {
			active = candidate.active
			break
		}
	}
	attachPath(p, []PathEvidence{{path, p.Manager + " executable metadata"}}, active)
	if p.Active != nil && !*p.Active && active {
		p.Active = ptr(true)
	}
}
