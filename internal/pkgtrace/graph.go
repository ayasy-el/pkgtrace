package pkgtrace

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type Edge struct {
	From         string   `json:"from"`
	To           *string  `json:"to"`
	Requirement  string   `json:"requirement"`
	Constraint   *string  `json:"constraint"`
	Kind         string   `json:"kind"`
	Status       string   `json:"status"`
	Alternatives []string `json:"alternatives"`
	Evidence     string   `json:"evidence"`
	Confidence   string   `json:"confidence"`
}

type graph struct {
	byID              map[string]*Package
	forward, backward map[string][]Edge
	incomplete        bool
}

func requirement(value string) (name, op, version string) {
	if index := strings.IndexAny(value, "<=>"); index >= 0 {
		rest := value[index:]
		version = strings.TrimLeft(rest, "<=>")
		return value[:index], rest[:len(rest)-len(version)], version
	}
	return value, "", ""
}

type versionOrder struct {
	ctx         context.Context
	run         runner
	comparisons map[[2]string]int
	failed      bool
}

func (v *versionOrder) compare(left, right string) int {
	if strings.HasPrefix(left, "-") || strings.HasPrefix(right, "-") {
		v.failed = true
		return 2
	}
	if left == right {
		return 0
	}
	key := [2]string{left, right}
	if c, ok := v.comparisons[key]; ok {
		return c
	}
	output, err := v.run(v.ctx, "vercmp", left, right)
	result, parseErr := strconv.Atoi(strings.TrimSpace(output))
	if err != nil || parseErr != nil || result < -1 || result > 1 {
		v.failed = true
		result = 2
	}
	v.comparisons[key] = result
	if result != 2 {
		v.comparisons[[2]string{right, left}] = -result
	}
	return result
}

func (v *versionOrder) satisfies(installed, op, needed string) bool {
	if op == "" {
		return true
	}
	if installed == "" {
		return false
	}
	result := v.compare(installed, needed)
	if result == 2 {
		return false
	}
	switch op {
	case "=":
		return result == 0
	case ">=":
		return result >= 0
	case "<=":
		return result <= 0
	case ">":
		return result > 0
	case "<":
		return result < 0
	default:
		return false
	}
}

type provider struct{ id, version string }

func supportsGraph(manager string) bool {
	return manager == "pacman" || manager == "dpkg" || manager == "rpm" || manager == "apk"
}

func makeGraph(ctx context.Context, run runner, packages []*Package, optional bool) graph {
	g := graph{map[string]*Package{}, map[string][]Edge{}, map[string][]Edge{}, false}
	providers := map[string][]provider{}
	versions := versionOrder{ctx, run, map[[2]string]int{}, false}
	for _, p := range packages {
		g.byID[p.ID] = p
		if !supportsGraph(p.Manager) {
			continue
		}
		providers[p.Manager+":"+p.Name] = append(providers[p.Manager+":"+p.Name], provider{p.ID, str(p.Version)})
		for _, claim := range p.provides {
			name, _, version := requirement(claim)
			providers[p.Manager+":"+name] = append(providers[p.Manager+":"+name], provider{p.ID, version})
		}
	}
	for _, p := range packages {
		if !supportsGraph(p.Manager) {
			continue
		}
		if ctx.Err() != nil {
			g.incomplete = true
			return g
		}
		groups := []struct {
			kind         string
			requirements []string
		}{{"required", p.required}}
		if optional {
			groups = append(groups, struct {
				kind         string
				requirements []string
			}{"optional", p.optional})
		}
		seenTargets := map[string]bool{}
		for _, group := range groups {
			for _, raw := range group.requirements {
				if group.kind == "optional" && p.Manager == "pacman" {
					raw, _, _ = strings.Cut(raw, ": ")
				}
				name, op, version := requirement(raw)
				if name == "" {
					continue
				}
				edge := Edge{p.ID, nil, name, optionalString(op + version), group.kind, "unresolved", []string{}, p.Manager + " local database", "unknown"}
				for _, candidate := range providers[p.Manager+":"+name] {
					if p.Manager != "pacman" || versions.satisfies(candidate.version, op, version) {
						edge.Alternatives = append(edge.Alternatives, candidate.id)
					}
				}
				edge.Alternatives = unique(edge.Alternatives)
				switch len(edge.Alternatives) {
				case 1:
					target := edge.Alternatives[0]
					if p.Manager == "rpm" && (target == p.ID || seenTargets[target]) {
						continue
					}
					seenTargets[target] = true
					edge.To, edge.Status, edge.Confidence = ptr(target), "installed", "verified"
					edge.Alternatives = []string{}
					g.backward[*edge.To] = append(g.backward[*edge.To], edge)
				case 0:
					if group.kind == "required" {
						g.incomplete = true
					}
				default:
					edge.Status = "ambiguous"
					g.incomplete = true
				}
				g.forward[p.ID] = append(g.forward[p.ID], edge)
			}
		}
	}
	for _, edges := range g.forward {
		sort.SliceStable(edges, func(i, j int) bool {
			a, b := edges[i], edges[j]
			if str(a.To) != str(b.To) {
				return str(a.To) < str(b.To)
			}
			return a.Requirement < b.Requirement
		})
	}
	g.incomplete = g.incomplete || versions.failed
	return g
}

