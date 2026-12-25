package pkgtrace

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

func humanSize(size int64) string {
	units := []string{"B", "kB", "MB", "GB", "TB", "PB", "EB"}
	value, unit := float64(size), 0
	for value >= 1000 && unit+1 < len(units) {
		value /= 1000
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", size)
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}

var tsvEscape = strings.NewReplacer("\\", "\\\\", "\t", "\\t", "\n", "\\n", "\r", "\\r")

func delimitedText(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\t' && r != '\n' && r != '\r' && (unicode.IsControl(r) || unicode.In(r, unicode.Cf)) {
			return '�'
		}
		return r
	}, s)
}

func table(out io.Writer, columns []string, rows [][]string, o options) error {
	headers := make([]string, len(columns))
	for i, name := range columns {
		headers[i] = strings.ToUpper(name)
	}
	if !o.noHeader {
		rows = append([][]string{headers}, rows...)
	}
	if o.csv {
		writer := csv.NewWriter(out)
		for _, row := range rows {
			for i := range row {
				row[i] = delimitedText(row[i])
			}
			if err := writer.Write(row); err != nil {
				return err
			}
		}
		writer.Flush()
		return writer.Error()
	}
	if o.plain {
		for _, row := range rows {
			for i := range row {
				row[i] = tsvEscape.Replace(delimitedText(row[i]))
			}
			if _, err := fmt.Fprintln(out, strings.Join(row, "\t")); err != nil {
				return err
			}
		}
		return nil
	}
	widths := make([]int, len(columns))
	for _, row := range rows {
		for i := range row {
			if row[i] == "" {
				row[i] = "—"
			}
			row[i] = safeText(row[i])
			widths[i] = max(widths[i], utf8.RuneCountInString(row[i]))
		}
	}
	for _, row := range rows {
		var line strings.Builder
		for i, value := range row {
			padding := widths[i] - utf8.RuneCountInString(value)
			if wants([]string{"size", "dependencies", "required_by", "packages"}, columns[i]) {
				line.WriteString(strings.Repeat(" ", padding))
				padding = 0
			}
			line.WriteString(value)
			if i+1 < len(row) {
				line.WriteString(strings.Repeat(" ", padding+2))
			}
		}
		if _, err := fmt.Fprintln(out, line.String()); err != nil {
			return err
		}
	}
	return nil
}

func inspectOutput(out io.Writer, packages []*Package, o options) error {
	var result strings.Builder
	for i, p := range packages {
		if i != 0 {
			result.WriteByte('\n')
		}
		rows := [][2]string{}
		fields := [][2]string{{"Name", "name"}, {"Version", "version"}, {"Manager", "manager"}, {"Source", "source"},
			{"Reason", "reason"}, {"Installed", "installed"}, {"Updated", "updated"}, {"Size", "size"}, {"Size Basis", "size_basis"},
			{"Scope", "scope"}, {"Executable", "path"}, {"Active", "active"}, {"ID", "id"}}
		for _, field := range fields {
			value := columnValue(p, field[1], false)
			if value == "" {
				value = "—"
			}
			rows = append(rows, [2]string{field[0], value})
			if field[1] == "source" && len(p.Evidence) > 1 {
				rows = append(rows, [2]string{"Source Basis", p.Evidence[len(p.Evidence)-1]})
			}
		}
		for _, row := range rows {
			fmt.Fprintf(&result, "%-13s %s\n", row[0], safeText(row[1]))
		}
		if o.verbose || len(p.Paths) > 1 {
			result.WriteString("\nEvidence\n")
			for _, line := range p.Evidence {
				fmt.Fprintf(&result, "  %s\n", safeText(line))
			}
			for _, path := range p.Paths {
				fmt.Fprintf(&result, "  %s: %s\n", safeText(path.Basis), safeText(path.Path))
			}
		}
	}
	_, err := io.WriteString(out, result.String())
	return err
}

func packageLabel(p *Package, source bool) string {
	label := safeText(p.Name)
	if source && p.Source != nil {
		label += " [" + safeText(*p.Source) + "]"
	}
	return label
}

