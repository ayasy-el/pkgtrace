package pkgtrace

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var snapFilenamePattern = regexp.MustCompile(`^(.+)_([0-9]+|x[0-9]+)\.snap$`)

func snapDetector(ctx context.Context) discovery {
	snapsDir := "/var/lib/snapd/snaps"
	entries, err := os.ReadDir(snapsDir)
	if errors.Is(err, os.ErrNotExist) {
		return detected("snap", "unavailable", "none", nil, nil)
	}
	if err != nil {
		return detected("snap", "failed", "partial", nil, []string{"snap: " + err.Error()})
	}
	byName := map[string]*Package{}
	var warnings []string
	for _, entry := range entries {
		if ctx.Err() != nil {
			warnings = append(warnings, "snap: "+ctx.Err().Error())
			break
		}
		if entry.IsDir() {
			continue
		}
		m := snapFilenamePattern.FindStringSubmatch(entry.Name())
		if m == nil {
			continue
		}
		name, rev := m[1], m[2]
		if existing := byName[name]; existing != nil {
			// Keep the newest revision entry when multiple .snap files exist.
			if info, err := entry.Info(); err == nil && existing.Updated != nil && !info.ModTime().After(*existing.Updated) {
				continue
			}
		}
		p := newPackage("snap", "system", name, name)
		p.Source, p.Origin, p.Confidence = ptr("snap"), ptr("snap"), "verified"
		p.Reason = "unknown"
		if info, err := entry.Info(); err == nil {
			size := info.Size()
			t := info.ModTime().UTC()
			p.Size, p.SizeBasis = ptr(size), ptr("file")
			p.Updated = &t
		}
		p.Evidence = append(p.Evidence, "snapd archive revision "+rev)
		if yamlData, err := readBounded(filepath.Join("/snap", name, "current", "meta", "snap.yaml"), 64<<10); err == nil {
			for _, line := range strings.Split(string(yamlData), "\n") {
				if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
					continue
				}
				k, v, ok := strings.Cut(line, ":")
				if !ok {
					continue
				}
				k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
				switch k {
				case "version":
					if v != "" {
						p.Version = ptr(v)
					}
				case "summary":
					if v != "" {
						p.Description = ptr(v)
					}
				case "type":
					if v != "" {
						p.Evidence = append(p.Evidence, "snap type: "+v)
					}
				}
			}
		}
		if p.Version == nil {
			p.Version = ptr("r" + rev)
		}
		if binEntries, err := os.ReadDir("/snap/bin"); err == nil {
			for _, b := range binEntries {
				bn := b.Name()
				if bn == name || strings.HasPrefix(bn, name+".") {
					addToolPath(p, filepath.Join("/snap/bin", bn))
				}
			}
		}
		byName[name] = p
	}
	packages := make([]*Package, 0, len(byName))
	for _, p := range byName {
		packages = append(packages, p)
	}
	sort.Slice(packages, func(i, j int) bool { return packages[i].ID < packages[j].ID })
	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected("snap", "available", coverage, packages, unique(warnings))
}

func snapOwnerLookup(target string) map[string]bool {
	clean := filepath.Clean(target)
	if !strings.HasPrefix(clean, "/snap/bin/") {
		return nil
	}
	base := filepath.Base(clean)
	name, _, _ := strings.Cut(base, ".")
	if name == "" {
		return nil
	}
	return map[string]bool{name: true}
}

var nixStorePattern = regexp.MustCompile(`^/nix/store/[a-z0-9]{32}-(.+?)(?:-([0-9][^\s/]*))?$`)

