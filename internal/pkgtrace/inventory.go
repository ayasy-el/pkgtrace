package pkgtrace

import (
	"cmp"
	"context"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func columnValue(p *Package, key string, raw bool) string {
	switch key {
	case "id":
		return p.ID
	case "name":
		return p.Name
	case "version":
		return str(p.Version)
	case "manager":
		return p.Manager
	case "source":
		return str(p.Source)
	case "origin":
		return str(p.Origin)
	case "reason":
		return p.Reason
	case "size":
		if p.Size != nil {
			if raw {
				return strconv.FormatInt(*p.Size, 10)
			}
			return humanSize(*p.Size)
		}
	case "size_basis":
		return str(p.SizeBasis)
	case "installed":
		return day(p.Installed)
	case "updated":
		return day(p.Updated)
	case "path":
		return str(p.Path)
	case "description":
		return str(p.Description)
	case "scope":
		return p.Scope
	case "active":
		if p.Active != nil {
			if *p.Active {
				return "yes"
			}
			return "no"
		}
	case "dependencies":
		if p.Dependencies != nil {
			return strconv.FormatInt(*p.Dependencies, 10)
		}
	case "required_by":
		if p.RequiredBy != nil {
			return strconv.FormatInt(*p.RequiredBy, 10)
		}
	case "confidence":
		return p.Confidence
	}
	return ""
}

func day(date *time.Time) string {
	if date == nil {
		return ""
	}
	return date.Local().Format("2006-01-02")
}

func matchesPackage(p *Package, o options) bool {
	if len(o.managers) > 0 && !containsFold(o.managers, p.Manager) ||
		len(o.sources) > 0 && !containsFold(o.sources, str(p.Source)) ||
		len(o.scopes) > 0 && !containsFold(o.scopes, p.Scope) ||
		o.explicit && p.Reason != "explicit" {
		return false
	}
	if !o.since.IsZero() && (p.Updated == nil || p.Updated.Before(o.since)) {
		return false
	}
	if o.minSize != nil && (p.Size == nil || *p.Size < *o.minSize) {
		return false
	}
	if o.maxSize != nil && (p.Size == nil || *p.Size > *o.maxSize) {
		return false
	}
	return true
}

func score(query, value string, exact bool) int {
	value = strings.ToLower(value)
	if value == query {
		return 1000
	}
	if exact || value == "" {
		return 0
	}
	if strings.HasPrefix(value, query) {
		return 850 - min(len(value)-len(query), 100)
	}
	if strings.Contains(value, query) {
		return 700 - min(len(value)-len(query), 100)
	}
	a, b := []rune(query), []rune(value)
	if len(a) > 128 || len(b) > 256 {
		return 0
	}
	var j int
	for _, r := range b {
		if j < len(a) && r == a[j] {
			j++
		}
	}
	if j == len(a) && len(a) >= 2 {
		return 510 - min(len(b)-len(a), 100)
	}
	if len(a) < 3 || len(a)-len(b) > 3 || len(b)-len(a) > 3 {
		return 0
	}
	// Restricted Damerau-Levenshtein includes common adjacent transpositions.
	rows := [3][257]int{}
	for j := range b {
		rows[0][j+1] = j + 1
	}
	for i, r := range a {
		current, previous := rows[(i+1)%3][:], rows[i%3][:]
		current[0] = i + 1
		for j, s := range b {
			cost := 0
			if r != s {
				cost = 1
			}
			current[j+1] = min(current[j]+1, previous[j+1]+1, previous[j]+cost)
			if i > 0 && j > 0 && r == b[j-1] && a[i-1] == s {
				current[j+1] = min(current[j+1], rows[(i-1)%3][j-1]+1)
			}
		}
	}
	distance := rows[len(a)%3][len(b)]
	if distance <= min(3, max(1, len(a)/3)) {
		return 600 - distance*40
	}
	return 0
}

func wants(columns []string, values ...string) bool {
	for _, value := range values {
		if containsFold(columns, value) {
			return true
		}
	}
	return false
}

func enrichCounts(ctx context.Context, run runner, packages []*Package) bool {
	graph := makeGraph(ctx, run, packages, false)
	for _, p := range packages {
		if supportsGraph(p.Manager) {
			p.Dependencies = ptr(int64(len(graph.forward[p.ID])))
			if !graph.incomplete {
				p.RequiredBy = ptr(int64(len(graph.backward[p.ID])))
			}
		}
	}
	return graph.incomplete
}

func duplicateIDs(packages []*Package) map[string]bool {
	groups := map[string]map[string]bool{}
	for _, p := range packages {
		keys := []string{"name:" + strings.ToLower(p.Name)}
		if p.Path != nil {
			keys = append(keys, "exe:"+filepath.Base(*p.Path))
		}
		for _, key := range keys {
			if groups[key] == nil {
				groups[key] = map[string]bool{}
			}
			groups[key][p.ID] = true
		}
	}
	dup := map[string]bool{}
	for _, group := range groups {
		if len(group) > 1 {
			for id := range group {
				dup[id] = true
			}
		}
	}
	return dup
}

func comparePackages(a, b *Package, key string, versions *versionOrder) int {
	switch key {
	case "size":
		return cmp.Compare(*a.Size, *b.Size)
	case "installed":
		return a.Installed.Compare(*b.Installed)
	case "updated":
		return a.Updated.Compare(*b.Updated)
	case "dependencies":
		return cmp.Compare(*a.Dependencies, *b.Dependencies)
	case "required_by":
		return cmp.Compare(*a.RequiredBy, *b.RequiredBy)
	case "version":
		if a.Manager == "pacman" && b.Manager == "pacman" {
			if relation := versions.compare(*a.Version, *b.Version); relation != 2 {
				return relation
			}
		}
	}
	return strings.Compare(strings.ToLower(columnValue(a, key, true)), strings.ToLower(columnValue(b, key, true)))
}

func inventory(ctx context.Context, run runner, e *envelope, o options) {
	packages := e.Results.([]*Package)
	columns := o.columns
	if len(columns) == 0 {
		columns = defaultColumns
	}
	if wants(columns, "dependencies", "required_by") || wants(o.sortBy, "dependencies", "required_by") {
		if enrichCounts(ctx, run, packages) {
			warn(e, "dependency counts have incomplete coverage")
		}
	}

	orphanNames := map[string]bool{}
	if o.orphans && e.Coverage["pacman"].Status == "available" {
		var err error
		orphanNames, err = pacmanNames(ctx, run, "-Qdtq")
		if err != nil && !emptyPacman(err) {
			warn(e, "pacman orphan query: "+err.Error())
		}
	}
	duplicates := map[string]bool{}
	if o.duplicates {
		enrichPaths(ctx, run, e, packages)
		duplicates = duplicateIDs(packages)
	}
	query := ""
	if len(o.targets) > 0 && !(o.command == "search" && o.interactive && !o.exact) {
		query = strings.ToLower(strings.TrimSpace(o.targets[0]))
	}
	relevance := map[string]int{}
	rows := []*Package{}
	for _, p := range packages {
		if ctx.Err() != nil {
			break
		}
		if !matchesPackage(p, o) || o.orphans && !orphanNames[p.Name] || o.duplicates && !duplicates[p.ID] {
			continue
		}
		if query != "" {
			rank := max(score(query, p.Name, o.exact), score(query, p.native, o.exact), score(query, p.ID, o.exact))
			if !o.exact && p.Manager == "flatpak" {
				rank = max(rank, score(query, p.displayName, false)-10)
			}
			if rank <= 0 {
				continue
			}
			relevance[p.ID] = rank
		}
		rows = append(rows, p)
	}
	fields := o.sortBy
	if len(fields) == 0 {
		fields = []string{"name"}
		if o.command == "search" && query != "" {
			fields = []string{"relevance"}
		}
	}
	versions := versionOrder{ctx, run, map[[2]string]int{}, false}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		for _, key := range fields {
			n := 0
			if key == "relevance" {
				n = cmp.Compare(relevance[b.ID], relevance[a.ID])
			} else {
				av, bv := columnValue(a, key, true), columnValue(b, key, true)
				if av == "" || bv == "" {
					if av != bv {
						return av != ""
					}
					continue
				}
				n = comparePackages(a, b, key, &versions)
			}
			if n != 0 {
				if o.descending {
					return n > 0
				}
				return n < 0
			}
		}
		return a.ID < b.ID
	})
	if versions.failed {
		warn(e, "pacman version comparison unavailable")
	}
	if o.limit > 0 && len(rows) > o.limit {
		rows = rows[:o.limit]
	}
	if !o.duplicates && wants(columns, "path", "active") {
		enrichPaths(ctx, run, e, rows)
	}
	e.Results = rows
}

func printInventory(out io.Writer, rows []*Package, o options) error {
	columns := o.columns
	if len(columns) == 0 {
		columns = defaultColumns
	}
	body := make([][]string, 0, len(rows))
	for _, p := range rows {
		row := make([]string, len(columns))
		for i, key := range columns {
			row[i] = columnValue(p, key, o.bytes)
			if o.duplicates && key == "name" {
				row[i] += " (candidate)"
			}
		}
		body = append(body, row)
	}
	return table(out, columns, body, o)
}