func graphOutput(out io.Writer, result graphResult, o options) error {
	nodes := map[string]*Package{}
	for _, p := range result.Nodes {
		nodes[p.ID] = p
	}
	if o.command == "deps" && !o.tree {
		columns := o.columns
		if len(columns) == 0 {
			columns = defaultDependencyColumns
		}
		rows := [][]string{}
		for _, edge := range result.Edges {
			id := edgeTarget(edge, o.reverse)
			p := nodes[id]
			values := map[string]string{"name": edge.Requirement, "relation": edge.Kind, "status": edge.Status, "constraint": str(edge.Constraint), "id": id}
			if p != nil {
				values["name"], values["source"] = p.Name, str(p.Source)
			}
			if len(edge.Alternatives) > 0 {
				labels := []string{}
				for _, alternative := range edge.Alternatives {
					labels = append(labels, packageLabel(nodes[alternative], false))
				}
				values["status"] += " (" + strings.Join(labels, ", ") + ")"
			}
			row := make([]string, len(columns))
			for i, key := range columns {
				row[i] = values[key]
			}
			rows = append(rows, row)
		}
		return table(out, columns, rows, o)
	}
	var content strings.Builder
	if o.tree {
		adj := map[string][]Edge{}
		for _, edge := range result.Edges {
			key := edge.From
			if o.reverse {
				key = str(edge.To)
			}
			adj[key] = append(adj[key], edge)
		}
		path, seen := map[string]bool{}, map[string]bool{}
		var walk func(string, string, string, int)
		walk = func(id, prefix, branch string, depth int) {
			fmt.Fprint(&content, prefix+branch+packageLabel(nodes[id], o.showSource))
			if path[id] {
				fmt.Fprintln(&content, " (cycle)")
				return
			}
			if seen[id] {
				fmt.Fprintln(&content, " (reference)")
				return
			}
			fmt.Fprintln(&content)
			if depth >= o.depth {
				return
			}
			seen[id], path[id] = true, true
			for i, edge := range adj[id] {
				next := edgeTarget(edge, o.reverse)
				indent := prefix
				switch branch {
				case "├── ":
					indent += "│   "
				case "└── ":
					indent += "    "
				}
				childBranch := "├── "
				if i+1 == len(adj[id]) {
					childBranch = "└── "
				}
				if next == "" {
					alternatives := []string{}
					for _, id := range edge.Alternatives {
						alternatives = append(alternatives, packageLabel(nodes[id], o.showSource))
					}
					status := edge.Status
					if len(alternatives) > 0 {
						status += ": " + strings.Join(alternatives, ", ")
					}
					fmt.Fprintf(&content, "%s%s%s (%s)\n", indent, childBranch, safeText(edge.Requirement+str(edge.Constraint)), status)
				} else {
					walk(next, indent, childBranch, depth+1)
				}
			}
			delete(path, id)
		}
		walk(result.Root, "", "", 0)
	} else {
		if o.command == "why" {
			p := nodes[result.Root]
			fmt.Fprintf(&content, "Name      %s\nManager   %s\nReason    %s\n", safeText(p.Name), p.Manager, p.Reason)
			if p.Source != nil {
				fmt.Fprintf(&content, "Source    %s\n", safeText(*p.Source))
			}
			if result.Status == "explicit" {
				fmt.Fprintln(&content, "\nMarked as explicitly installed.")
			}
			if result.Status == "orphan candidate" {
				fmt.Fprintln(&content, "\nOrphan candidate according to pacman.")
			}
			if len(result.Paths) > 0 {
				fmt.Fprintln(&content, "\nDependency paths")
			}
		}
		for _, path := range result.Paths {
			names := make([]string, len(path))
			for i, id := range path {
				names[i] = packageLabel(nodes[id], o.showSource)
			}
			fmt.Fprintln(&content, strings.Join(names, " -> "))
		}
		switch result.Status {
		case "absent":
			fmt.Fprintln(&content, "No known dependency path.")
		case "unknown":
			fmt.Fprintln(&content, "Dependency path unknown due to incomplete coverage.")
		case "truncated":
			fmt.Fprintln(&content, "No dependency path found within traversal bounds.")
		}
	}
	_, err := io.WriteString(out, content.String())
	return err
}
