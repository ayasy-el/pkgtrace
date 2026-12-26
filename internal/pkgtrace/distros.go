package pkgtrace

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const recordSep = "\x1f"

func dpkgPaths() (statusPath, extendedPath string) {
	if prefix := strings.TrimSpace(os.Getenv("PREFIX")); filepath.IsAbs(prefix) {
		p := filepath.Join(filepath.Clean(prefix), "var", "lib", "dpkg", "status")
		if _, err := os.Stat(p); err == nil {
			return p, filepath.Join(filepath.Clean(prefix), "var", "lib", "apt", "extended_states")
		}
	}
	return "/var/lib/dpkg/status", "/var/lib/apt/extended_states"
}

func dpkgDetector(ctx context.Context) discovery {
	statusPath, extendedPath := dpkgPaths()
	data, err := readBounded(statusPath, 32<<20)
	if errors.Is(err, os.ErrNotExist) {
		return detected("dpkg", "unavailable", "none", nil, nil)
	}
	if err != nil {
		return detected("dpkg", "failed", "partial", nil, []string{"dpkg status: " + err.Error()})
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return detected("dpkg", "unavailable", "none", nil, nil)
	}
	autoSet, hasExtended := readAPTExtendedStates(extendedPath)
	packages := parseDPKGStatus(string(data), autoSet, hasExtended, ctx)
	var warnings []string
	coverage := "complete"
	if ctx.Err() != nil {
		warnings = append(warnings, "dpkg: "+ctx.Err().Error())
		coverage = "partial"
	}
	return detected("dpkg", "available", coverage, packages, warnings)
}

func readAPTExtendedStates(path string) (map[string]bool, bool) {
	data, err := readBounded(path, 8<<20)
	if err != nil {
		return nil, false
	}
	auto := map[string]bool{}
	for _, block := range strings.Split(string(data), "\n\n") {
		var pkg, arch, autoVal string
		for _, line := range strings.Split(block, "\n") {
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			k, v = strings.TrimSpace(k), strings.TrimSpace(v)
			switch k {
			case "Package":
				pkg = v
			case "Architecture":
				arch = v
			case "Auto-Installed":
				autoVal = v
			}
		}
		if pkg != "" && autoVal == "1" {
			auto[pkg] = true
			if arch != "" {
				auto[pkg+":"+arch] = true
			}
		}
	}
	return auto, true
}

func parseDPKGStatus(text string, autoSet map[string]bool, hasExtended bool, ctx context.Context) []*Package {
	packages := []*Package{}
	nameCount := map[string]int{}
	type rawEntry struct {
		name, version, arch, section, source, desc, multiArch string
		depends, recommends, provides                         string
		sizeKiB                                               int64
		hasSize                                               bool
	}
	entries := []rawEntry{}
	for _, block := range strings.Split(text, "\n\n") {
		if ctx.Err() != nil {
			break
		}
		if strings.TrimSpace(block) == "" {
			continue
		}
		var e rawEntry
		var status string
		for _, line := range strings.Split(block, "\n") {
			if line == "" || line[0] == ' ' || line[0] == '\t' {
				continue
			}
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			k, v = strings.TrimSpace(k), strings.TrimSpace(v)
			switch k {
			case "Package":
				e.name = v
			case "Status":
				status = v
			case "Version":
				e.version = v
			case "Architecture":
				e.arch = v
			case "Section":
				e.section = v
			case "Source":
				e.source = v
			case "Multi-Arch":
				e.multiArch = v
			case "Installed-Size":
				if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
					e.sizeKiB = n
					e.hasSize = true
				}
			case "Description":
				e.desc = v
			case "Depends", "Pre-Depends":
				if e.depends == "" {
					e.depends = v
				} else {
					e.depends += ", " + v
				}
			case "Recommends", "Suggests":
				if e.recommends == "" {
					e.recommends = v
				} else {
					e.recommends += ", " + v
				}
			case "Provides":
				if e.provides == "" {
					e.provides = v
				} else {
					e.provides += ", " + v
				}
			}
		}
		if e.name == "" || status != "install ok installed" {
			continue
		}
		nameCount[e.name]++
		entries = append(entries, e)
	}
	for _, e := range entries {
		native := e.name
		if (nameCount[e.name] > 1 || e.multiArch == "same") && e.arch != "" {
			native = e.name + ":" + e.arch
		}
		p := newPackage("dpkg", "system", e.name, native)
		p.Version = optionalString(e.version)
		p.Architecture = optionalString(e.arch)
		p.Description = optionalString(e.desc)
		p.Source, p.Origin = ptr("dpkg"), ptr("dpkg")
		p.Confidence = "verified"
		if e.hasSize {
			size := e.sizeKiB * 1024
			p.Size, p.SizeBasis = ptr(size), ptr("installed")
		}
		p.Evidence = append(p.Evidence, "dpkg status database")
		p.required = parseDPKGDepList(e.depends)
		p.optional = parseDPKGDepList(e.recommends)
		p.provides = parseDPKGDepList(e.provides)
		if e.section != "" {
			p.Evidence = append(p.Evidence, "section: "+e.section)
		}
		if e.source != "" && e.source != e.name {
			p.Evidence = append(p.Evidence, "source package: "+e.source)
		}
		if hasExtended {
			if autoSet[e.name+":"+e.arch] || autoSet[e.name] {
				p.Reason = "dependency"
				p.Evidence = append(p.Evidence, "apt extended_states: Auto-Installed")
			} else {
				p.Reason = "explicit"
				p.Evidence = append(p.Evidence, "apt extended_states: manual or default")
			}
		}
		packages = append(packages, p)
	}
	return packages
}

