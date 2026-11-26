// Package cli is the cclan command line. It reads like pico.sh: a setext
// help screen, plain tables, lowercase messages with the subject in
// parentheses, and nothing changes unless `--write` is given.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/zuchiangmai/cclan/internal/clan"
	"github.com/zuchiangmai/cclan/internal/spec"
	"github.com/zuchiangmai/cclan/internal/ui"
)

// Version is set at build time.
var Version = "dev"

// Ctx carries everything a command needs; tests replace the edges.
type Ctx struct {
	UI       *ui.UI
	Stdin    io.Reader
	Dir      string
	Now      time.Time
	JSON     bool
	Write    bool
	Runner   clan.Runner
	HTTP     *http.Client
	Resolver *net.Resolver
	Home     string
	User     string
	Context  context.Context

	repo     *spec.Repo
	repoRoot string
}

// Root finds the federation root from Dir.
func (c *Ctx) Root() (string, error) {
	if c.repoRoot != "" {
		return c.repoRoot, nil
	}
	root, err := spec.Find(c.Dir)
	if err != nil {
		return "", err
	}
	c.repoRoot = root
	return root, nil
}

// Repo loads and validates the federation. Problems are reported as one
// error listing every problem, so commands stop on an invalid spec.
func (c *Ctx) Repo() (*spec.Repo, error) {
	if c.repo != nil {
		return c.repo, nil
	}
	root, err := c.Root()
	if err != nil {
		return nil, err
	}
	repo, err := spec.Load(root)
	if err != nil {
		var ps spec.Problems
		if errors.As(err, &ps) {
			return nil, fmt.Errorf("the specs have %d problem(s), run `cclan check`:\n%s", len(ps), ps.Error())
		}
		return nil, err
	}
	c.repo = repo
	return repo, nil
}

// command is a node of the command tree.
type command struct {
	name    string
	args    string // usage after the name, e.g. "{city}"
	summary string
	about   string   // a paragraph for `-h`
	example []string // examples for `-h`
	write   bool     // accepts --write
	flags   func(fs *flag.FlagSet)
	run     func(c *Ctx, fs *flag.FlagSet, args []string) error
	subs    []*command
}

func (cmd *command) find(name string) *command {
	for _, s := range cmd.subs {
		if s.name == name {
			return s
		}
	}
	return nil
}

var root = &command{name: "cclan"}

func init() {
	root.subs = []*command{
		helpCmd, initCmd, cityCmd, nodeCmd, checkCmd, planCmd, genCmd, upCmd,
		statusCmd, dnsCmd, registryCmd, sunsetCmd, doctorCmd, sshCmd, webCmd, versionCmd,
	}
}

// Main runs cclan with args (without the program name) and returns the exit code.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	u := ui.New(stdout, stderr)
	home, _ := os.UserHomeDir()
	c := &Ctx{
		UI:       u,
		Stdin:    stdin,
		Dir:      ".",
		Now:      time.Now(),
		HTTP:     &http.Client{Timeout: 8 * time.Second},
		Resolver: net.DefaultResolver,
		Home:     home,
		User:     os.Getenv("USER"),
		Context:  context.Background(),
	}
	c.Runner = &clan.Exec{Stdin: stdin, Stdout: stdout, Stderr: stderr}
	return run(c, args)
}

// globals are flags valid anywhere on the command line.
func takeGlobals(c *Ctx, args []string) ([]string, error) {
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasVal := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !strings.HasPrefix(a, "-") {
			rest = append(rest, a)
			continue
		}
		next := func() (string, error) {
			if hasVal {
				return val, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("flag %s needs a value", a)
			}
			i++
			return args[i], nil
		}
		switch name {
		case "C", "dir":
			v, err := next()
			if err != nil {
				return nil, err
			}
			c.Dir = v
		case "json":
			c.JSON = true
		case "no-color":
			c.UI.Color = false
		case "write":
			c.Write = true
		case "now":
			v, err := next()
			if err != nil {
				return nil, err
			}
			d, err := spec.ParseDate(v)
			if err != nil {
				return nil, fmt.Errorf("--now: %w", err)
			}
			c.Now = d.Time.Add(12 * time.Hour)
		default:
			rest = append(rest, a)
		}
	}
	return rest, nil
}

func run(c *Ctx, args []string) int {
	args, err := takeGlobals(c, args)
	if err != nil {
		c.UI.Error(err)
		return 2
	}
	if c.JSON {
		c.UI.Color = false
	}
	if len(args) == 0 {
		home(c)
		return 0
	}
	cmd := root
	path := []string{"cclan"}
	for len(args) > 0 && len(cmd.subs) > 0 {
		next := cmd.find(args[0])
		if next == nil {
			break
		}
		cmd = next
		path = append(path, cmd.name)
		args = args[1:]
	}
	if cmd == root {
		if args[0] == "-h" || args[0] == "--help" {
			home(c)
			return 0
		}
		c.UI.Error(fmt.Errorf("unknown command %q, see `cclan help`", args[0]))
		return 2
	}
	if cmd.run == nil {
		// A group such as `cclan city` without a subcommand.
		if len(args) > 0 && args[0] != "-h" && args[0] != "--help" {
			c.UI.Error(fmt.Errorf("unknown command %q, see `%s -h`", args[0], strings.Join(path, " ")))
			return 2
		}
		groupHelp(c, cmd, path)
		return 0
	}

	fs := flag.NewFlagSet(strings.Join(path, " "), flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if cmd.flags != nil {
		cmd.flags(fs)
	}
	pos, err := parseInterspersed(fs, args)
	if errors.Is(err, flag.ErrHelp) {
		commandHelp(c, cmd, path, fs)
		return 0
	}
	if err != nil {
		c.UI.Error(fmt.Errorf("%v, see `%s -h`", err, strings.Join(path, " ")))
		return 2
	}
	if c.Write && !cmd.write {
		c.UI.Error(fmt.Errorf("`%s` does not change anything, --write has no effect here", strings.Join(path, " ")))
		return 2
	}
	if err := cmd.run(c, fs, pos); err != nil {
		var ex exitError
		if errors.As(err, &ex) {
			if ex.msg != "" {
				c.UI.Error(errors.New(ex.msg))
			}
			return ex.code
		}
		c.UI.Error(err)
		return 1
	}
	return 0
}

// exitError ends a command with a code, after the command printed its own output.
type exitError struct {
	code int
	msg  string
}

func (e exitError) Error() string { return e.msg }

// parseInterspersed lets flags and positional arguments mix freely.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func usage(cmd *command, path []string) string {
	u := strings.Join(path, " ")
	if cmd.args != "" {
		u += " " + cmd.args
	}
	return u
}