func nixDetector(ctx context.Context) discovery {
	profiles := []struct {
		dir   string
		scope string
	}{
		{"/nix/var/nix/profiles/default", "system"},
		{"/run/current-system/sw", "system"},
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		profiles = append(profiles, struct {
			dir   string
			scope string
		}{filepath.Join(home, ".nix-profile"), "user"})
		state := strings.TrimSpace(os.Getenv("XDG_STATE_HOME"))
		if !filepath.IsAbs(state) {
			state = filepath.Join(home, ".local", "state")
		}
		profiles = append(profiles, struct {
			dir   string
			scope string
		}{filepath.Join(state, "nix", "profiles", "profile"), "user"})
	}
	foundAny := false
	byID := map[string]*Package{}
	var warnings []string
	for _, prof := range profiles {
		if ctx.Err() != nil {
			warnings = append(warnings, "nix: "+ctx.Err().Error())
			break
		}
		if _, err := os.Stat(prof.dir); err != nil {
			continue
		}
		foundAny = true
		if pkgs, ok := readNixManifest(filepath.Join(prof.dir, "manifest.json"), prof.scope); ok {
			for _, p := range pkgs {
				byID[p.ID] = p
			}
			continue
		}
		binDir := filepath.Join(prof.dir, "bin")
		entries, err := os.ReadDir(binDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if ctx.Err() != nil {
				break
			}
			link := filepath.Join(binDir, entry.Name())
			target, err := filepath.EvalSymlinks(link)
			if err != nil || !strings.HasPrefix(target, "/nix/store/") {
				continue
			}
			storeEntry := target
			parts := strings.SplitN(strings.TrimPrefix(target, "/nix/store/"), "/", 2)
			if len(parts) > 0 {
				storeEntry = "/nix/store/" + parts[0]
			}
			name, ver := parseNixStoreName(storeEntry)
			if name == "" {
				continue
			}
			p := newPackage("nix", prof.scope, name, storeEntry)
			p.Version = optionalString(ver)
			p.Source, p.Origin, p.Confidence = ptr("nix"), ptr("nix"), "inferred"
			p.Reason = "explicit"
			p.Evidence = append(p.Evidence, "nix profile symlink: "+storeEntry)
			if prev, exists := byID[p.ID]; exists {
				addToolPath(prev, link)
				continue
			}
			addToolPath(p, link)
			byID[p.ID] = p
		}
	}
	if !foundAny {
		return detected("nix", "unavailable", "none", nil, nil)
	}
	packages := make([]*Package, 0, len(byID))
	for _, p := range byID {
		packages = append(packages, p)
	}
	sort.Slice(packages, func(i, j int) bool { return packages[i].ID < packages[j].ID })
	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected("nix", "available", coverage, packages, unique(warnings))
}