func dpkgOwnerLookup(ctx context.Context, run runner, path string) (map[string]bool, error) {
	if _, err := exec.LookPath("dpkg-query"); err != nil {
		return nil, nil
	}
	output, err := run(ctx, "dpkg-query", "-S", "--", path)
	if err != nil {
		return nil, nil
	}
	names := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		lhs, _, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		for _, part := range strings.Split(lhs, ",") {
			name := strings.TrimSpace(part)
			if name != "" && !strings.HasPrefix(name, "diversion ") {
				// Strip architecture qualifier if dpkg-query prints pkg:amd64.
				base, _, _ := strings.Cut(name, ":")
				names[base] = true
			}
		}
	}
	return names, nil
}

func parseDPKGDepList(raw string) []string {
	if raw == "" {
		return nil
	}
	var result []string
	for _, entry := range strings.Split(raw, ",") {
		// For OR alternatives (foo | bar), take the first non-empty alternative.
		alt, _, _ := strings.Cut(strings.TrimSpace(entry), "|")
		name, _, _ := strings.Cut(strings.TrimSpace(alt), " ")
		name, _, _ = strings.Cut(name, ":")
		if name != "" {
			result = append(result, name)
		}
	}
	return result
}

func rpmDetector(ctx context.Context, run runner, wantGraph bool) discovery {
	if _, err := exec.LookPath("rpm"); err != nil {
		return detected("rpm", "unavailable", "none", nil, nil)
	}
	const qf = `%{NAME}` + recordSep + `%{EPOCHNUM}` + recordSep + `%{VERSION}-%{RELEASE}` + recordSep +
		`%{ARCH}` + recordSep + `%{SIZE}` + recordSep + `%{INSTALLTIME}` + recordSep + `%{VENDOR}` + recordSep + `%{SUMMARY}\n`
	output, err := run(ctx, "rpm", "-qa", "--qf", qf)
	if err != nil {
		return detected("rpm", "failed", "partial", nil, []string{"rpm query: " + err.Error()})
	}
	packages := parseRPMQuery(output)
	reasons, hasReasons := readDNF5Reasons("/usr/lib/sysimage/libdnf5/packages.toml")
	if hasReasons {
		for _, p := range packages {
			key := p.Name + "." + str(p.Architecture)
			r, ok := reasons[key]
			if !ok {
				r, ok = reasons[p.Name]
			}
			if !ok {
				continue
			}
			switch r {
			case "User", "Group":
				p.Reason = "explicit"
				p.Evidence = append(p.Evidence, "libdnf5 packages.toml: "+r)
			case "Dependency", "Weak Dependency":
				p.Reason = "dependency"
				p.Evidence = append(p.Evidence, "libdnf5 packages.toml: "+r)
			}
		}
	}
	if wantGraph {
		const gqf = `%{NAME}` + recordSep + `[%{REQUIRENAME},]` + recordSep + `[%{PROVIDENAME},]\n`
		if gOut, gErr := run(ctx, "rpm", "-qa", "--qf", gqf); gErr == nil {
			byName := map[string][]*Package{}
			for _, p := range packages {
				byName[p.Name] = append(byName[p.Name], p)
			}
			for _, line := range strings.Split(gOut, "\n") {
				parts := strings.Split(line, recordSep)
				if len(parts) < 3 || parts[0] == "" {
					continue
				}
				var reqs, provs []string
				for _, item := range strings.Split(parts[1], ",") {
					item = strings.TrimSpace(item)
					if item != "" && !strings.HasPrefix(item, "rpmlib(") && !strings.HasPrefix(item, "(") {
						reqs = append(reqs, item)
					}
				}
				for _, item := range strings.Split(parts[2], ",") {
					item = strings.TrimSpace(item)
					if item != "" {
						provs = append(provs, item)
					}
				}
				for _, p := range byName[parts[0]] {
					p.required = reqs
					p.provides = provs
				}
			}
		}
	}
	return detected("rpm", "available", "complete", packages, nil)
}

