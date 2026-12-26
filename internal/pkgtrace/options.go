package pkgtrace

import (
	"flag"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type options struct {
	command                                                                                                                               string
	targets                                                                                                                               []string
	json, plain, csv, noHeader, bytes, verbose, strict, help, version, noColor, color                                                     bool
	explicitCommand, aurOnline, aurMatchName, full, explicit, exact, descending, listColumns, interactive, duplicates, unmanaged, orphans bool
	reverse, tree, optional, showSource, allPaths                                                                                         bool
	sources, managers, scopes, roots                                                                                                      []string
	columns, sortBy                                                                                                                       []string
	timeout                                                                                                                               time.Duration
	depth, limit                                                                                                                          int
	since                                                                                                                                 time.Time
	minSize, maxSize                                                                                                                      *int64
}

var inventoryColumns = strings.Fields("name version manager source origin reason size size_basis installed updated path description scope active dependencies required_by confidence id")
var defaultColumns = strings.Fields("updated name source reason size")
var dependencyColumns = strings.Fields("name source relation status constraint id")
var defaultDependencyColumns = strings.Fields("name source relation status")
var sortFields = strings.Fields("name version source manager reason size installed updated scope dependencies required_by")

var aliases = map[string]string{
	"h": "help", "o": "output", "s": "source", "m": "manager", "e": "explicit",
	"i": "interactive", "r": "reverse", "v": "verbose", "V": "version", "f": "full",
}

var commandAliases = map[string]string{
	"i": "inspect", "ls": "list", "s": "search", "src": "sources",
	"d": "deps", "w": "why", "t": "trace", "o": "orphans", "v": "version",
}

func parseOptions(args []string) (options, error) {
	o := options{aurMatchName: true}
	var cols, sortBy, since, minSize, maxSize, aurMatch string
	fs := flag.NewFlagSet("pkgtrace", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	booleans := map[string]*bool{
		"json": &o.json, "plain": &o.plain, "csv": &o.csv, "no-header": &o.noHeader, "bytes": &o.bytes,
		"aur-online": &o.aurOnline, "full": &o.full, "verbose": &o.verbose, "strict": &o.strict, "help": &o.help, "version": &o.version, "no-color": &o.noColor,
		"explicit": &o.explicit, "exact": &o.exact, "descending": &o.descending, "list-columns": &o.listColumns,
		"interactive": &o.interactive, "duplicates": &o.duplicates, "unmanaged": &o.unmanaged, "orphans": &o.orphans,
		"reverse": &o.reverse, "tree": &o.tree, "optional": &o.optional, "show-source": &o.showSource, "all-paths": &o.allPaths,
	}
	for name, dest := range booleans {
		fs.BoolVar(dest, name, false, "")
	}
	for name, dest := range map[string]*string{"aur-match": &aurMatch, "output": &cols, "sort": &sortBy, "since": &since, "min-size": &minSize, "max-size": &maxSize} {
		fs.StringVar(dest, name, "", "")
	}
	for name, dest := range map[string]*[]string{"scope": &o.scopes, "source": &o.sources, "manager": &o.managers, "root": &o.roots} {
		fs.Func(name, "", func(value string) error {
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("empty value")
			}
			*dest = append(*dest, value)
			return nil
		})
	}
	fs.DurationVar(&o.timeout, "timeout", 10*time.Second, "")
	fs.IntVar(&o.depth, "depth", 0, "")
	fs.IntVar(&o.limit, "limit", 0, "")
	var normalized, positionals []string
	used := map[string]bool{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positionals = append(positionals, arg)
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if alias := aliases[name]; alias != "" {
			name = alias
		}
		if fs.Lookup(name) == nil {
			return o, fmt.Errorf("unknown flag %s", arg)
		}
		used[name] = true
		if !hasValue && booleans[name] == nil {
			i++
			if i == len(args) {
				return o, fmt.Errorf("--%s requires a value", name)
			}
			value, hasValue = args[i], true
		}
		arg = "--" + name
		if hasValue {
			arg += "=" + value
		}
		normalized = append(normalized, arg)
	}
	if err := fs.Parse(normalized); err != nil {
		return o, err
	}
	o.command = "inspect"
	if len(positionals) > 0 {
		command := positionals[0]
		if alias := commandAliases[command]; alias != "" {
			command = alias
		}
		switch command {
		case "inspect", "list", "search", "sources", "deps", "why", "trace", "orphans", "help", "version":
			o.command, positionals = command, positionals[1:]
			o.explicitCommand = true
		}
	} else if o.interactive {
		o.command = "list"
	} else if len(normalized) == 0 {
		o.help = true
	}
	o.targets = positionals
	if o.version {
		o.command = "version"
	}
	if o.help {
		return o, nil
	}
	if o.command == "orphans" {
		o.command, o.orphans = "list", true
	}
	minArgs, maxArgs := 0, 0
	allowed := strings.Fields("help timeout no-color strict verbose")
	switch o.command {
	case "inspect", "deps", "why":
		minArgs, maxArgs = 1, 1
	case "search":
		minArgs, maxArgs = 1, 1
		if o.interactive {
			minArgs = 0
		}
	case "trace":
		minArgs, maxArgs = 2, 2
	case "help":
		maxArgs = 1
	}
	if len(o.targets) < minArgs || len(o.targets) > maxArgs {
		return o, fmt.Errorf("invalid number of arguments for %s", o.command)
	}
	for _, target := range o.targets {
		if strings.TrimSpace(target) == "" && !(o.command == "search" && o.interactive) {
			return o, fmt.Errorf("empty target")
		}
	}
	isInventory := o.command == "list" || o.command == "search"
	graph := o.command == "deps" || o.command == "why" || o.command == "trace"
	if isInventory {
		allowed = append(allowed, strings.Fields("output list-columns source manager scope explicit sort descending limit since min-size max-size no-header bytes csv interactive root aur-online aur-match full")...)
	}
	if o.command == "list" {
		allowed = append(allowed, "duplicates", "unmanaged", "orphans")
	}
	if o.command == "search" {
		allowed = append(allowed, "exact")
	}
	if graph {
		allowed = append(allowed, "depth", "optional", "show-source", "scope")
	}
	if o.command == "deps" {
		allowed = append(allowed, "reverse", "tree", "output", "csv", "no-header")
	}
	if o.command == "why" || o.command == "trace" {
		allowed = append(allowed, "limit")
	}
	if o.command == "trace" {
		allowed = append(allowed, "all-paths")
	}
	if o.command == "inspect" {
		allowed = append(allowed, "scope", "root", "aur-online", "aur-match", "full")
	}
	if o.command == "sources" {
		allowed = append(allowed, "manager", "scope", "root", "csv", "no-header")
	}
	if o.command == "version" {
		allowed = append(allowed, "version", "json")
	}
	if o.command != "help" && o.command != "version" {
		allowed = append(allowed, "json", "plain")
	}
	for _, arg := range normalized {
		name, _, _ := strings.Cut(arg[2:], "=")
		if !containsFold(allowed, name) {
			return o, fmt.Errorf("--%s does not apply to %s", name, o.command)
		}
	}
	if o.full {
		o.aurOnline = true
	}
	if used["aur-match"] {
		if !o.aurOnline {
			return o, fmt.Errorf("--aur-match requires --full or --aur-online")
		}
		if aurMatch != "name" && aurMatch != "version" {
			return o, fmt.Errorf("--aur-match expects name or version")
		}
		o.aurMatchName = aurMatch == "name"
	}
	if o.json && (o.plain || o.csv || used["output"] || o.noHeader || o.bytes) || o.plain && o.csv ||
		o.interactive && (o.json || o.plain || o.csv || o.noHeader) || o.tree && (o.csv || used["output"] || o.noHeader) {
		return o, fmt.Errorf("incompatible output flags")
	}
	if boolCount(o.orphans, o.unmanaged, o.duplicates) > 1 {
		return o, fmt.Errorf("orphan, unmanaged and duplicate views are mutually exclusive")
	}
	if used["depth"] && o.command == "deps" && !o.tree {
		return o, fmt.Errorf("--depth requires --tree for deps")
	}
	if o.timeout <= 0 || o.limit < 0 || used["depth"] && (o.depth < 1 || o.depth > 64) {
		return o, fmt.Errorf("timeout must be positive, limit nonnegative, and depth between 1 and 64")
	}
	if o.depth == 0 {
		o.depth = 10
		if o.command == "why" || o.command == "deps" {
			o.depth = 5
		}
	}
	if o.command == "trace" || o.command == "why" {
		if o.limit == 0 {
			o.limit = 20
		}
		if o.limit > 1000 {
			return o, fmt.Errorf("path limit must be at most 1000")
		}
	}
	if used["output"] {
		var err error
		registry := inventoryColumns
		if o.command == "deps" {
			registry = dependencyColumns
		}
		o.columns, err = namesFromList(cols, registry, true)
		if err != nil {
			return o, err
		}
	}
	if used["sort"] {
		fields := sortFields
		if o.command == "search" {
			fields = append(append([]string{}, fields...), "relevance")
		}
		var err error
		o.sortBy, err = namesFromList(sortBy, fields, false)
		if err != nil {
			return o, err
		}
	}
	for _, scope := range o.scopes {
		if !containsFold([]string{"user", "system"}, scope) {
			return o, fmt.Errorf("unknown scope %q", scope)
		}
	}
	if used["since"] {
		var err error
		o.since, err = parseSince(since, time.Now())
		if err != nil {
			return o, err
		}
	}
	for key, filter := range map[string]*string{"min-size": &minSize, "max-size": &maxSize} {
		if !used[key] {
			continue
		}
		v, err := parseSize(*filter)
		if err != nil {
			return o, err
		}
		if key == "min-size" {
			o.minSize = ptr(v)
		} else {
			o.maxSize = ptr(v)
		}
	}
	if o.minSize != nil && o.maxSize != nil && *o.minSize > *o.maxSize {
		return o, fmt.Errorf("minimum size exceeds maximum size")
	}
	return o, nil
}

func boolCount(values ...bool) int {
	count := 0
	for _, v := range values {
		if v {
			count++
		}
	}
	return count
}

func namesFromList(s string, registry []string, allowAll bool) ([]string, error) {
	if allowAll && strings.EqualFold(strings.TrimSpace(s), "all") {
		return registry, nil
	}
	result := []string{}
	for _, field := range strings.Split(s, ",") {
		name := strings.ToLower(strings.TrimSpace(field))
		if !containsFold(registry, name) {
			return nil, fmt.Errorf("unknown field %q", field)
		}
		if containsFold(result, name) {
			return nil, fmt.Errorf("duplicate field %q", field)
		}
		result = append(result, name)
	}
	return result, nil
}

var sizePattern = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)\s*([kmgtpe]i?b|b)?$`)

func parseSize(s string) (int64, error) {
	match := sizePattern.FindStringSubmatch(strings.ToLower(strings.TrimSpace(s)))
	if match == nil {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	if match[2] == "" || match[2] == "b" {
		if n, err := strconv.ParseInt(match[1], 10, 64); err == nil {
			return n, nil
		}
	}
	value, err := strconv.ParseFloat(match[1], 64)
	if len(match[2]) > 1 {
		base := 1000.0
		if len(match[2]) == 3 {
			base = 1024
		}
		value *= math.Pow(base, float64(strings.IndexByte("kmgtpe", match[2][0])+1))
	}
	if err != nil || value >= math.Exp2(63) || math.Trunc(value) != value {
		return 0, fmt.Errorf("invalid byte count %q", s)
	}
	return int64(value), nil
}

func parseSince(s string, now time.Time) (time.Time, error) {
	if date, err := time.ParseInLocation("2006-01-02", s, now.Location()); err == nil {
		return date, nil
	}
	if strings.HasSuffix(s, "d") || strings.HasSuffix(s, "w") {
		n, err := strconv.Atoi(s[:len(s)-1])
		if err == nil && n >= 0 && n <= 365000 {
			if strings.HasSuffix(s, "w") {
				n *= 7
			}
			return now.AddDate(0, 0, -n), nil
		}
	}
	if duration, err := time.ParseDuration(s); err == nil && duration >= 0 {
		return now.Add(-duration), nil
	}
	return time.Time{}, fmt.Errorf("invalid date or duration %q", s)
}