func (g graph) unresolvedFrom(ctx context.Context, root string) bool {
	queue := []string{root}
	seen := map[string]bool{root: true}
	for i := 0; i < len(queue); i++ {
		if ctx.Err() != nil {
			return true
		}
		for _, edge := range g.forward[queue[i]] {
			if edge.Status == "ambiguous" || edge.Status == "unresolved" && edge.Kind == "required" {
				return true
			}
			if id := str(edge.To); id != "" && !seen[id] {
				seen[id] = true
				queue = append(queue, id)
			}
		}
	}
	return false
}

func (g graph) edges(id string, reverse bool) []Edge {
	if reverse {
		return g.backward[id]
	}
	return g.forward[id]
}

func edgeTarget(e Edge, reverse bool) string {
	if reverse {
		return e.From
	}
	return str(e.To)
}

type graphResult struct {
	Nodes     []*Package `json:"nodes"`
	Edges     []Edge     `json:"edges"`
	Paths     [][]string `json:"paths"`
	Status    string     `json:"status"`
	Truncated bool       `json:"truncated"`
	Root      string     `json:"root"`
	Target    *string    `json:"target"`
}

func newGraphResult(root string) graphResult {
	return graphResult{Nodes: []*Package{}, Edges: []Edge{}, Paths: [][]string{}, Status: "known", Root: root}
}

func shortest(ctx context.Context, g graph, from, to string, depth int) ([][]string, bool) {
	type queued struct {
		id    string
		depth int
	}
	queue := []queued{{from, 0}}
	previous := map[string]string{from: ""}
	truncated := false
	for i := 0; i < len(queue); i++ {
		if ctx.Err() != nil {
			return nil, true
		}
		current := queue[i]
		if current.id == to {
			path := []string{}
			for id := to; id != ""; id = previous[id] {
				path = append(path, id)
			}
			reversePath(path)
			return [][]string{path}, false
		}
		for _, edge := range g.forward[current.id] {
			next := str(edge.To)
			if _, seen := previous[next]; next == "" || seen {
				continue
			}
			if current.depth >= depth {
				truncated = true
				continue
			}
			previous[next] = current.id
			queue = append(queue, queued{next, current.depth + 1})
		}
	}
	return nil, truncated
}

func reversePath(path []string) {
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
}