func readDNF5Reasons(path string) (map[string]string, bool) {
	data, err := readBounded(path, 8<<20)
	if err != nil {
		return nil, false
	}
	reasons := map[string]string{}
	inPackages := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			inPackages = line == "[packages]"
			continue
		}
		if !inPackages {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.Trim(strings.TrimSpace(k), `"`)
		if _, after, found := strings.Cut(v, `reason = "`); found {
			if reason, _, closed := strings.Cut(after, `"`); closed && key != "" {
				reasons[key] = reason
			}
		}
	}
	return reasons, len(reasons) > 0
}

func parseRPMQuery(output string) []*Package {
	type rawEntry struct {
		fields []string
		name   string
		ver    string
		arch   string
	}
	entries := []rawEntry{}
	nameCount := map[string]int{}
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, recordSep)
		if len(fields) < 8 || fields[0] == "" {
			continue
		}
		ver := fields[2]
		if fields[1] != "" && fields[1] != "0" && fields[1] != "(none)" {
			ver = fields[1] + ":" + ver
		}
		arch := fields[3]
		if arch == "(none)" {
			arch = ""
		}
		nameCount[fields[0]]++
		entries = append(entries, rawEntry{fields: fields, name: fields[0], ver: ver, arch: arch})
	}
	packages := make([]*Package, 0, len(entries))
	for _, e := range entries {
		native := e.name
		if nameCount[e.name] > 1 {
			native = e.name + "-" + e.ver
			if e.arch != "" {
				native += "." + e.arch
			}
		}
		p := newPackage("rpm", "system", e.name, native)
		p.Version = optionalString(e.ver)
		p.Architecture = optionalString(e.arch)
		p.Source, p.Origin = ptr("rpm"), ptr("rpm")
		p.Reason = "unknown"
		p.Confidence = "verified"
		if size, err := strconv.ParseInt(strings.TrimSpace(e.fields[4]), 10, 64); err == nil && size >= 0 {
			p.Size, p.SizeBasis = ptr(size), ptr("installed")
		}
		if ts, err := strconv.ParseInt(strings.TrimSpace(e.fields[5]), 10, 64); err == nil && ts > 0 {
			t := time.Unix(ts, 0).UTC()
			p.Installed = &t
		}
		p.Evidence = append(p.Evidence, "rpm database")
		if vendor := strings.TrimSpace(e.fields[6]); vendor != "" && vendor != "(none)" {
			p.Evidence = append(p.Evidence, "vendor: "+vendor)
		}
		if summary := strings.TrimSpace(e.fields[7]); summary != "" && summary != "(none)" {
			p.Description = ptr(summary)
		}
		packages = append(packages, p)
	}
	return packages
}