// home is what bare `cclan` prints: a man page in the manner of pico.sh.
func home(c *Ctx) {
	u := c.UI
	u.Println(u.Dim("cclan@") + u.Paint(ui.Purple, "zuzalu") + u.Dim(": ~ $ ") + "cclan")
	u.Println()
	u.Title("cclan")
	u.Println()
	u.Println(u.Bold("DESCRIPTION"))
	u.Println("  Many communities, one repository. Each community is a zuzalu.ink order in")
	u.Println("  cities/<name>.toml and runs as its own pol V0.3 city, with its own DID,")
	u.Println("  domain and data, on a shared machine or its own. cclan compiles the")
	u.Println("  federation into clan; clan deploys it and keeps its keys in clan vars.")
	u.Println()
	u.Println(u.Bold("CREATE A COMMUNITY"))
	u.Example("cclan web", "design it in the browser, or:")
	u.Example("cclan city new tokyo --name \"Zuzalu Tokyo\" --coordinator did:zu:... --write", "")
	u.Example("cclan up tokyo --write", "https://tokyo.zuzalu.ink")
	u.Println()
	u.Println("  The host makes the city's DID on first start and appoints the coordinator;")
	u.Example("cclan city found tokyo --write", "city did:zu:... is live")
	u.Println()
	u.Println("  > " + u.Paint(ui.Orange, "NOTICE:") + " commands that change something *must* be appended with `--write`.")
	u.Println()
	u.Println(u.Bold("COMMANDS"))
	var rows [][]string
	for _, s := range root.subs {
		if len(s.subs) > 0 {
			for _, sub := range s.subs {
				rows = append(rows, []string{strings.TrimSpace(s.name + " " + sub.name + " " + sub.args), sub.summary})
			}
			continue
		}
		rows = append(rows, []string{strings.TrimSpace(s.name + " " + s.args), s.summary})
	}
	u.Table([]string{"Cmd", "Description"}, rows)
	u.Println()
	u.Println(u.Bold("SEE ALSO"))
	u.Println("  [docs/walkthrough.md] [docs/architecture.md] [docs/spec.md] [docs/cli.md]")
	u.Println("  every command takes -h")
}

func groupHelp(c *Ctx, cmd *command, path []string) {
	u := c.UI
	u.Title(strings.Join(path, " "))
	u.Println()
	if cmd.about != "" {
		u.Println(cmd.about)
		u.Println()
	}
	var rows [][]string
	for _, s := range cmd.subs {
		rows = append(rows, []string{strings.TrimSpace(s.name + " " + s.args), s.summary})
	}
	u.Table([]string{"Cmd", "Description"}, rows)
}

func commandHelp(c *Ctx, cmd *command, path []string, fs *flag.FlagSet) {
	u := c.UI
	u.Title(usage(cmd, path))
	u.Println()
	u.Println(cmd.summary + ".")
	if cmd.about != "" {
		u.Println()
		u.Println(cmd.about)
	}
	if len(cmd.example) > 0 {
		u.Println()
		for _, e := range cmd.example {
			cmdline, result, _ := strings.Cut(e, " # => ")
			u.Example(cmdline, result)
		}
	}
	var rows [][]string
	fs.VisitAll(func(f *flag.Flag) {
		name := "--" + f.Name
		if _, isBool := f.Value.(interface{ IsBoolFlag() bool }); !isBool {
			name += " value"
		}
		def := f.DefValue
		if def == "false" || def == "" || def == "0" {
			def = ""
		}
		rows = append(rows, []string{name, f.Usage, def})
	})
	if cmd.write {
		rows = append(rows, []string{"--write", "save the operation; without it nothing changes", ""})
	}
	if len(rows) > 0 {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i][0] < rows[j][0] })
		u.Println()
		u.Table([]string{"Flag", "Description", "Default"}, rows)
	}
}

var helpCmd = &command{
	name:    "help",
	summary: "Prints this screen",
	run: func(c *Ctx, _ *flag.FlagSet, _ []string) error {
		home(c)
		return nil
	},
}

var versionCmd = &command{
	name:    "version",
	summary: "Prints the version",
	run: func(c *Ctx, _ *flag.FlagSet, _ []string) error {
		if c.JSON {
			return c.UI.JSON(map[string]string{"version": Version})
		}
		c.UI.Println("cclan " + Version)
		return nil
	},
}
