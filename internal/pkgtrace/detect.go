package pkgtrace

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
)

type discovery struct {
	packages []*Package
	coverage Coverage
	warnings []string
	details  []string
}

func detected(id, status, coverage string, packages []*Package, warnings []string) discovery {
	var count *int64
	if status == "available" || len(packages) > 0 {
		count = ptr(int64(len(packages)))
	}
	return discovery{packages, Coverage{id, status, count, coverage}, warnings, nil}
}

func openRegular(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("not a regular file: %s", path)
	}
	return f, nil
}

func readBounded(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("unsupported file: %s", path)
	}
	f, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeded read limit: %s", path)
	}
	return data, err
}

func parseDesc(data string) map[string][]string {
	fields := map[string][]string{}
	key := ""
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSuffix(line, "\r")
		switch {
		case line == "":
			key = ""
		case key == "" && len(line) > 2 && strings.HasPrefix(line, "%") && strings.HasSuffix(line, "%"):
			key = line[1 : len(line)-1]
		case key != "":
			fields[key] = append(fields[key], line)
		}
	}
	return fields
}

func pacmanRecord(data string) *Package {
	fields := parseDesc(data)
	first := func(key string) string {
		if len(fields[key]) == 0 {
			return ""
		}
		return fields[key][0]
	}
	name, version := first("NAME"), first("VERSION")
	if name == "" || version == "" {
		return nil
	}
	p := newPackage("pacman", "system", name, name)
	p.packageBase = first("BASE")
	p.Version, p.Description, p.Architecture = ptr(version), optionalString(first("DESC")), optionalString(first("ARCH"))
	p.required, p.optional, p.provides = fields["DEPENDS"], fields["OPTDEPENDS"], fields["PROVIDES"]
	// Pacman omits %REASON% from local records for explicitly installed packages.
	switch first("REASON") {
	case "", "0":
		p.Reason = "explicit"
	case "1":
		p.Reason = "dependency"
	}
	if size, err := strconv.ParseInt(first("SIZE"), 10, 64); err == nil && size >= 0 {
		p.Size, p.SizeBasis = ptr(size), ptr("installed")
	}
	if date, err := strconv.ParseInt(first("INSTALLDATE"), 10, 64); err == nil && date > 0 && date <= 253402300799 {
		p.Updated = ptr(time.Unix(date, 0))
	}
	p.Evidence = append(p.Evidence, "pacman local database")
	return p
}

func pacmanDB(ctx context.Context, run runner) string {
	data, err := run(ctx, "pacman-conf", "DBPath")
	path := strings.TrimSpace(data)
	if err != nil || !filepath.IsAbs(path) || strings.Contains(path, "\n") {
		return "/var/lib/pacman"
	}
	return filepath.Clean(path)
}

func scanPacman(ctx context.Context, local string, names map[string]bool) ([]*Package, bool, error) {
	before, err := os.Stat(local)
	if err != nil {
		return nil, false, err
	}
	entries, err := os.ReadDir(local)
	if err != nil {
		return nil, false, err
	}
	packages := []*Package{}
	var bad int
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return packages, false, err
		}
		if !e.IsDir() {
			continue
		}
		if len(names) > 0 {
			base, _, ok := strings.Cut(e.Name(), "-")
			if !ok {
				continue
			}
			matches := names[base]
			if !matches {
				for name := range names {
					if strings.HasPrefix(e.Name(), name+"-") {
						matches = true
						break
					}
				}
			}
			if !matches {
				continue
			}
		}
		desc, err := readBounded(filepath.Join(local, e.Name(), "desc"), 1<<20)
		if err != nil {
			bad++
			continue
		}
		p := pacmanRecord(string(desc))
		if p == nil {
			bad++
			continue
		}
		if len(names) == 0 || names[p.Name] {
			packages = append(packages, p)
		}
	}
	after, err := os.Stat(local)
	changed := err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime())
	if bad > 0 {
		err = fmt.Errorf("%d local package records unreadable or malformed", bad)
	}
	return packages, changed, err
}

