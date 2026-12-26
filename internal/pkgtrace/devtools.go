package pkgtrace

import (
	"context"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func goDetector(ctx context.Context) discovery {
	dirs := goBinDirs()
	if len(dirs) == 0 {
		return detected("go", "unavailable", "none", nil, nil)
	}
	var packages []*Package
	var warnings []string
	foundAnyDir := false
	seen := map[string]bool{}
	for _, dir := range dirs {
		if ctx.Err() != nil {
			warnings = append(warnings, "go: "+ctx.Err().Error())
			break
		}
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		foundAnyDir = true
		if err != nil {
			warnings = append(warnings, "go: "+err.Error())
			continue
		}
		for _, entry := range entries {
			if ctx.Err() != nil {
				warnings = append(warnings, "go: "+ctx.Err().Error())
				break
			}
			if entry.IsDir() {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			if seen[path] {
				continue
			}
			seen[path] = true
			st, err := regularExecutable(path)
			if err != nil {
				continue
			}
			info, err := buildinfo.ReadFile(path)
			if err != nil {
				// Non-Go scripts or binaries in GOBIN are not Go tool records.
				continue
			}
			scope := pathScope(path)
			p := newPackage("go", scope, entry.Name(), path)
			p.Source, p.Origin, p.Confidence = ptr("go"), ptr("go"), "inferred"
			p.Reason = "unknown"
			size := st.Size()
			p.Size, p.SizeBasis = ptr(size), ptr("file")
			if v := info.Main.Version; v != "" && v != "(devel)" {
				p.Version = ptr(strings.TrimPrefix(v, "v"))
			}
			if info.Main.Path != "" {
				p.Evidence = append(p.Evidence, "go buildinfo module "+info.Main.Path)
			} else {
				p.Evidence = append(p.Evidence, "go buildinfo metadata")
			}
			if info.GoVersion != "" {
				p.Evidence = append(p.Evidence, "built with "+info.GoVersion)
			}
			for _, setting := range info.Settings {
				if setting.Key == "vcs.revision" && setting.Value != "" {
					rev := setting.Value
					if len(rev) > 12 {
						rev = rev[:12]
					}
					p.Evidence = append(p.Evidence, "vcs revision "+rev)
					break
				}
			}
			addToolPath(p, path)
			packages = append(packages, p)
		}
	}
	if !foundAnyDir {
		return detected("go", "unavailable", "none", nil, nil)
	}
	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected("go", "available", coverage, packages, unique(warnings))
}

func goBinDirs() []string {
	var dirs []string
	if gobin := strings.TrimSpace(os.Getenv("GOBIN")); filepath.IsAbs(gobin) {
		dirs = append(dirs, filepath.Clean(gobin))
	}
	if gopath := os.Getenv("GOPATH"); gopath != "" {
		for _, root := range filepath.SplitList(gopath) {
			if filepath.IsAbs(root) {
				dirs = append(dirs, filepath.Join(filepath.Clean(root), "bin"))
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		dirs = append(dirs, filepath.Join(home, "go", "bin"))
	}
	return unique(dirs)
}

func cargoDetector(ctx context.Context) discovery {
	cargoHome := strings.TrimSpace(os.Getenv("CARGO_HOME"))
	if !filepath.IsAbs(cargoHome) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return detected("cargo", "unavailable", "none", nil, nil)
		}
		cargoHome = filepath.Join(home, ".cargo")
	}
	cargoHome = filepath.Clean(cargoHome)
	if _, err := os.Stat(cargoHome); errors.Is(err, os.ErrNotExist) {
		return detected("cargo", "unavailable", "none", nil, nil)
	}
	binDir := filepath.Join(cargoHome, "bin")
	scope := pathScope(cargoHome)

	packages, warnings, found := readCargoCrates2(ctx, filepath.Join(cargoHome, ".crates2.json"), binDir, scope)
	if !found {
		packages, warnings, found = readCargoCratesToml(ctx, filepath.Join(cargoHome, ".crates.toml"), binDir, scope)
	}
	if !found {
		if _, err := os.Stat(binDir); errors.Is(err, os.ErrNotExist) {
			return detected("cargo", "unavailable", "none", nil, nil)
		}
		return detected("cargo", "available", "complete", nil, nil)
	}
	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected("cargo", "available", coverage, packages, unique(warnings))
}

func readCargoCrates2(ctx context.Context, manifestPath, binDir, scope string) ([]*Package, []string, bool) {
	data, err := readBounded(manifestPath, 4<<20)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, false
	}
	if err != nil {
		return nil, []string{"cargo: " + err.Error()}, true
	}
	var doc struct {
		Installs map[string]struct {
			Bins []string `json:"bins"`
		} `json:"installs"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, []string{"cargo: malformed .crates2.json"}, true
	}
	keys := make([]string, 0, len(doc.Installs))
	for k := range doc.Installs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	packages := []*Package{}
	warnings := []string{}
	for _, key := range keys {
		if ctx.Err() != nil {
			warnings = append(warnings, "cargo: "+ctx.Err().Error())
			break
		}
		name, ver, rawSource, ok := parseCargoKey(key)
		if !ok {
			warnings = append(warnings, "cargo: unrecognized crate record")
			continue
		}
		p := cargoPackage(name, ver, rawSource, scope, doc.Installs[key].Bins, binDir, "cargo .crates2.json manifest")
		packages = append(packages, p)
	}
	return packages, warnings, true
}

func readCargoCratesToml(ctx context.Context, manifestPath, binDir, scope string) ([]*Package, []string, bool) {
	data, err := readBounded(manifestPath, 1<<20)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, false
	}
	if err != nil {
		return nil, []string{"cargo: " + err.Error()}, true
	}
	packages := []*Package{}
	warnings := []string{}
	inV1 := false
	for _, line := range strings.Split(string(data), "\n") {
		if ctx.Err() != nil {
			warnings = append(warnings, "cargo: "+ctx.Err().Error())
			break
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			inV1 = line == "[v1]"
			continue
		}
		if !inV1 {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.Trim(strings.TrimSpace(k), `"`)
		name, ver, rawSource, valid := parseCargoKey(key)
		if !valid {
			warnings = append(warnings, "cargo: unrecognized crate record")
			continue
		}
		var bins []string
		_ = json.Unmarshal([]byte(strings.TrimSpace(v)), &bins)
		packages = append(packages, cargoPackage(name, ver, rawSource, scope, bins, binDir, "cargo .crates.toml manifest"))
	}
	return packages, warnings, true
}

func parseCargoKey(key string) (name, version, source string, ok bool) {
	rest, srcPart, hasSrc := strings.Cut(key, " (")
	if !hasSrc || !strings.HasSuffix(srcPart, ")") {
		return "", "", "", false
	}
	source = strings.TrimSuffix(srcPart, ")")
	name, version, hasVer := strings.Cut(strings.TrimSpace(rest), " ")
	if !hasVer || name == "" || version == "" {
		return "", "", "", false
	}
	return name, version, source, true
}

func cargoPackage(name, ver, rawSource, scope string, bins []string, binDir, evidence string) *Package {
	source := "cargo"
	switch {
	case strings.Contains(rawSource, "crates.io"):
		source = "crates.io"
	case strings.HasPrefix(rawSource, "registry+"):
		source = "registry"
	case strings.HasPrefix(rawSource, "git+"):
		source = "git"
	case strings.HasPrefix(rawSource, "path+"):
		source = "local"
	}
	p := newPackage("cargo", scope, name, name)
	p.Version, p.Source, p.Origin = ptr(ver), ptr(source), ptr(rawSource)
	p.Reason, p.Confidence = "explicit", "verified"
	p.Evidence = append(p.Evidence, evidence, "source: "+rawSource)
	var totalSize int64
	for _, bin := range bins {
		if bin == "" || filepath.Base(bin) != bin {
			continue
		}
		binPath := filepath.Join(binDir, bin)
		if st, err := regularExecutable(binPath); err == nil {
			totalSize += st.Size()
			addToolPath(p, binPath)
		}
	}
	if totalSize > 0 {
		p.Size, p.SizeBasis = ptr(totalSize), ptr("file")
	}
	return p
}

func npmDetector(ctx context.Context) discovery {
	roots := npmGlobalRoots()
	var packages []*Package
	var warnings []string
	foundAnyRoot := false
	seen := map[string]bool{}
	for _, root := range roots {
		if ctx.Err() != nil {
			warnings = append(warnings, "npm: "+ctx.Err().Error())
			break
		}
		modulesDir := filepath.Join(root, "lib", "node_modules")
		if filepath.Base(root) == "node_modules" {
			modulesDir = root
			root = filepath.Dir(root)
		}
		entries, err := os.ReadDir(modulesDir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		foundAnyRoot = true
		if err != nil {
			warnings = append(warnings, "npm: "+err.Error())
			continue
		}
		binDir := filepath.Join(root, "bin")
		scope := pathScope(modulesDir)
		for _, entry := range entries {
			if ctx.Err() != nil {
				warnings = append(warnings, "npm: "+ctx.Err().Error())
				break
			}
			if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
				continue
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			if strings.HasPrefix(name, "@") {
				scopeDir := filepath.Join(modulesDir, name)
				subEntries, err := os.ReadDir(scopeDir)
				if err != nil {
					continue
				}
				for _, sub := range subEntries {
					if !sub.IsDir() && sub.Type()&os.ModeSymlink == 0 {
						continue
					}
					pkgDir := filepath.Join(scopeDir, sub.Name())
					if seen[pkgDir] {
						continue
					}
					seen[pkgDir] = true
					if p := readNPMPackage(pkgDir, binDir, scope); p != nil {
						packages = append(packages, p)
					}
				}
				continue
			}
			pkgDir := filepath.Join(modulesDir, name)
			if seen[pkgDir] {
				continue
			}
			seen[pkgDir] = true
			if p := readNPMPackage(pkgDir, binDir, scope); p != nil {
				packages = append(packages, p)
			}
		}
	}
	if !foundAnyRoot {
		return detected("npm", "unavailable", "none", nil, nil)
	}
	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected("npm", "available", coverage, packages, unique(warnings))
}

func npmGlobalRoots() []string {
	var roots []string
	for _, key := range []string{"NPM_CONFIG_PREFIX", "npm_config_prefix"} {
		if v := strings.TrimSpace(os.Getenv(key)); filepath.IsAbs(v) {
			roots = append(roots, filepath.Clean(v))
		}
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		if data, err := readBounded(filepath.Join(home, ".npmrc"), 64<<10); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				k, v, ok := strings.Cut(line, "=")
				if ok && strings.TrimSpace(k) == "prefix" {
					v = strings.Trim(strings.TrimSpace(v), `"'`)
					if strings.HasPrefix(v, "~/") {
						v = filepath.Join(home, v[2:])
					}
					if filepath.IsAbs(v) {
						roots = append(roots, filepath.Clean(v))
					}
				}
			}
		}
		roots = append(roots,
			filepath.Join(home, ".npm-global"),
			filepath.Join(home, ".local"),
		)
	}
	roots = append(roots, "/usr/local", "/usr")
	return unique(roots)
}

