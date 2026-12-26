package pkgtrace

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type executable struct {
	path   string
	active bool
}

func indexPath(ctx context.Context) map[string][]executable {
	files := map[string][]executable{}
	seen := map[string]bool{}
	remaining := 24000
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		dir = filepath.Clean(dir)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if ctx.Err() != nil || remaining == 0 {
				return files
			}
			remaining--
			if entry.IsDir() {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			if _, err := regularExecutable(path); err != nil {
				continue
			}
			files[entry.Name()] = append(files[entry.Name()], executable{path, len(files[entry.Name()]) == 0})
		}
	}
	return files
}

func setInventoryPath(p *Package, index map[string][]executable) {
	if p.Path == nil {
		return
	}
	for _, match := range index[filepath.Base(*p.Path)] {
		if match.path == *p.Path {
			p.Active = ptr(match.active)
			return
		}
	}
	p.Active = ptr(false)
}

func enrichPaths(ctx context.Context, run runner, e *envelope, packages []*Package) {
	index := indexPath(ctx)
	byPath := map[string]executable{}
	for _, matches := range index {
		for _, match := range matches {
			byPath[match.path] = match
		}
	}
	byName := map[string]*Package{}
	names := []string{}
	for _, p := range packages {
		setInventoryPath(p, index)
		if p.Manager == "pacman" {
			byName[p.Name] = p
			names = append(names, p.Name)
		}
	}
	if len(names) == 0 {
		return
	}
	args := []string{"-Ql", "--"}
	if len(names) == e.Coverage["pacman"].packageCount() {
		args = args[:1]
	} else {
		args = append(args, names...)
	}
	listing, err := run(ctx, "pacman", args...)
	if err != nil {
		warn(e, "pacman executable discovery: "+err.Error())
		return
	}
	for listing != "" {
		var line string
		line, listing, _ = strings.Cut(listing, "\n")
		name, path, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		match, ok := byPath[path]
		if p := byName[name]; ok && p != nil {
			attachPath(p, []PathEvidence{{match.path, "pacman file list"}}, match.active)
		}
	}
}

func pathTarget(target string) bool {
	slash := strings.IndexByte(target, '/')
	colon := strings.IndexByte(target, ':')
	return slash >= 0 && (colon < 0 || slash < colon)
}

func ownerPaths(ctx context.Context, run runner, path string) (map[string][]PathEvidence, []string) {
	matches := map[string][]PathEvidence{}
	var warnings []string
	if _, err := os.Stat(path); err != nil {
		return matches, nil
	}
	locations := []PathEvidence{{path, "requested or PATH path"}}
	if resolved, err := filepath.EvalSymlinks(path); err == nil && path != resolved {
		locations = append(locations, PathEvidence{resolved, "resolved symlink target"})
	}
	for _, location := range locations {
		ownershipPath := location.Path
		if location.Basis != "resolved symlink target" {
			// pacman can follow the final symlink. Use package file records if
			// the input itself is a link so target ownership stays separate.
			if info, err := os.Lstat(ownershipPath); err == nil && info.Mode()&fs.ModeSymlink != 0 {
				names, err := owner(ctx, run, ownershipPath)
				if err != nil {
					warnings = append(warnings, "pacman ownership: "+err.Error())
					continue
				}
				for name := range names {
					output, err := run(ctx, "pacman", "-Qlq", "--", name)
					if err != nil {
						warnings = append(warnings, "pacman file list: "+err.Error())
						continue
					}
					for _, file := range strings.Split(output, "\n") {
						parent, parentErr := filepath.EvalSymlinks(filepath.Dir(ownershipPath))
						if file == ownershipPath || parentErr == nil && file == filepath.Join(parent, filepath.Base(ownershipPath)) {
							matches[name] = append(matches[name], PathEvidence{ownershipPath, "owned symlink"})
							break
						}
					}
				}
				continue
			}
		}
		names, err := owner(ctx, run, ownershipPath)
		if err != nil {
			warnings = append(warnings, "pacman ownership: "+err.Error())
			continue
		}
		for name := range names {
			matches[name] = append(matches[name], location)
		}
	}
	return matches, warnings
}

func attachPath(p *Package, paths []PathEvidence, active bool) {
	if len(paths) == 0 {
		return
	}
	if p.Path == nil || active && (p.Active == nil || !*p.Active) {
		p.Path = ptr(paths[0].Path)
		p.Active = ptr(active)
	}
	for _, path := range paths {
		seen := false
		for _, previous := range p.Paths {
			seen = seen || previous == path
		}
		if !seen {
			p.Paths = append(p.Paths, path)
		}
	}
}