func pacman(ctx context.Context, run runner, names map[string]bool, includeSources bool) discovery {
	if _, err := exec.LookPath("pacman"); err != nil {
		return detected("pacman", "unavailable", "none", nil, nil)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	dir := filepath.Join(pacmanDB(ctx, run), "local")
	packages, changed, err := scanPacman(ctx, dir, names)
	if changed {
		packages, changed, err = scanPacman(ctx, dir, names)
	}
	var warnings []string
	if err != nil {
		warnings = append(warnings, "pacman: "+err.Error())
	}
	if changed {
		warnings = append(warnings, "pacman: local database changed during discovery")
	}
	if len(packages) == 0 && err != nil {
		return detected("pacman", "failed", "partial", packages, warnings)
	}
	if includeSources && len(packages) > 0 {
		repos, complete := syncRepositories(ctx, run, packages, len(names) > 0)
		if !complete {
			warnings = append(warnings, "pacman: current repository coverage incomplete")
		}
		for _, p := range packages {
			if repo := repos[p.Name]; repo != "" {
				p.Source, p.Origin, p.Confidence = ptr(repo), ptr(repo), "verified"
				p.Evidence = append(p.Evidence, "current repository match in local sync database")
			} else if complete {
				p.Source, p.Confidence = ptr("foreign"), "verified"
				p.Evidence = append(p.Evidence, "no matching package in configured local sync databases")
			}
		}
	}

	if cache, err := os.UserCacheDir(); err == nil {
		aurEvidence(ctx, packages, cache)
	}

	coverage := "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	return detected("pacman", "available", coverage, packages, warnings)
}

// A qualified query keeps libalpm from loading all repository indexes for one
// package. An absent or unreadable index leaves foreign status unknown.
func syncRepositories(ctx context.Context, run runner, packages []*Package, targeted bool) (map[string]string, bool) {
	repos := map[string]string{}
	if targeted && len(packages) == 1 {
		list, err := run(ctx, "pacman-conf", "--repo-list")
		names := strings.Fields(list)
		if err != nil || len(names) == 0 {
			return repos, false
		}
		name := packages[0].Name
		complete := true
		for _, repo := range names {
			output, err := run(ctx, "pacman", "-Si", "--", repo+"/"+name)
			if err != nil && (!strings.Contains(err.Error(), "was not found") || strings.Contains(err.Error(), "database file for")) {
				// A normal miss is reported as "package 'repo/name' was not found".
				complete = false
			}
			if err == nil && output != "" {
				repos[name] = repo
				break
			}
		}
		return repos, complete
	}
	listing, err := run(ctx, "pacman", "-Sl")
	for listing != "" {
		var line string
		line, listing, _ = strings.Cut(listing, "\n")
		fields := strings.Fields(line)
		if len(fields) >= 3 && repos[fields[1]] == "" {
			repos[fields[1]] = fields[0]
		}
	}
	return repos, err == nil && len(repos) > 0
}

func pacmanNames(ctx context.Context, run runner, args ...string) (map[string]bool, error) {
	output, err := run(ctx, "pacman", args...)
	names := map[string]bool{}
	for _, name := range strings.Fields(output) {
		names[name] = true
	}
	return names, err
}

func owner(ctx context.Context, run runner, path string) (map[string]bool, error) {
	// Check the exact file list for the basename package before asking
	// libalpm to search every local package. The basename alone is never
	// treated as ownership evidence.
	candidate := filepath.Base(path)
	if _, err := regularExecutable(path); err == nil && candidate != "." && candidate != ".." {
		if files, err := run(ctx, "pacman", "-Ql", "--", candidate); err == nil {
			canonical := path
			if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
				canonical = filepath.Join(dir, candidate)
			}
			for _, line := range strings.Split(files, "\n") {
				name, file, ok := strings.Cut(line, " ")
				if ok && name == candidate && (file == path || file == canonical) {
					return map[string]bool{candidate: true}, nil
				}
			}
		}
	}
	names, err := pacmanNames(ctx, run, "-Qoq", "--", path)
	if err != nil && strings.Contains(err.Error(), "No package owns") {
		err = nil
	}
	return names, err
}

