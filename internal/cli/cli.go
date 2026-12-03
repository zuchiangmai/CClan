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
	Offline  bool // refuse every network call and every clan or ssh command
	NoInput  bool // never wait for a person: stop with exit code 3 instead
	Runner   clan.Runner
	HTTP     *http.Client
	Resolver *net.Resolver
	Home     string
	User     string
	Context  context.Context

	repo     *spec.Repo
	repoRoot string
	result   map[string]any
}

// Result records a field of the JSON document that a command without its own
// JSON output ends with in --json mode, such as the file it wrote.
func (c *Ctx) Result(key string, v any) {
	if c.result == nil {
		c.result = map[string]any{}
	}
	c.result[key] = v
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
	network string   // what it contacts over the network, "" for nothing
	input   string   // what it may ask a person for, "" for nothing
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
		statusCmd, dnsCmd, registryCmd, sunsetCmd, doctorCmd, sshCmd, webCmd, siteCmd, versionCmd,
	}
}

// Main runs cclan with args (without the program name) and returns the exit code.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return Run(Env{}, args, stdin, stdout, stderr)
}

// Env is what differs between the places cclan runs: a terminal, or the
// browser, where cclan is WebAssembly and every program it would start is
// handed to the `cclan web` it was loaded from.
type Env struct {
	Context context.Context // cancelled by ctrl-c in the browser; Background if nil
	Runner  clan.Runner     // runs clan, git and ssh; a clan.Exec if nil
}

// Run is Main with the edges given.
func Run(env Env, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	u := ui.New(stdout, stderr)
	home, _ := os.UserHomeDir()
	ctx := env.Context
	if ctx == nil {
		ctx = context.Background()
	}
	c := &Ctx{
		UI:       u,
		Stdin:    stdin,
		Dir:      ".",
		Now:      time.Now(),
		HTTP:     &http.Client{Timeout: 8 * time.Second},
		Resolver: net.DefaultResolver,
		Home:     home,
		User:     os.Getenv("USER"),
		Context:  ctx,
		Runner:   env.Runner,
	}
	if c.Runner == nil {
		c.Runner = &clan.Exec{Stdin: stdin, Stdout: stdout, Stderr: stderr}
	}
	c.Offline = envOn("CCLAN_OFFLINE")
	c.NoInput = envOn("CCLAN_NO_INPUT")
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
		case "offline":
			c.Offline = true
		case "no-input":
			c.NoInput = true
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
	path := []string{"cclan"}
	if c.JSON {
		c.UI.Machine()
		if ex, ok := c.Runner.(*clan.Exec); ok {
			// clan's own output would break the JSON document on stdout.
			ex.Stdout = c.UI.Err
		}
	}
	if err != nil {
		return finish(c, path, 2, err)
	}
	if c.Offline {
		goOffline(c)
	}
	if len(args) == 0 {
		if c.JSON {
			return finish(c, path, 0, c.UI.JSON(describe(root, nil)))
		}
		home(c)
		return 0
	}
	cmd := root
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
			if c.JSON {
				return finish(c, path, 0, c.UI.JSON(describe(root, nil)))
			}
			home(c)
			return 0
		}
		return finish(c, path, 2, fmt.Errorf("unknown command %q, see `cclan help`", args[0]))
	}
	if cmd.run == nil {
		// A group such as `cclan city` without a subcommand.
		if len(args) > 0 && args[0] != "-h" && args[0] != "--help" {
			return finish(c, path, 2, fmt.Errorf("unknown command %q, see `%s -h`", args[0], strings.Join(path, " ")))
		}
		if c.JSON {
			return finish(c, path, 0, c.UI.JSON(describe(cmd, path[1:len(path)-1])))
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
		if c.JSON {
			return finish(c, path, 0, c.UI.JSON(describe(cmd, path[1:len(path)-1])))
		}
		commandHelp(c, cmd, path, fs)
		return 0
	}
	if err != nil {
		return finish(c, path, 2, fmt.Errorf("%v, see `%s -h`", err, strings.Join(path, " ")))
	}
	if c.Write && !cmd.write {
		return finish(c, path, 2, fmt.Errorf("`%s` does not change anything, --write has no effect here", strings.Join(path, " ")))
	}
	if c.NoInput && cmd.input != "" && (cmd != upCmd) {
		return finish(c, path, exitPerson, fmt.Errorf("--no-input: `%s` needs a person (%s)", strings.Join(path, " "), cmd.input))
	}
	if err := cmd.run(c, fs, pos); err != nil {
		var ex exitError
		if errors.As(err, &ex) {
			var msg error
			if ex.msg != "" {
				msg = errors.New(ex.msg)
			}
			return finish(c, path, ex.code, msg)
		}
		return finish(c, path, 1, err)
	}
	return finish(c, path, 0, nil)
}

// Exit codes. They are part of the interface: scripts and agents branch on them.
const (
	exitOK      = 0 // done; for a command without --write, the plan was shown
	exitProblem = 1 // it ran and found a problem, or a step it ran failed
	exitUsage   = 2 // the command line is wrong; nothing ran
	exitPerson  = 3 // a step needs a person (a prompt, a browser); see --no-input
)

// finish reports err, and in --json mode makes sure stdout holds exactly one
// JSON document: the command's own, or {command, ok, exit, write, error, ...}
// with the fields the command recorded through Ctx.Result.
func finish(c *Ctx, path []string, code int, err error) int {
	if err != nil {
		c.UI.Error(err)
		if code == exitOK {
			code = exitProblem
		}
	}
	if !c.JSON || c.UI.WroteJSON() {
		return code
	}
	doc := map[string]any{}
	for k, v := range c.result {
		doc[k] = v
	}
	doc["command"] = strings.Join(path[1:], " ")
	doc["ok"] = code == exitOK
	doc["exit"] = code
	doc["write"] = c.Write
	if err != nil {
		doc["error"] = err.Error()
	}
	_ = c.UI.JSON(doc)
	return code
}

func envOn(name string) bool {
	v := os.Getenv(name)
	return v != "" && v != "0" && v != "false"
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