func pathCandidates(target string) []executable {
	if pathTarget(target) {
		path, err := filepath.Abs(target)
		if err != nil {
			return nil
		}
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			if !filepath.IsAbs(dir) {
				continue
			}
			candidate := filepath.Join(dir, filepath.Base(path))
			if _, err := regularExecutable(candidate); err == nil {
				active := candidate == path
				if !active {
					if a, errA := os.Stat(candidate); errA == nil {
						if b, errB := os.Stat(path); errB == nil {
							active = os.SameFile(a, b)
						}
					}
				}
				return []executable{{path, active}}
			}
		}
		return []executable{{path, false}}
	}
	var result []executable
	seen := map[string]bool{}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, target)
		if seen[path] {
			continue
		}
		seen[path] = true
		if _, err := regularExecutable(path); err == nil {
			result = append(result, executable{path, len(result) == 0})
		}
	}
	return result
}

func targetMatches(p *Package, target string) bool {
	if p.ID == target || p.Name == target {
		return true
	}
	manager, id, qualified := strings.Cut(target, ":")
	if qualified {
		return p.Manager == manager && (p.Name == id || p.native == id)
	}
	return p.Manager == "flatpak" && p.displayName == target
}

func resolve(ctx context.Context, run runner, e *envelope, target string, o options, allowUnmanaged bool, cached map[string][]PathEvidence) []*Package {
	packages := e.Results.([]*Package)
	found := []*Package{}
	seen := map[string]bool{}
	accept := func(p *Package) {
		if !seen[p.ID] && matchesPackage(p, o) {
			seen[p.ID] = true
			found = append(found, p)
		}
	}
	for _, p := range packages {
		if !pathTarget(target) && targetMatches(p, target) || p.ID == target {
			accept(p)
		}
	}
	if !pathTarget(target) && strings.Contains(target, ":") {
		return found
	}
	for _, candidate := range pathCandidates(target) {
		managed := false
		if e.Coverage["pacman"].Status == "available" {
			owners := cached
			var warnings []string
			if owners == nil {
				owners, warnings = ownerPaths(ctx, run, candidate.path)
			}
			for _, w := range warnings {
				warn(e, w)
			}
			managed = len(owners) > 0 || len(warnings) > 0
			for _, p := range packages {
				if p.Manager == "pacman" && len(owners[p.Name]) > 0 {
					attachPath(p, owners[p.Name], candidate.active)
					accept(p)
				}
			}
		}
		for _, mgr := range []struct {
			id    string
			basis string
		}{
			{"dpkg", "dpkg file list"},
			{"rpm", "rpm database query"},
			{"apk", "apk installed database"},
			{"pkg", "pkg which query"},
			{"snap", "snap bin symlink"},
		} {
			if e.Coverage[mgr.id].Status != "available" {
				continue
			}
			locations := []PathEvidence{{candidate.path, mgr.basis}}
			if resolved, err := filepath.EvalSymlinks(candidate.path); err == nil && resolved != candidate.path {
				locations = append(locations, PathEvidence{resolved, "resolved symlink target"})
			}
			for _, loc := range locations {
				var names map[string]bool
				switch mgr.id {
				case "dpkg":
					names, _ = dpkgOwnerLookup(ctx, run, loc.Path)
				case "rpm":
					names, _ = rpmOwnerLookup(ctx, run, loc.Path)
				case "apk":
					names = apkOwnerLookup(loc.Path)
				case "pkg":
					names, _ = freebsdPkgOwnerLookup(ctx, run, loc.Path)
				case "snap":
					names = snapOwnerLookup(loc.Path)
				}
				if len(names) > 0 {
					managed = true
				}
				for _, p := range packages {
					if p.Manager == mgr.id && names[p.Name] {
						attachPath(p, []PathEvidence{loc}, candidate.active)
						accept(p)
					}
				}
			}
		}
		for _, p := range packages {
			if p.Path != nil && *p.Path == candidate.path {
				p.Active = ptr(candidate.active)
				accept(p)
				managed = true
			}
			for _, evidence := range p.Paths {
				if evidence.Path == candidate.path {
					attachPath(p, []PathEvidence{evidence}, candidate.active)
					accept(p)
					managed = true
					break
				}
			}
		}
		if managed || !allowUnmanaged || e.Coverage["pacman"].Status == "failed" || cached != nil && e.Partial && len(cached) == 0 {
			continue
		}
		if st, err := regularExecutable(candidate.path); err == nil {
			p := portablePackage(candidate.path, st, isAppImage(candidate.path))
			p.Active = ptr(candidate.active)
			accept(p)
		}
	}
	return found
}