func flatpak(ctx context.Context, run runner) discovery {
	if _, err := exec.LookPath("flatpak"); err != nil {
		return detected("flatpak", "unavailable", "none", nil, nil)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	packages := []*Package{}
	var warnings []string
	var successful int
	for _, scope := range []string{"user", "system"} {
		for _, kind := range []string{"app", "runtime"} {
			output, err := run(ctx, "flatpak", "list", "--"+scope, "--"+kind, "--columns=ref,name,version,origin,size,installation,description")
			if err != nil {
				warnings = append(warnings, "flatpak "+scope+": "+err.Error())
				continue
			}
			successful++
			for _, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
				if line == "" {
					continue
				}
				fields := strings.SplitN(line, "\t", 7)
				if len(fields) == 6 {
					fields = append(fields, "")
				}
				if len(fields) != 7 {
					warnings = append(warnings, "flatpak "+scope+": unrecognized inventory row")
					continue
				}
				ref := strings.Split(fields[0], "/")
				if len(ref) == 4 && (ref[0] == "app" || ref[0] == "runtime") {
					ref = ref[1:]
				}
				if len(ref) != 3 || ref[0] == "" || ref[1] == "" || ref[2] == "" {
					warnings = append(warnings, "flatpak "+scope+": invalid ref")
					continue
				}
				p := newPackage("flatpak", scope, ref[0], fields[5]+":"+kind+"/"+strings.Join(ref, "/"))
				p.displayName = fields[1]
				p.Description, p.Version, p.Architecture = optionalString(fields[6]), optionalString(fields[2]), optionalString(ref[1])
				p.Source, p.Origin = optionalString(fields[3]), optionalString(fields[3])
				if p.Origin != nil {
					p.Confidence = "verified"
				}
				size := strings.TrimSpace(strings.ReplaceAll(fields[4], "\u00a0", " "))
				if bytes, err := parseSize(size); err == nil && !strings.Contains(size, ".") {
					// Human-sized flatpak values are rounded even when displayed as integers.
					if strings.TrimRight(size, " B0123456789") == "" {
						p.Size, p.SizeBasis = ptr(bytes), ptr("installed")
					}
				}
				p.Evidence = append(p.Evidence, "local Flatpak installation "+fields[5])
				packages = append(packages, p)
			}
		}
	}
	status, coverage := "available", "complete"
	if len(warnings) > 0 {
		coverage = "partial"
	}
	if successful == 0 {
		status = "failed"
	}
	return detected("flatpak", status, coverage, packages, unique(warnings))
}

func unique(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, v := range values {
		if !seen[v] {
			result = append(result, v)
			seen[v] = true
		}
	}
	return result
}

func regularExecutable(path string) (os.FileInfo, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 {
		return nil, fmt.Errorf("not an executable regular file")
	}
	return st, nil
}

func isAppImage(path string) bool {
	file, err := openRegular(path)
	if err != nil {
		return false
	}
	defer file.Close()
	var prefix [11]byte
	_, err = io.ReadFull(file, prefix[:])
	return err == nil && string(prefix[:4]) == "\x7fELF" && string(prefix[8:10]) == "AI" && (prefix[10] == 1 || prefix[10] == 2)
}

func portablePackage(path string, st os.FileInfo, appImage bool) *Package {
	scope := "system"
	home, _ := os.UserHomeDir()
	if home != "" && strings.HasPrefix(path, filepath.Clean(home)+"/") {
		scope = "user"
	}
	name := filepath.Base(path)
	if appImage && strings.EqualFold(filepath.Ext(name), ".AppImage") {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	p := newPackage("none", scope, name, path)
	p.Path, p.Size, p.SizeBasis = ptr(path), ptr(st.Size()), ptr("artifact")
	p.Paths = append(p.Paths, PathEvidence{path, "executable"})
	p.Mechanism = "unmanaged"
	p.Source = ptr("unmanaged")
	p.Evidence = append(p.Evidence, "no owner found by supported ownership checks")
	if appImage {
		p.Mechanism, p.Source, p.Confidence = "appimage", ptr("AppImage"), "verified"
		p.Evidence = []string{"ELF header with AppImage magic"}
	}
	return p
}

func desktopExecutable(data string) string {
	inEntry := false
	scanner := bufio.NewScanner(strings.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if !inEntry || !strings.HasPrefix(line, "Exec=") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, "Exec="))
		if strings.HasPrefix(value, "\"") {
			var ok bool
			value, _, ok = strings.Cut(value[1:], "\"")
			if !ok {
				return ""
			}
		} else {
			fields := strings.Fields(value)
			if len(fields) == 0 {
				return ""
			}
			value = fields[0]
		}
		if strings.ContainsAny(value, "\\%") {
			return ""
		}
		if filepath.IsAbs(value) {
			return filepath.Clean(value)
		}
		if !strings.ContainsRune(value, '/') {
			path, err := exec.LookPath(value)
			if err == nil {
				path, _ = filepath.Abs(path)
				return path
			}
		}
		return ""
	}
	return ""
}