func readNPMPackage(pkgDir, binDir, scope string) *Package {
	data, err := readBounded(filepath.Join(pkgDir, "package.json"), 256<<10)
	if err != nil {
		return nil
	}
	var manifest struct {
		Name        string          `json:"name"`
		Version     string          `json:"version"`
		Description string          `json:"description"`
		Bin         json.RawMessage `json:"bin"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.Name == "" {
		return nil
	}
	p := newPackage("npm", scope, manifest.Name, pkgDir)
	p.Source, p.Origin, p.Confidence = ptr("npm"), ptr("npm"), "inferred"
	p.Version = optionalString(manifest.Version)
	p.Description = optionalString(strings.TrimSpace(manifest.Description))
	p.Reason = "unknown"
	p.Evidence = append(p.Evidence, "npm global package.json")

	realPkgDir, _ := filepath.EvalSymlinks(pkgDir)
	var bins []string
	if len(manifest.Bin) > 0 {
		var single string
		if json.Unmarshal(manifest.Bin, &single) == nil && single != "" {
			base := manifest.Name
			if _, after, ok := strings.Cut(base, "/"); ok {
				base = after
			}
			bins = append(bins, base)
		} else {
			var multi map[string]string
			if json.Unmarshal(manifest.Bin, &multi) == nil {
				for binName := range multi {
					bins = append(bins, binName)
				}
				sort.Strings(bins)
			}
		}
	}
	for _, binName := range bins {
		if binName == "" || filepath.Base(binName) != binName {
			continue
		}
		candidate := filepath.Join(binDir, binName)
		if _, err := regularExecutable(candidate); err != nil {
			continue
		}
		if realPkgDir != "" {
			if resolved, err := filepath.EvalSymlinks(candidate); err == nil && strings.HasPrefix(resolved, realPkgDir+string(filepath.Separator)) {
				addToolPath(p, candidate)
			}
		}
	}
	return p
}

func pathScope(path string) string {
	home, err := os.UserHomeDir()
	if err == nil && filepath.IsAbs(home) {
		cleanHome := filepath.Clean(home)
		cleanPath := filepath.Clean(path)
		if cleanPath == cleanHome || strings.HasPrefix(cleanPath, cleanHome+string(filepath.Separator)) {
			return "user"
		}
	}
	return "system"
}
