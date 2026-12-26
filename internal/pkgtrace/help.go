package pkgtrace

import "fmt"

const commonHelp = `Output and diagnostics:
  --json              Versioned JSON output
  --plain             Plain text or escaped TSV
  --no-color           Disable terminal colors
  -v, --verbose        Show extra diagnostic information
  --strict             Fail on incomplete results
  --timeout DURATION   Set the overall deadline (default 10s)
`

const inventoryHelp = `Filters and presentation:
  -m, --manager NAME         Filter by owning package manager
  -s, --source NAME          Filter by source label
      --scope user|system    Filter by scope
  -e, --explicit             Select explicitly installed packages
      --since DATE|DURATION  Filter by update date
      --min-size SIZE        Set a minimum size
      --max-size SIZE        Set a maximum size
      --sort FIELDS          Set sort order
      --descending           Reverse the sort direction
      --limit N              Limit the number of rows
  -o, --output COLUMNS       Select comma-separated columns
      --list-columns         List available columns
      --csv                  Output CSV
      --no-header            Omit the table header
      --bytes                Show raw byte counts
  -i, --interactive          Select a result with fzf
      --root DIRECTORY       Add a portable scan root
  -f, --full                 Full scan: all local detectors, unmanaged executables,
                             and opt-in online checks (AUR with version comparison)
      --aur-online           Check foreign package names against the AUR
      --aur-match MODE       Match by name (default) or version
`

const traversalHelp = `Target and traversal options:
  --scope user|system  Filter target by scope
  --optional           Include optional dependencies
  --show-source        Include source labels
`

var commandHelp = map[string]string{
	"inspect": `Usage: pkgtrace inspect TARGET [flags]
Alias: i

Inspect an installed package, application, executable, or filesystem path.
A target can be a package name, a manager-qualified name, or a canonical ID.

Options:
  --scope user|system  Filter candidates by scope
  --root DIRECTORY     Add a portable scan root
  -f, --full           Full scan: all local detectors and opt-in online checks (AUR)
      --aur-online     Check foreign package names against the AUR
  --aur-match MODE     Match by name (default) or version

` + commonHelp,
	"list": `Usage: pkgtrace list [flags]
Alias: ls

List installed packages and applications.

Inventory views:
  --duplicates         Show possible duplicate installations
  --unmanaged          Include unmanaged executable candidates
  --orphans            Show Pacman orphan candidates

` + inventoryHelp + "\n" + commonHelp,
	"search": `Usage: pkgtrace search QUERY [flags]
Alias: s

Search installed packages and applications by name.

  --exact              Limit search to exact names

` + inventoryHelp + "\n" + commonHelp,
	"sources": `Usage: pkgtrace sources [flags]
Alias: src

Show detector availability, counts, and coverage.

  -m, --manager NAME   Select detectors by manager
      --scope SCOPE    Restrict discovery by scope
      --root DIRECTORY Add a portable scan root
      --csv            Output CSV
      --no-header      Omit the table header

` + commonHelp,
	"deps": `Usage: pkgtrace deps TARGET [flags]
Alias: d

Show dependencies of an installed Pacman package.

  -r, --reverse        Show packages that depend on the target
      --tree           Traverse recursively
      --depth N        Limit tree depth (default 5)
  -o, --output COLUMNS Select columns for a direct listing
      --csv            Output a direct listing as CSV
      --no-header      Omit the table header

` + traversalHelp + "\n" + commonHelp,
	"why": `Usage: pkgtrace why TARGET [flags]
Alias: w

Show the install reason and known paths from explicitly installed packages.

  --depth N            Limit traversal depth (default 5)
  --limit N            Limit the number of paths (default 20)

` + traversalHelp + "\n" + commonHelp,
	"trace": `Usage: pkgtrace trace FROM TO [flags]
Alias: t

Show the shortest installed dependency path between two packages.

  --all-paths          Enumerate bounded simple paths
  --depth N            Limit traversal depth (default 10)
  --limit N            Limit the number of paths (default 20)

` + traversalHelp + "\n" + commonHelp,
	"orphans": `Usage: pkgtrace orphans [flags]
Alias: o

Show native Pacman orphan candidates. This is shorthand for list --orphans.

` + inventoryHelp + "\n" + commonHelp,
	"version": `Usage: pkgtrace version [--json]
Alias: v, -V, --version

Show the pkgtrace version and build platform.
`,
	"help": `Usage: pkgtrace help [COMMAND]

Show general help or help for a command. You can also use COMMAND --help.
`,
}

func helpFor(command string) (string, error) {
	if alias := commandAliases[command]; alias != "" {
		command = alias
	}
	if command == "" {
		return help, nil
	}
	if text, ok := commandHelp[command]; ok {
		return text, nil
	}
	return "", fmt.Errorf("unknown help topic %q", command)
}