func portable(ctx context.Context, run runner, roots []string, unmanaged bool) (discovery, discovery) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	apps, unknown := []*Package{}, []*Package{}
	var warnings, details, ownershipWarnings []string
	explicit := map[string]bool{}
	for _, root := range roots {
		if path, err := filepath.Abs(root); err == nil {
			explicit[path] = true
		}
	}
	home, _ := os.UserHomeDir()
	pathRoots := filepath.SplitList(os.Getenv("PATH"))
	scanRoots := append([]string{"/opt"}, roots...)
	if home != "" {
		scanRoots = append(scanRoots, filepath.Join(home, "Applications"), filepath.Join(home, "AppImages"))
	}
	seen := map[string]bool{}
	owned := map[string]bool{}
	ownershipAvailable := true
	if _, err := exec.LookPath("pacman"); unmanaged && err == nil {
		output, err := run(ctx, "pacman", "-Qlq")
		if err != nil {
			ownershipWarnings = append(ownershipWarnings, "manual: pacman ownership lookup failed: "+err.Error())
			ownershipAvailable = false
		} else {
			for output != "" {
				var path string
				path, output, _ = strings.Cut(output, "\n")
				if !strings.HasSuffix(path, "/") {
					owned[path] = true
				}
			}
		}
	}
	visit := func(path string) {
		if ctx.Err() != nil || seen[path] {
			return
		}
		seen[path] = true
		st, err := regularExecutable(path)
		if err != nil {
			return
		}
		if isAppImage(path) {
			apps = append(apps, portablePackage(path, st, true))
			return
		}
		if !unmanaged {
			return
		}
		if !ownershipAvailable || owned[path] {
			return
		}
		if resolved, err := filepath.EvalSymlinks(path); err == nil && owned[resolved] {
			return
		}
		unknown = append(unknown, portablePackage(path, st, false))
	}
	const scanLimit = 24000
	visited := 0
	walk := func(root string, depth int, consume func(string)) {
		root, err := filepath.Abs(root)
		if err != nil {
			return
		}
		filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				if !explicit[root] && errors.Is(err, os.ErrPermission) {
					details = append(details, "portable scan: "+err.Error())
				} else if explicit[root] || !errors.Is(err, os.ErrNotExist) {
					warnings = append(warnings, "portable scan: "+err.Error())
				}
				return nil
			}
			if ctx.Err() != nil || visited >= scanLimit {
				return filepath.SkipAll
			}
			visited++
			if d.IsDir() {
				if path != root && strings.Count(strings.TrimPrefix(path, root), string(filepath.Separator)) >= depth {
					return filepath.SkipDir
				}
				return nil
			}
			consume(path)
			return nil
		})
	}
	if !unmanaged {
		desktopRoots := []string{"/usr/share/applications", "/usr/local/share/applications"}
		dataHome := os.Getenv("XDG_DATA_HOME")
		if dataHome == "" && home != "" {
			dataHome = filepath.Join(home, ".local", "share")
		}
		if filepath.IsAbs(dataHome) {
			desktopRoots = append(desktopRoots, filepath.Join(dataHome, "applications"))
		}
		for _, dataRoot := range filepath.SplitList(os.Getenv("XDG_DATA_DIRS")) {
			if filepath.IsAbs(dataRoot) {
				desktopRoots = append(desktopRoots, filepath.Join(dataRoot, "applications"))
			}
		}
		for _, root := range unique(desktopRoots) {
			walk(root, 2, func(path string) {
				if filepath.Ext(path) != ".desktop" {
					return
				}
				data, err := readBounded(path, 64<<10)
				if err != nil {
					return
				}
				if executable := desktopExecutable(string(data)); executable != "" {
					visit(executable)
				}
			})
		}
	}
	for _, path := range unique(scanRoots) {
		if path != "" {
			walk(path, 3, visit)
		}
	}
	for _, path := range unique(pathRoots) {
		if filepath.IsAbs(path) {
			walk(path, 1, visit)
		}
	}
	if visited >= scanLimit {
		warnings = append(warnings, "portable scan: entry limit reached")
	}
	if ctx.Err() != nil {
		warnings = append(warnings, "portable scan: "+ctx.Err().Error())
	}
	appResult := detected("appimage", "available", "partial", apps, unique(warnings))
	unknownResult := detected("manual", "disabled", "none", nil, nil)
	if unmanaged {
		unknownResult = detected("manual", "available", "partial", unknown, unique(append(warnings, ownershipWarnings...)))
	}
	appResult.details, unknownResult.details = unique(details), unique(details)
	return appResult, unknownResult
}

