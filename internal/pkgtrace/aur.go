package pkgtrace

import (
	"context"
	"net/url"
	"path/filepath"
	"strings"
)

// aurEvidence only considers the default cache layout. A matching checkout
// corroborates provenance without establishing how the package was installed.
func aurEvidence(ctx context.Context, packages []*Package, cache string) {
	if !filepath.IsAbs(cache) {
		return
	}
	for _, p := range packages {
		if ctx.Err() != nil {
			return
		}
		if str(p.Source) != "foreign" {
			continue
		}
		base := p.packageBase
		if base == "" {
			base = p.Name
		}
		if base == "." || base == ".." || filepath.Base(base) != base {
			continue
		}
		var fallback string
		for _, helper := range []string{"paru", "yay"} {
			root := filepath.Join(cache, helper)
			if helper == "paru" {
				root = filepath.Join(root, "clone")
			}
			checkout := filepath.Join(root, base)
			config, err := readBounded(filepath.Join(checkout, ".git", "config"), 64<<10)
			if err != nil || !aurOrigin(string(config), base) {
				continue
			}
			info, err := readBounded(filepath.Join(checkout, ".SRCINFO"), 256<<10)
			if err != nil {
				continue
			}
			cached := srcinfoVersion(string(info), base, p.Name)
			if cached == "" {
				continue
			}
			if cached != str(p.Version) {
				if fallback == "" {
					fallback = "name matches local " + helper + " AUR checkout at version " + cached
				}
				continue
			}
			p.Source, p.Origin, p.Confidence = ptr("AUR"), ptr("AUR"), "inferred"
			p.Evidence = append(p.Evidence, "matching AUR remote and .SRCINFO in local "+helper+" checkout")
			break
		}
		if fallback != "" && str(p.Source) == "foreign" {
			p.Source, p.Origin, p.Confidence = ptr("AUR"), ptr("AUR"), "unknown"
			p.Evidence = append(p.Evidence, fallback)
		}
	}
}

func aurOrigin(config, base string) bool {
	origin := false
	var remote string
	for _, line := range strings.Split(config, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			origin = line == `[remote "origin"]`
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if origin && ok && strings.EqualFold(strings.TrimSpace(key), "url") {
			if remote != "" {
				return false
			}
			remote = strings.Trim(strings.TrimSpace(value), `"`)
		}
	}
	if path, ok := strings.CutPrefix(remote, "aur@aur.archlinux.org:"); ok {
		return strings.TrimSuffix(path, ".git") == base
	}
	u, err := url.Parse(remote)
	if err != nil || u.Host != "aur.archlinux.org" || u.RawQuery != "" || u.Fragment != "" || strings.TrimSuffix(u.Path, ".git") != "/"+base {
		return false
	}
	return u.Scheme == "https" && u.User == nil || u.Scheme == "ssh" && u.User != nil && u.User.String() == "aur"
}

func srcinfoVersion(info, base, name string) string {
	fields := map[string]string{}
	match := false
	inBase := true
	for _, line := range strings.Split(info, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "pkgname":
			inBase = false
			match = match || value == name
		case "pkgbase", "epoch", "pkgver", "pkgrel":
			if inBase {
				if _, exists := fields[key]; exists {
					return ""
				}
				fields[key] = value
			}
		}
	}
	if !match || fields["pkgbase"] != base || fields["pkgver"] == "" || fields["pkgrel"] == "" {
		return ""
	}
	version := fields["pkgver"] + "-" + fields["pkgrel"]
	if epoch := fields["epoch"]; epoch != "" && epoch != "0" {
		version = epoch + ":" + version
	}
	return version
}