func rpmOwnerLookup(ctx context.Context, run runner, path string) (map[string]bool, error) {
	if _, err := exec.LookPath("rpm"); err != nil {
		return nil, nil
	}
	output, err := run(ctx, "rpm", "-qf", "--queryformat", "%{NAME}\n", "--", path)
	if err != nil {
		return nil, nil
	}
	names := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names[name] = true
		}
	}
	return names, nil
}

func apkDetector(ctx context.Context) discovery {
	data, err := readBounded("/lib/apk/db/installed", 32<<20)
	if errors.Is(err, os.ErrNotExist) {
		return detected("apk", "unavailable", "none", nil, nil)
	}
	if err != nil {
		return detected("apk", "failed", "partial", nil, []string{"apk database: " + err.Error()})
	}
	world, hasWorld := readAPKWorld("/etc/apk/world")
	packages := parseAPKInstalled(string(data), world, hasWorld, ctx)
	var warnings []string
	coverage := "complete"
	if ctx.Err() != nil {
		warnings = append(warnings, "apk: "+ctx.Err().Error())
		coverage = "partial"
	}
	return detected("apk", "available", coverage, packages, warnings)
}

func readAPKWorld(path string) (map[string]bool, bool) {
	data, err := readBounded(path, 2<<20)
	if err != nil {
		return nil, false
	}
	world := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Strip version constraints such as busybox>=1.36 or pkg<2.
		if idx := strings.IndexAny(line, "=<>~"); idx > 0 {
			line = line[:idx]
		}
		world[line] = true
	}
	return world, true
}

func parseAPKInstalled(text string, world map[string]bool, hasWorld bool, ctx context.Context) []*Package {
	packages := []*Package{}
	for _, block := range strings.Split(text, "\n\n") {
		if ctx.Err() != nil {
			break
		}
		if strings.TrimSpace(block) == "" {
			continue
		}
		var name, ver, arch, desc, origin, depsRaw, provsRaw string
		var size int64
		var hasSize bool
		var ts int64
		for _, line := range strings.Split(block, "\n") {
			if len(line) < 2 || line[1] != ':' {
				continue
			}
			val := line[2:]
			switch line[0] {
			case 'P':
				name = val
			case 'V':
				ver = val
			case 'A':
				arch = val
			case 'I':
				if n, err := strconv.ParseInt(val, 10, 64); err == nil && n >= 0 {
					size = n
					hasSize = true
				}
			case 'T':
				desc = val
			case 'o':
				origin = val
			case 'D':
				depsRaw = val
			case 'p':
				provsRaw = val
			case 't':
				if n, err := strconv.ParseInt(val, 10, 64); err == nil && n > 0 {
					ts = n
				}
			}
		}
		if name == "" {
			continue
		}
		p := newPackage("apk", "system", name, name)
		p.Version = optionalString(ver)
		p.Architecture = optionalString(arch)
		p.Description = optionalString(desc)
		p.Source, p.Origin = ptr("apk"), ptr("apk")
		p.Confidence = "verified"
		if hasSize {
			p.Size, p.SizeBasis = ptr(size), ptr("installed")
		}
		if ts > 0 {
			t := time.Unix(ts, 0).UTC()
			p.Updated = &t
		}
		p.Evidence = append(p.Evidence, "apk installed database")
		for _, token := range strings.Fields(depsRaw) {
			if strings.HasPrefix(token, "!") {
				continue
			}
			reqName, _, _ := requirement(token)
			if reqName != "" {
				p.required = append(p.required, reqName)
			}
		}
		for _, token := range strings.Fields(provsRaw) {
			provName, _, _ := requirement(token)
			if provName != "" {
				p.provides = append(p.provides, provName)
			}
		}
		if origin != "" && origin != name {
			p.Evidence = append(p.Evidence, "origin: "+origin)
		}
		if hasWorld {
			if world[name] {
				p.Reason = "explicit"
				p.Evidence = append(p.Evidence, "listed in /etc/apk/world")
			} else {
				p.Reason = "dependency"
				p.Evidence = append(p.Evidence, "absent from /etc/apk/world")
			}
		}
		packages = append(packages, p)
	}
	return packages
}