func paths(ctx context.Context, g graph, root string, goal func(string) bool, reverse bool, depth, limit int) ([][]string, bool) {
	result := [][]string{}
	current := []string{root}
	seen := map[string]bool{root: true}
	truncated := false
	steps := 0
	var walk func(string)
	walk = func(id string) {
		steps++
		if steps > 100000 || ctx.Err() != nil {
			truncated = true
			return
		}
		if goal(id) {
			if len(result) == limit {
				truncated = true
				return
			}
			path := append([]string{}, current...)
			if reverse {
				reversePath(path)
			}
			result = append(result, path)
			if !reverse {
				return
			}
		}
		for _, edge := range g.edges(id, reverse) {
			next := edgeTarget(edge, reverse)
			if next == "" || seen[next] {
				continue
			}
			if len(current) > depth {
				truncated = true
				continue
			}
			seen[next] = true
			current = append(current, next)
			walk(next)
			current = current[:len(current)-1]
			delete(seen, next)
			if steps > 100000 || ctx.Err() != nil || len(result) == limit && truncated {
				return
			}
		}
	}
	walk(root)
	return result, truncated
}

func collectDeps(ctx context.Context, g graph, root string, o options) graphResult {
	result := newGraphResult(root)
	nodes := map[string]bool{}
	add := func(id string) {
		if !nodes[id] && g.byID[id] != nil {
			nodes[id] = true
			result.Nodes = append(result.Nodes, g.byID[id])
		}
	}
	add(root)
	depth := 1
	if o.tree {
		depth = o.depth
	}
	type step struct {
		id    string
		depth int
	}
	queue := []step{{root, 0}}
	visited := map[string]bool{root: true}
	for i := 0; i < len(queue); i++ {
		current := queue[i]
		if ctx.Err() != nil {
			result.Truncated = true
			break
		}
		if current.depth >= depth {
			if o.tree {
				for _, edge := range g.edges(current.id, o.reverse) {
					if next := edgeTarget(edge, o.reverse); next == "" || !visited[next] {
						result.Truncated = true
					}
				}
			}
			continue
		}
		for _, edge := range g.edges(current.id, o.reverse) {
			result.Edges = append(result.Edges, edge)
			for _, alternative := range edge.Alternatives {
				add(alternative)
			}
			next := edgeTarget(edge, o.reverse)
			add(next)
			if next != "" && !visited[next] {
				visited[next] = true
				queue = append(queue, step{next, current.depth + 1})
			}
		}
	}
	return result
}

func graphPaths(ctx context.Context, g graph, root string, to *Package, o options) graphResult {
	result := newGraphResult(root)
	if to != nil {
		result.Target = ptr(to.ID)
		if o.allPaths {
			result.Paths, result.Truncated = paths(ctx, g, root, func(id string) bool { return id == to.ID }, false, o.depth, o.limit)
		} else {
			result.Paths, result.Truncated = shortest(ctx, g, root, to.ID, o.depth)
		}
	} else if g.byID[root].Reason == "explicit" {
		result.Status = "explicit"
	} else {
		result.Paths, result.Truncated = paths(ctx, g, root, func(id string) bool {
			return g.byID[id].Reason == "explicit"
		}, true, o.depth, o.limit)
	}
	seen, edges := map[string]bool{}, map[string]bool{}
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			result.Nodes = append(result.Nodes, g.byID[id])
		}
	}
	add(root)
	if to != nil {
		add(to.ID)
	}
	for _, path := range result.Paths {
		for i, id := range path {
			add(id)
			if i+1 == len(path) {
				continue
			}
			for _, edge := range g.forward[id] {
				if str(edge.To) != path[i+1] {
					continue
				}
				key := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s", id, *edge.To, edge.Kind, edge.Requirement, str(edge.Constraint))
				if !edges[key] {
					edges[key] = true
					result.Edges = append(result.Edges, edge)
				}
			}
		}
	}
	if result.Paths == nil {
		result.Paths = [][]string{}
	}
	if len(result.Paths) == 0 && result.Status == "known" {
		result.Status = "absent"
	}
	return result
}