func discover(ctx context.Context, run runner, o options, exactNames map[string]bool) envelope {
	e := envelope{"1.0", []*Package{}, []string{}, map[string]Coverage{}, false}
	packages := []*Package{}
	include := func(id string) bool {
		if o.orphans {
			return id == "pacman"
		}
		if o.unmanaged && !o.full {
			return id == "manual"
		}
		if (id == "pacman" || id == "dpkg" || id == "rpm" || id == "apk" || id == "pkg" || id == "snap") && len(o.scopes) > 0 && !containsFold(o.scopes, "system") {
			return false
		}
		if len(o.managers) == 0 {
			return id != "manual" || o.full
		}
		if id == "manual" || id == "appimage" {
			return id == "appimage" && containsFold(o.managers, "none")
		}
		return containsFold(o.managers, id)
	}
	wantGraph := o.command == "deps" || o.command == "why" || o.command == "trace" ||
		wants(o.columns, "dependencies", "required_by") || wants(o.sortBy, "dependencies", "required_by")
	ids := []string{"pacman", "dpkg", "rpm", "apk", "pkg", "snap", "nix", "brew", "flatpak", "appimage", "manual", "uv", "pipx", "go", "cargo", "npm", "pnpm", "yarn", "bun", "mise"}
	ch := make(chan discovery, len(ids))
	var workers sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, id := range ids {
		if !include(id) {
			e.Coverage[id] = detected(id, "disabled", "none", nil, nil).coverage
			continue
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			switch id {
			case "pacman":
				ch <- pacman(ctx, run, exactNames, o.command != "trace" || o.json || o.showSource)
			case "dpkg":
				ch <- dpkgDetector(ctx)
			case "rpm":
				ch <- rpmDetector(ctx, run, wantGraph)
			case "apk":
				ch <- apkDetector(ctx)
			case "pkg":
				ch <- freebsdPkgDetector(ctx, run)
			case "snap":
				ch <- snapDetector(ctx)
			case "nix":
				ch <- nixDetector(ctx)
			case "brew":
				ch <- brewDetector(ctx)
			case "pnpm":
				ch <- pnpmDetector(ctx)
			case "yarn":
				ch <- yarnDetector(ctx)
			case "bun":
				ch <- bunDetector(ctx)
			case "mise":
				ch <- miseDetector(ctx)
			case "flatpak":
				ch <- flatpak(ctx, run)
			case "uv", "pipx":
				ch <- pythonDetector(ctx, run, id)
			case "go":
				ch <- goDetector(ctx)
			case "cargo":
				ch <- cargoDetector(ctx)
			case "npm":
				ch <- npmDetector(ctx)
			case "appimage", "manual":
				apps, unmanaged := portable(ctx, run, o.roots, id == "manual" && (o.unmanaged || o.full))
				if id == "appimage" {
					ch <- apps
				} else {
					ch <- unmanaged
				}
			}
		}()
	}
	workers.Wait()
	close(ch)
	for d := range ch {
		e.Coverage[d.coverage.Detector] = d.coverage
		packages = append(packages, d.packages...)
		e.Warnings = append(e.Warnings, d.warnings...)
		if o.verbose || o.strict || o.json {
			e.Warnings = append(e.Warnings, d.details...)
		}
		e.Partial = e.Partial || len(d.warnings) > 0 || len(d.details) > 0 || d.coverage.Status == "failed"
	}
	sort.Strings(e.Warnings)
	sort.Slice(packages, func(i, j int) bool { return packages[i].ID < packages[j].ID })
	seen := map[string]bool{}
	filtered := packages[:0]
	for _, p := range packages {
		if !seen[p.ID] {
			filtered = append(filtered, p)
			seen[p.ID] = true
		}
	}
	e.Results = filtered
	return e
}

func containsFold(items []string, value string) bool {
	for _, item := range items {
		if strings.EqualFold(item, value) {
			return true
		}
	}
	return false
}

func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return '�'
		}
		return r
	}, s)
}