func apkOwnerLookup(target string) map[string]bool {
	data, err := readBounded("/lib/apk/db/installed", 32<<20)
	if err != nil {
		return nil
	}
	cleanTarget := strings.TrimPrefix(filepath.Clean(target), "/")
	names := map[string]bool{}
	for _, block := range strings.Split(string(data), "\n\n") {
		var pkg, curDir string
		for _, line := range strings.Split(block, "\n") {
			if len(line) < 2 || line[1] != ':' {
				continue
			}
			val := line[2:]
			switch line[0] {
			case 'P':
				pkg = val
			case 'F':
				curDir = strings.Trim(val, "/")
			case 'R':
				filePath := val
				if curDir != "" {
					filePath = curDir + "/" + val
				}
				if filePath == cleanTarget && pkg != "" {
					names[pkg] = true
				}
			}
		}
	}
	return names
}

func freebsdPkgDetector(ctx context.Context, run runner) discovery {
	if _, err := os.Stat("/var/db/pkg/local.sqlite"); err != nil {
		return detected("pkg", "unavailable", "none", nil, nil)
	}
	if _, err := exec.LookPath("pkg"); err != nil {
		return detected("pkg", "unavailable", "none", nil, nil)
	}
	const qf = `%n` + recordSep + `%v` + recordSep + `%q` + recordSep + `%sb` + recordSep + `%t` + recordSep + `%a` + recordSep + `%R` + recordSep + `%c`
	output, err := run(ctx, "pkg", "query", qf)
	if err != nil {
		return detected("pkg", "failed", "partial", nil, []string{"pkg query: " + err.Error()})
	}
	packages := parseFreeBSDPkgQuery(output)
	return detected("pkg", "available", "complete", packages, nil)
}

func parseFreeBSDPkgQuery(output string) []*Package {
	packages := []*Package{}
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, recordSep)
		if len(fields) < 8 || fields[0] == "" {
			continue
		}
		p := newPackage("pkg", "system", fields[0], fields[0])
		p.Version = optionalString(fields[1])
		p.Architecture = optionalString(fields[2])
		p.Confidence = "verified"
		if size, err := strconv.ParseInt(strings.TrimSpace(fields[3]), 10, 64); err == nil && size >= 0 {
			p.Size, p.SizeBasis = ptr(size), ptr("installed")
		}
		if ts, err := strconv.ParseInt(strings.TrimSpace(fields[4]), 10, 64); err == nil && ts > 0 {
			t := time.Unix(ts, 0).UTC()
			p.Installed = &t
		}
		switch strings.TrimSpace(fields[5]) {
		case "1":
			p.Reason = "dependency"
		case "0":
			p.Reason = "explicit"
		}
		repo := strings.TrimSpace(fields[6])
		if repo == "" || repo == "unknown-repository" {
			repo = "pkg"
		}
		p.Source, p.Origin = ptr(repo), ptr(repo)
		p.Description = optionalString(strings.TrimSpace(fields[7]))
		p.Evidence = append(p.Evidence, "FreeBSD pkg database")
		packages = append(packages, p)
	}
	return packages
}

func freebsdPkgOwnerLookup(ctx context.Context, run runner, path string) (map[string]bool, error) {
	if _, err := os.Stat("/var/db/pkg/local.sqlite"); err != nil {
		return nil, nil
	}
	if _, err := exec.LookPath("pkg"); err != nil {
		return nil, nil
	}
	output, err := run(ctx, "pkg", "which", "-q", "--", path)
	if err != nil {
		return nil, nil
	}
	names := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// pkg which -q prints name-version; strip trailing -version when present.
		if idx := strings.LastIndex(line, "-"); idx > 0 {
			line = line[:idx]
		}
		names[line] = true
	}
	return names, nil
}
