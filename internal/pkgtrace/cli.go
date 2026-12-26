package pkgtrace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
)

var version = "0.5.0-dev"

func buildVersion() string {
	if info, ok := debug.ReadBuildInfo(); version == "0.5.0-dev" && ok && strings.HasPrefix(info.Main.Version, "v") {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return version
}

const help = `pkgtrace — inspect installed Linux software

Usage:
  pkgtrace [flags] TARGET
  pkgtrace inspect TARGET [--scope user|system] [--verbose]
  pkgtrace list [filters] [-o COLUMNS] [--duplicates|--unmanaged|--orphans]
  pkgtrace search QUERY [filters] [--exact]
  pkgtrace sources
  pkgtrace deps TARGET [-r] [--optional] [--tree [--depth N]]
  pkgtrace why TARGET [--depth N] [--limit N]
  pkgtrace trace FROM TO [--all-paths] [--depth N] [--limit N]
  pkgtrace -i
  pkgtrace version
  pkgtrace help [COMMAND]

Shorthands: i inspect, ls list, s search, src sources, d deps,
            w why, t trace, o orphans, v version (-V/--version).
Global flags: --json, --plain, --strict, -v/--verbose, --timeout, --no-color
Inventory: --manager, --source, --scope, --explicit, --since,
           --min-size, --max-size, --sort, --descending, --limit,
           --output, --list-columns, --csv, --no-header, --bytes
AUR / full: -f/--full runs all local detectors, unmanaged discovery, and opt-in
             online checks (AUR catalog with version comparison).
             --aur-online checks foreign package names against the public AUR catalog.
             --aur-match version requires the installed version for catalog matches.
Portable discovery: repeat --root DIRECTORY
Interactive: use -i on list or search with fzf installed.
`

func warn(e *envelope, message string) {
	e.Partial = true
	e.Warnings = append(e.Warnings, message)
}

func emptyPacman(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1 && !strings.Contains(err.Error(), "(")
}

func Run(parent context.Context, args []string, in io.Reader, out, diagnostics io.Writer) int {
	o, err := parseOptions(args)
	if err != nil {
		fmt.Fprintln(diagnostics, "pkgtrace:", safeText(err.Error()))
		return 2
	}
	o.color = terminalColor(out, o)
	if o.help || o.command == "help" {
		topic := o.command
		if topic == "help" && len(o.targets) > 0 {
			topic = o.targets[0]
		}
		if topic == "help" && len(o.targets) == 0 && !o.help {
			topic = ""
		}
		if topic == "inspect" && len(o.targets) == 0 && !o.explicitCommand {
			topic = ""
		}
		page, err := helpFor(topic)
		if err != nil {
			fmt.Fprintln(diagnostics, "pkgtrace:", safeText(err.Error()))
			return 2
		}
		return writeStatus(diagnostics, writeString(out, page), 0)
	}
	if o.command == "version" {
		build := buildVersion() + " " + runtime.GOOS + "/" + runtime.GOARCH
		if o.json {
			return writeStatus(diagnostics, json.NewEncoder(out).Encode(envelope{
				"1.0", []map[string]string{{"version": buildVersion(), "os": runtime.GOOS, "arch": runtime.GOARCH}},
				[]string{}, map[string]Coverage{}, false,
			}), 0)
		}
		return writeStatus(diagnostics, writeString(out, "pkgtrace "+build+"\n"), 0)
	}
	if o.listColumns {
		return writeStatus(diagnostics, writeString(out, strings.ToUpper(strings.Join(inventoryColumns, "\n"))+"\n"), 0)
	}
	ctx, cancel := context.WithTimeout(parent, o.timeout)
	defer cancel()
	run := runner(runCommand)
	discoveryOptions := o
	var names map[string]bool
	var ownershipWarnings []string
	var cached map[string][]PathEvidence
	if o.command == "inspect" {
		target := o.targets[0]
		if !pathTarget(target) {
			manager, id, qualified := strings.Cut(target, ":")
			if qualified {
				discoveryOptions.managers = []string{manager}
				if manager == "pacman" {
					names = map[string]bool{strings.TrimPrefix(id, "system:"): true}
				}
			} else if len(pathCandidates(target)) == 0 {
				names = map[string]bool{target: true}
			}
		} else {
			discoveryOptions.managers = []string{"pacman", "dpkg", "rpm", "apk", "pkg", "snap", "nix", "brew", "uv", "pipx", "go", "cargo", "npm", "pnpm", "yarn", "bun", "mise"}
			if _, err := exec.LookPath("pacman"); err == nil {
				for _, path := range pathCandidates(target) {
					matches, warnings := ownerPaths(ctx, run, path.path)
					cached = matches
					ownershipWarnings = append(ownershipWarnings, warnings...)
					names = map[string]bool{"/": true}
					for name, evidence := range matches {
						names[name] = true
						for _, item := range evidence {
							if item.Path == path.path && item.Basis != "resolved symlink target" && !containsFold(o.scopes, "user") {
								discoveryOptions.managers = []string{"pacman"}
							}
						}
					}
				}
			}
		}
	}
	if o.command == "deps" || o.command == "why" || o.command == "trace" {
		managers := []string{}
		for _, target := range o.targets {
			manager, _, qualified := strings.Cut(target, ":")
			if pathTarget(target) || !qualified {
				managers = nil
				break
			}
			managers = append(managers, manager)
		}
		discoveryOptions.managers = unique(managers)
	}
	e := discover(ctx, run, discoveryOptions, names)
	for _, w := range ownershipWarnings {
		warn(&e, w)
	}
	code := 0
	var render func() error
	switch o.command {
	case "sources":
		ids := make([]string, 0, len(e.Coverage))
		for id := range e.Coverage {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		coverage := []Coverage{}
		rows := [][]string{}
		for _, id := range ids {
			c := e.Coverage[id]
			coverage = append(coverage, c)
			count := ""
			if c.Packages != nil {
				count = strconv.FormatInt(*c.Packages, 10)
			}
			rows = append(rows, []string{id, c.Status, count, c.Coverage})
		}
		e.Results = coverage
		render = func() error { return table(out, []string{"detector", "status", "packages", "coverage"}, rows, o) }
	case "list", "search":
		if o.aurOnline {
			aurOnline(ctx, run, &e, e.Results.([]*Package), o.aurMatchName)
		}
		inventory(ctx, run, &e, o)
		rows := e.Results.([]*Package)
		if o.interactive {
			selection, err := selectPackage(parent, rows, o, in, diagnostics)
			if err != nil {
				return writeStatus(diagnostics, err, 1)
			}
			if selection != nil {
				if selection.Path == nil || selection.Active == nil {
					enrichPaths(ctx, run, &e, []*Package{selection})
				}
				render = func() error { return inspectOutput(out, []*Package{selection}, o) }
			}
		} else {
			render = func() error { return printInventory(out, rows, o) }
		}
	case "inspect":
		found := resolve(ctx, run, &e, o.targets[0], o, true, cached)
		e.Results = found
		if o.aurOnline {
			aurOnline(ctx, run, &e, found, o.aurMatchName)
		}
		if len(found) == 0 {
			code = missingTarget(&e, o.targets[0])
		}
		render = func() error { return inspectOutput(out, found, o) }
	case "deps", "why", "trace":
		packages := e.Results.([]*Package)
		// Resolution needs the original package inventory for both targets.
		targets := []*Package{}
		for _, arg := range o.targets {
			found := resolve(ctx, run, &e, arg, o, false, nil)
			if len(found) == 0 {
				code = missingTarget(&e, arg)
				break
			}
			if len(found) > 1 {
				ids := []string{}
				for _, p := range found {
					ids = append(ids, p.ID)
				}
				sort.Strings(ids)
				e.Warnings = append(e.Warnings, "ambiguous target "+arg+": "+strings.Join(ids, ", "))
				code = 4
				break
			}
			targets = append(targets, found[0])
		}
		e.Results = []graphResult{}
		if code == 0 {
			root := targets[0]
			supported := supportsGraph(root.Manager) && (len(targets) < 2 || targets[1].Manager == root.Manager)
			g := makeGraph(ctx, run, packages, o.optional)
			result := newGraphResult(root.ID)
			if !supported {
				result.Status, result.Nodes = "unknown", targets
				if len(targets) > 1 {
					result.Target = ptr(targets[1].ID)
				}
				warn(&e, "dependency coverage is available only for matching pacman, dpkg, rpm, or apk packages")
			} else {
				mgrPartial := e.Coverage[root.Manager].Coverage != "complete"
				graphIncomplete := g.incomplete
				if o.command == "trace" {
					graphIncomplete = g.unresolvedFrom(ctx, root.ID)
				}
				if graphIncomplete && (o.command != "deps" || o.reverse) {
					warn(&e, "dependency graph has unresolved or ambiguous relationships")
				}
				switch o.command {
				case "deps":
					result = collectDeps(ctx, g, root.ID, o)
					for _, edge := range result.Edges {
						if edge.Status == "ambiguous" || edge.Status == "unresolved" && edge.Kind == "required" {
							warn(&e, "dependency relationships are unresolved or ambiguous")
							break
						}
					}
				case "trace", "why":
					var to *Package
					if len(targets) > 1 {
						to = targets[1]
					}
					result = graphPaths(ctx, g, root.ID, to, o)
					if o.command == "why" && root.Manager == "pacman" && root.Reason == "dependency" && result.Status == "absent" {
						orphans, err := pacmanNames(ctx, run, "-Qdtq")
						if err == nil && orphans[root.Name] {
							result.Status = "orphan candidate"
						}
					}
					if result.Status == "absent" {
						switch {
						case result.Truncated:
							result.Status = "truncated"
						case mgrPartial || graphIncomplete:
							result.Status = "unknown"
						case o.command == "trace":
							code = 3
						}
					}
				}
			}
			if result.Truncated {
				warn(&e, "dependency traversal reached its bounds")
			}
			if result.Status == "unknown" || result.Status == "truncated" {
				code = 1
			}
			e.Results = []graphResult{result}
			render = func() error { return graphOutput(out, result, o) }
		}
	}
	if parent.Err() != nil {
		return 130
	}
	if ctx.Err() != nil {
		warn(&e, "command timed out")
		code = 1
	}
	e.Warnings = unique(e.Warnings)
	for _, w := range e.Warnings {
		fmt.Fprintln(diagnostics, "pkgtrace:", safeText(w))
	}
	if o.strict && e.Partial && code != 4 {
		code = 5
	}
	if o.json {
		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)
		return writeStatus(diagnostics, encoder.Encode(e), code)
	}
	if render != nil {
		return writeStatus(diagnostics, render(), code)
	}
	return code
}

func missingTarget(e *envelope, target string) int {
	if e.Partial {
		warn(e, "target could not be confirmed with incomplete coverage: "+target)
		return 1
	}
	e.Warnings = append(e.Warnings, "target not found: "+target)
	return 3
}

func writeString(out io.Writer, value string) error {
	_, err := io.WriteString(out, value)
	return err
}

func writeStatus(diagnostics io.Writer, err error, code int) int {
	if err == nil || errors.Is(err, syscall.EPIPE) {
		return code
	}
	fmt.Fprintln(diagnostics, "pkgtrace:", safeText(err.Error()))
	return 1
}

func fzfInput(rows []*Package, o options, color bool) (string, string) {
	columns := o.columns
	if len(columns) == 0 {
		columns = []string{"name", "version", "manager", "source", "reason", "scope"}
	}
	caps := map[string]int{
		"name": 32, "version": 18, "manager": 7, "source": 14, "origin": 14,
		"reason": 10, "size": 9, "updated": 10, "installed": 10, "scope": 6,
		"description": 40, "path": 36, "id": 36,
	}
	widths := make([]int, len(columns))
	for i, col := range columns {
		widths[i] = utf8.RuneCountInString(col)
	}
	cells := make([][]string, len(rows))
	for ri, p := range rows {
		row := make([]string, len(columns))
		for i, col := range columns {
			value := columnValue(p, col, o.bytes)
			if value == "" {
				value = "—"
			}
			value = safeText(value)
			row[i] = value
			w := utf8.RuneCountInString(value)
			if capW, ok := caps[col]; ok && w > capW {
				w = capW
			}
			if w > widths[i] {
				widths[i] = w
			}
		}
		cells[ri] = row
	}
	var header strings.Builder
	for i, col := range columns {
		label := strings.ToUpper(col)
		padding := widths[i] - utf8.RuneCountInString(label)
		if padding < 0 {
			padding = 0
		}
		header.WriteString(colored(color, "1;36", label))
		if i+1 < len(columns) {
			header.WriteString(strings.Repeat(" ", padding+2))
		}
	}
	var data strings.Builder
	for ri, row := range cells {
		fmt.Fprintf(&data, "%d\t", ri)
		for i, value := range row {
			padding := widths[i] - utf8.RuneCountInString(value)
			if padding < 0 {
				padding = 0
			}
			if wants([]string{"size", "dependencies", "required_by"}, columns[i]) {
				data.WriteString(strings.Repeat(" ", padding))
				padding = 0
			}
			data.WriteString(fieldColor(color, columns[i], value))
			if i+1 < len(columns) {
				data.WriteString(strings.Repeat(" ", padding+2))
			}
		}
		data.WriteByte('\n')
	}
	return header.String(), data.String()
}

func selectPackage(ctx context.Context, rows []*Package, o options, in io.Reader, diagnostics io.Writer) (*Package, error) {
	terminal, ok := in.(*os.File)
	if !ok {
		return nil, fmt.Errorf("interactive mode requires a terminal")
	}
	info, err := terminal.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return nil, fmt.Errorf("interactive mode requires a terminal")
	}
	if len(rows) == 0 {
		return nil, nil
	}
	path, err := exec.LookPath("fzf")
	if err != nil {
		return nil, fmt.Errorf("interactive mode requires fzf")
	}
	useColor := terminalColor(diagnostics, o)
	header, data := fzfInput(rows, o, useColor)
	args := []string{
		"--no-multi",
		"--layout=reverse",
		"--delimiter=\t",
		"--with-nth=2..",
		"--prompt=pkgtrace> ",
		"--header=" + header,
	}
	if useColor {
		args = append(args, "--ansi")
	}
	if o.command == "search" && len(o.targets) > 0 && !o.exact {
		args = append(args, "--query="+o.targets[0])
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = append(cmd.Environ(), "FZF_DEFAULT_OPTS=", "FZF_DEFAULT_OPTS_FILE=")
	cmd.Stdin, cmd.Stderr = strings.NewReader(data), diagnostics
	stdout := &boundedOutput{limit: 64 << 10}
	cmd.Stdout = stdout
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && (exit.ExitCode() == 1 || exit.ExitCode() == 130) {
			return nil, nil
		}
		return nil, err
	}
	index, _, ok := strings.Cut(strings.TrimSuffix(stdout.String(), "\n"), "\t")
	i, err := strconv.Atoi(index)
	if !ok || err != nil || i < 0 || i >= len(rows) {
		return nil, fmt.Errorf("invalid fzf selection")
	}
	return rows[i], nil
}