func readNixManifest(path, scope string) ([]*Package, bool) {
	data, err := readBounded(path, 4<<20)
	if err != nil {
		return nil, false
	}
	var doc struct {
		Elements map[string]struct {
			AttrPath    string   `json:"attrPath"`
			OriginalURL string   `json:"originalUrl"`
			StorePaths  []string `json:"storePaths"`
		} `json:"elements"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || len(doc.Elements) == 0 {
		return nil, false
	}
	packages := []*Package{}
	for key, el := range doc.Elements {
		if len(el.StorePaths) == 0 {
			continue
		}
		storePath := el.StorePaths[0]
		name, ver := parseNixStoreName(storePath)
		if name == "" {
			name = key
		}
		p := newPackage("nix", scope, name, storePath)
		p.Version = optionalString(ver)
		p.Source, p.Origin, p.Confidence = ptr("nix"), ptr("nix"), "verified"
		p.Reason = "explicit"
		p.Evidence = append(p.Evidence, "nix profile manifest.json")
		if el.AttrPath != "" {
			p.Evidence = append(p.Evidence, "attr: "+el.AttrPath)
		}
		if el.OriginalURL != "" {
			p.Evidence = append(p.Evidence, "origin: "+el.OriginalURL)
		}
		packages = append(packages, p)
	}
	return packages, true
}

func parseNixStoreName(storePath string) (string, string) {
	m := nixStorePattern.FindStringSubmatch(storePath)
	if m == nil {
		return "", ""
	}
	return m[1], m[2]
}

func brewDetector(ctx context.Context) discovery {
	var prefixes []string
	if env := strings.TrimSpace(os.Getenv("HOMEBREW_PREFIX")); filepath.IsAbs(env) {
		prefixes = append(prefixes, filepath.Clean(env))
	}
	prefixes = append(prefixes, "/home/linuxbrew/.linuxbrew")
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		prefixes = append(prefixes, filepath.Join(home, ".linuxbrew"))
	}
	prefixes = unique(prefixes)
	foundAny := false
	packages := []*Package{}
	var warnings []string
	for _, prefix := range prefixes {
		if ctx.Err() != nil {
			warnings = append(warnings, "brew: "+ctx.Err().Error())
			break
		}
		cellar := filepath.Join(prefix, "Cellar")
		formulae, err := os.ReadDir(cellar)
		if err == nil {
			foundAny = true
			scope := pathScope(prefix)
			binDir := filepath.Join(prefix, "bin")
			for _, f := range formulae {
				if ctx.Err() != nil {
					break
				}
				if !f.IsDir() {
					continue
				}
				versions, err := os.ReadDir(filepath.Join(cellar, f.Name()))
				if err != nil {
					continue
				}
				for _, v := range versions {
					if !v.IsDir() {
						continue
					}
					kegDir := filepath.Join(cellar, f.Name(), v.Name())
					p := newPackage("brew", scope, f.Name(), f.Name()+"@"+v.Name())
					p.Version = ptr(v.Name())
					p.Source, p.Origin, p.Confidence = ptr("brew"), ptr("brew"), "verified"
					p.Reason = "unknown"
					p.Evidence = append(p.Evidence, "Homebrew Cellar keg")
					if receiptData, err := readBounded(filepath.Join(kegDir, "INSTALL_RECEIPT.json"), 256<<10); err == nil {
						var receipt struct {
							InstalledOnRequest *bool `json:"installed_on_request"`
							Source             struct {
								Tap string `json:"tap"`
							} `json:"source"`
						}
						if json.Unmarshal(receiptData, &receipt) == nil {
							if receipt.InstalledOnRequest != nil {
								if *receipt.InstalledOnRequest {
									p.Reason = "explicit"
								} else {
									p.Reason = "dependency"
								}
							}
							if receipt.Source.Tap != "" {
								p.Source = ptr(receipt.Source.Tap)
								p.Evidence = append(p.Evidence, "tap: "+receipt.Source.Tap)
							}
						}
					}
					if bins, err := os.ReadDir(filepath.Join(kegDir, "bin")); err == nil {
						for _, b := range bins {
							candidate := filepath.Join(binDir, b.Name())
							if _, err := regularExecutable(candidate); err == nil {
								addToolPath(p, candidate)
							} else {
								addToolPath(p, filepath.Join(kegDir, "bin", b.Name()))
							}
						}
					}
					packages = append(packages, p)
				}
			}
		}
		caskroom := filepath.Join(prefix, "Caskroom")
		casks, err := os.ReadDir(caskroom)
		if err == nil {
			foundAny = true
			scope := pathScope(prefix)
			for _, c := range casks {
				if !c.IsDir() {
					continue
				}
				versions, err := os.ReadDir(filepath.Join(caskroom, c.Name()))
				if err != nil {
					continue
				}
				for _, v := range versions {
					if !v.IsDir() || strings.HasPrefix(v.Name(), ".") {
						continue
					}
					p := newPackage("brew", scope, c.Name(), "cask:"+c.Name()+"@"+v.Name())
					p.Version = ptr(v.Name())
					p.Source, p.Origin, p.Confidence = ptr("cask"), ptr("cask"), "verified"
					p.Reason = "explicit"
					p.Evidence = append(p.Evidence, "Homebrew Caskroom")
					packages = append(packages, p)
				}
			}
		}
	}
	if !foundAny {
		return detected("brew", "unavailable", "none", nil, nil)
	}
	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected("brew", "available", coverage, packages, unique(warnings))
}

func pnpmDetector(ctx context.Context) discovery {
	var homes []string
	if env := strings.TrimSpace(os.Getenv("PNPM_HOME")); filepath.IsAbs(env) {
		homes = append(homes, filepath.Clean(env))
	}
	if data := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); filepath.IsAbs(data) {
		homes = append(homes, filepath.Join(filepath.Clean(data), "pnpm"))
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		homes = append(homes, filepath.Join(home, ".local", "share", "pnpm"))
	}
	homes = unique(homes)
	foundAny := false
	packages := []*Package{}
	var warnings []string
	seen := map[string]bool{}
	for _, pnpmHome := range homes {
		if ctx.Err() != nil {
			warnings = append(warnings, "pnpm: "+ctx.Err().Error())
			break
		}
		globalDir := filepath.Join(pnpmHome, "global")
		slots, err := os.ReadDir(globalDir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		foundAny = true
		if err != nil {
			warnings = append(warnings, "pnpm: "+err.Error())
			continue
		}
		for _, slot := range slots {
			if !slot.IsDir() {
				continue
			}
			modulesDir := filepath.Join(globalDir, slot.Name(), "node_modules")
			pkgs := scanNodeModules(modulesDir, pnpmHome, pathScope(modulesDir), "pnpm", seen)
			packages = append(packages, pkgs...)
		}
	}
	if !foundAny {
		return detected("pnpm", "unavailable", "none", nil, nil)
	}
	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected("pnpm", "available", coverage, packages, unique(warnings))
}

func bunDetector(ctx context.Context) discovery {
	var homes []string
	if env := strings.TrimSpace(os.Getenv("BUN_INSTALL")); filepath.IsAbs(env) {
		homes = append(homes, filepath.Clean(env))
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		homes = append(homes, filepath.Join(home, ".bun"))
	}
	homes = unique(homes)
	foundAny := false
	packages := []*Package{}
	var warnings []string
	seen := map[string]bool{}
	for _, bunHome := range homes {
		if ctx.Err() != nil {
			warnings = append(warnings, "bun: "+ctx.Err().Error())
			break
		}
		globalDir := filepath.Join(bunHome, "install", "global")
		modulesDir := filepath.Join(globalDir, "node_modules")
		if _, err := os.Stat(modulesDir); errors.Is(err, os.ErrNotExist) {
			continue
		}
		foundAny = true
		topLevel := readPackageJSONDeps(filepath.Join(globalDir, "package.json"))
		pkgs := scanNodeModulesFiltered(modulesDir, filepath.Join(bunHome, "bin"), pathScope(modulesDir), "bun", seen, topLevel)
		packages = append(packages, pkgs...)
	}
	if !foundAny {
		return detected("bun", "unavailable", "none", nil, nil)
	}
	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected("bun", "available", coverage, packages, unique(warnings))
}

func yarnDetector(ctx context.Context) discovery {
	var dirs []string
	if env := strings.TrimSpace(os.Getenv("YARN_GLOBAL_FOLDER")); filepath.IsAbs(env) {
		dirs = append(dirs, filepath.Clean(env))
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		xdgCfg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
		if !filepath.IsAbs(xdgCfg) {
			xdgCfg = filepath.Join(home, ".config")
		}
		xdgData := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
		if !filepath.IsAbs(xdgData) {
			xdgData = filepath.Join(home, ".local", "share")
		}
		dirs = append(dirs,
			filepath.Join(xdgCfg, "yarn", "global"),
			filepath.Join(xdgData, "yarn", "global"),
		)
	}
	dirs = unique(dirs)
	foundAny := false
	packages := []*Package{}
	var warnings []string
	seen := map[string]bool{}
	for _, globalDir := range dirs {
		if ctx.Err() != nil {
			warnings = append(warnings, "yarn: "+ctx.Err().Error())
			break
		}
		modulesDir := filepath.Join(globalDir, "node_modules")
		if _, err := os.Stat(modulesDir); errors.Is(err, os.ErrNotExist) {
			continue
		}
		foundAny = true
		binDir := filepath.Join(modulesDir, ".bin")
		topLevel := readPackageJSONDeps(filepath.Join(globalDir, "package.json"))
		pkgs := scanNodeModulesFiltered(modulesDir, binDir, pathScope(modulesDir), "yarn", seen, topLevel)
		packages = append(packages, pkgs...)
	}
	if !foundAny {
		return detected("yarn", "unavailable", "none", nil, nil)
	}
	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected("yarn", "available", coverage, packages, unique(warnings))
}

func readPackageJSONDeps(path string) map[string]bool {
	data, err := readBounded(path, 1<<20)
	if err != nil {
		return nil
	}
	var doc struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if json.Unmarshal(data, &doc) != nil || len(doc.Dependencies) == 0 {
		return nil
	}
	deps := make(map[string]bool, len(doc.Dependencies))
	for name := range doc.Dependencies {
		deps[name] = true
	}
	return deps
}

func scanNodeModules(modulesDir, binDir, scope, manager string, seen map[string]bool) []*Package {
	return scanNodeModulesFiltered(modulesDir, binDir, scope, manager, seen, nil)
}

func scanNodeModulesFiltered(modulesDir, binDir, scope, manager string, seen, allow map[string]bool) []*Package {
	entries, err := os.ReadDir(modulesDir)
	if err != nil {
		return nil
	}
	var packages []*Package
	visit := func(pkgName, pkgDir string) {
		if allow != nil && !allow[pkgName] {
			return
		}
		if seen[pkgDir] {
			return
		}
		seen[pkgDir] = true
		p := readNPMPackage(pkgDir, binDir, scope)
		if p == nil {
			return
		}
		p.Manager = manager
		p.Mechanism = manager
		p.ID = manager + ":" + scope + ":" + pkgDir
		p.Source, p.Origin = ptr(manager), ptr(manager)
		p.Evidence = []string{manager + " global package.json"}
		packages = append(packages, p)
	}
	for _, entry := range entries {
		if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if strings.HasPrefix(name, "@") {
			subEntries, err := os.ReadDir(filepath.Join(modulesDir, name))
			if err != nil {
				continue
			}
			for _, sub := range subEntries {
				if sub.IsDir() || sub.Type()&os.ModeSymlink != 0 {
					visit(name+"/"+sub.Name(), filepath.Join(modulesDir, name, sub.Name()))
				}
			}
			continue
		}
		visit(name, filepath.Join(modulesDir, name))
	}
	return packages
}

func miseDetector(ctx context.Context) discovery {
	var dataDir string
	if env := strings.TrimSpace(os.Getenv("MISE_DATA_DIR")); filepath.IsAbs(env) {
		dataDir = filepath.Clean(env)
	} else if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); filepath.IsAbs(xdg) {
		dataDir = filepath.Join(filepath.Clean(xdg), "mise")
	} else if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		dataDir = filepath.Join(home, ".local", "share", "mise")
	}
	if dataDir == "" {
		return detected("mise", "unavailable", "none", nil, nil)
	}
	installsDir := filepath.Join(dataDir, "installs")
	tools, err := os.ReadDir(installsDir)
	if errors.Is(err, os.ErrNotExist) {
		return detected("mise", "unavailable", "none", nil, nil)
	}
	if err != nil {
		return detected("mise", "failed", "partial", nil, []string{"mise: " + err.Error()})
	}
	shimsDir := filepath.Join(dataDir, "shims")
	scope := pathScope(dataDir)
	packages := []*Package{}
	var warnings []string
	for _, tool := range tools {
		if ctx.Err() != nil {
			warnings = append(warnings, "mise: "+ctx.Err().Error())
			break
		}
		if !tool.IsDir() || strings.HasPrefix(tool.Name(), ".") {
			continue
		}
		versions, err := os.ReadDir(filepath.Join(installsDir, tool.Name()))
		if err != nil {
			continue
		}
		for _, v := range versions {
			// Skip version alias symlinks like "latest" or "20".
			if v.Type()&os.ModeSymlink != 0 || !v.IsDir() || strings.HasPrefix(v.Name(), ".") {
				continue
			}
			verDir := filepath.Join(installsDir, tool.Name(), v.Name())
			p := newPackage("mise", scope, tool.Name(), tool.Name()+"@"+v.Name())
			p.Version = ptr(v.Name())
			p.Source, p.Origin, p.Confidence = ptr("mise"), ptr("mise"), "inferred"
			p.Reason = "explicit"
			p.Evidence = append(p.Evidence, "mise installs directory")
			if bins, err := os.ReadDir(filepath.Join(verDir, "bin")); err == nil {
				for _, b := range bins {
					shim := filepath.Join(shimsDir, b.Name())
					if _, err := regularExecutable(shim); err == nil {
						addToolPath(p, shim)
					} else {
						addToolPath(p, filepath.Join(verDir, "bin", b.Name()))
					}
				}
			}
			packages = append(packages, p)
		}
	}
	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected("mise", "available", coverage, packages, unique(warnings))
}
