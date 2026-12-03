package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/zuchiangmai/cclan/internal/clan"
)

// The command tree describes itself, so that a script or an agent can learn
// every command, flag, exit code and side effect from `cclan --json`
// (or `cclan <command> -h --json`) instead of scraping help text.

type flagDoc struct {
	Name    string `json:"name"`
	Type    string `json:"type"` // bool or string
	Usage   string `json:"usage"`
	Default string `json:"default,omitempty"`
}

type commandDoc struct {
	Command  string       `json:"command"`
	Args     string       `json:"args,omitempty"`
	Summary  string       `json:"summary,omitempty"`
	About    string       `json:"about,omitempty"`
	Examples []string     `json:"examples,omitempty"`
	Write    bool         `json:"write"`
	Network  string       `json:"network,omitempty"`
	Input    string       `json:"input,omitempty"`
	Flags    []flagDoc    `json:"flags,omitempty"`
	Commands []commandDoc `json:"commands,omitempty"`
}

type rootDoc struct {
	Name      string            `json:"name"`
	Version   string            `json:"version"`
	Globals   []flagDoc         `json:"globals"`
	Env       map[string]string `json:"env"`
	ExitCodes map[string]string `json:"exit_codes"`
	Data      []dataDoc         `json:"data"`
	Commands  []commandDoc      `json:"commands"`
}

// dataDoc says where one kind of data lives and who can read it: the
// promise cclan makes about sovereignty and privacy, in a form that can be
// checked against the code.
type dataDoc struct {
	What    string `json:"what"`
	Where   string `json:"where"`
	Readers string `json:"readers"`
}

var dataMap = []dataDoc{
	{"city declarations (name, domain, apps, coordinators' DIDs)", "cities/<name>.toml in the federation repository", "everyone with the repository"},
	{"organizer contact (city.contact)", "cities/<name>.toml", "everyone with the repository; never in the registry or on a machine"},
	{"public registry (stages, domains, apps)", "cclan/registry.json, published by the portal", "everyone"},
	{"API keys of host services", "clan vars, encrypted with age in vars/; the env file of pol-<city> on its machine", "operators (and a city's stewards for its own machine); the city's system user"},
	{"the city's did:zu key", "/var/lib/pol/<city>/city.json on its machine, made there by the host", "the city's system user; never in the repository, never seen by cclan"},
	{"residents' records, blobs, gardens", "/var/lib/pol/<city> on its machine, and residents' own devices", "the people who signed them, under the city's rules; backups go to the federation's own vault"},
	{"residents' keys", "residents' own devices", "only them"},
	{"the federation in a static site (cclan site)", "seed.json of the site: the repository without .git, vars/ and city.contact", "everyone who can open the site"},
	{"the repository, for cclan in the browser", "the memory of the operator's `cclan web` tab, without .git and without the files in vars/; a page without a server keeps its own federation in that browser's IndexedDB", "the operator's browser; coordinators' pages get no copy"},
}

var globalDocs = []flagDoc{
	{Name: "C", Type: "string", Usage: "run in this directory (cclan.toml is searched upwards)"},
	{Name: "json", Type: "bool", Usage: "stdout is one JSON document; human output, warnings and errors (as JSON lines) go to stderr"},
	{Name: "write", Type: "bool", Usage: "carry out a command that changes something; without it the command only shows its plan"},
	{Name: "offline", Type: "bool", Usage: "refuse every network call and every clan or ssh command (also CCLAN_OFFLINE=1)"},
	{Name: "no-input", Type: "bool", Usage: "never wait for a person: stop with exit code 3 where a step would ask (also CCLAN_NO_INPUT=1)"},
	{Name: "no-color", Type: "bool", Usage: "no colors (also NO_COLOR)"},
	{Name: "now", Type: "string", Usage: "pretend today is this date (YYYY-MM-DD)"},
}

var exitDocs = map[string]string{
	"0": "done; a command without --write showed its plan and changed nothing",
	"1": "it ran and found a problem (invalid spec, stale cclan/, failing check), or a step failed",
	"2": "usage: unknown command or flag, --write on a reading command; nothing ran",
	"3": "a step needs a person (API key prompts, a browser) and --no-input is set; nothing ran",
}

var envDocs = map[string]string{
	"CCLAN_CLAN":     "the clan executable (default: clan on PATH)",
	"CCLAN_POL":      "the pol checkout, before pol.checkout",
	"CCLAN_OFFLINE":  "same as --offline",
	"CCLAN_NO_INPUT": "same as --no-input",
	"NO_COLOR":       "no colors",
	"AGE_KEY":        "the age identity clan decrypts vars with (AGE_KEYFILE: a file holding it)",
}

func describe(cmd *command, parents []string) any {
	if cmd == root {
		d := rootDoc{Name: "cclan", Version: Version, Globals: globalDocs, Env: envDocs, ExitCodes: exitDocs, Data: dataMap}
		for _, s := range root.subs {
			d.Commands = append(d.Commands, describeCmd(s, nil))
		}
		return d
	}
	return describeCmd(cmd, parents)
}

func describeCmd(cmd *command, parents []string) commandDoc {
	path := append(append([]string{}, parents...), cmd.name)
	d := commandDoc{
		Command:  strings.Join(path, " "),
		Args:     cmd.args,
		Summary:  cmd.summary,
		About:    cmd.about,
		Examples: cmd.example,
		Write:    cmd.write,
		Network:  cmd.network,
		Input:    cmd.input,
	}
	if cmd.flags != nil {
		fs := flag.NewFlagSet(d.Command, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		cmd.flags(fs)
		fs.VisitAll(func(f *flag.Flag) {
			t := "string"
			if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
				t = "bool"
			}
			def := f.DefValue
			if def == "false" {
				def = ""
			}
			d.Flags = append(d.Flags, flagDoc{Name: f.Name, Type: t, Usage: f.Usage, Default: def})
		})
	}
	for _, s := range cmd.subs {
		d.Commands = append(d.Commands, describeCmd(s, path))
	}
	return d
}

// errOffline is what every refused network call or command wraps.
var errOffline = errors.New("offline (--offline or CCLAN_OFFLINE)")

type offlineTransport struct{}

func (offlineTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("%w: not contacting %s", errOffline, r.URL.Host)
}

// offlineRunner runs local programs (git, nix --version) and refuses clan
// and ssh, which reach machines and caches.
type offlineRunner struct{ inner clan.Runner }

func (o offlineRunner) refuse(cmd clan.Cmd) error {
	if cmd.Name == clan.Bin() || cmd.Name == "clan" || cmd.Name == "ssh" {
		return fmt.Errorf("%w: not running %s", errOffline, cmd.String())
	}
	if cmd.Name == "git" {
		for _, a := range cmd.Args {
			if a == "fetch" || a == "pull" || a == "push" || a == "clone" || a == "ls-remote" {
				return fmt.Errorf("%w: not running %s", errOffline, cmd.String())
			}
		}
	}
	return nil
}

func (o offlineRunner) Run(ctx context.Context, cmd clan.Cmd) error {
	if err := o.refuse(cmd); err != nil {
		return err
	}
	return o.inner.Run(ctx, cmd)
}

func (o offlineRunner) Output(ctx context.Context, cmd clan.Cmd) ([]byte, error) {
	if err := o.refuse(cmd); err != nil {
		return nil, err
	}
	return o.inner.Output(ctx, cmd)
}

func (o offlineRunner) LookPath(name string) (string, error) { return o.inner.LookPath(name) }

// goOffline makes every edge of c refuse the network.
func goOffline(c *Ctx) {
	c.HTTP = &http.Client{Transport: offlineTransport{}}
	c.Resolver = &net.Resolver{
		PreferGo: true,
		Dial: func(_ context.Context, _, addr string) (net.Conn, error) {
			return nil, fmt.Errorf("%w: not resolving through %s", errOffline, addr)
		},
	}
	if _, ok := c.Runner.(offlineRunner); !ok {
		c.Runner = offlineRunner{inner: c.Runner}
	}
}

// What each command reaches and whom it may wait for; `cclan --json` lists it
// per command, and --offline / --no-input enforce it.
func init() {
	cityFoundCmd.network = "HTTPS GET https://<city domain>/.well-known/pol-city, unless --did is given"
	statusCmd.network = "HTTPS GET to every domain and alias of the selected cities, the portal and the apps"
	dnsCmd.network = "DNS lookups through the system resolver"
	upCmd.network = "with --write: clan builds through Nix caches and deploys over ssh to the selected machines"
	upCmd.input = "with --write: clan vars asks once, hidden, for each new city's API keys"
	sunsetCmd.network = "with --write: clan backups over ssh to the city's machine and the vault"
	sshCmd.network = "ssh to the machine"
	sshCmd.input = "an interactive shell"
	webCmd.network = "listens on --listen (127.0.0.1:8484); contacts nothing itself. The operator's page may run clan's reading commands (machines list, vars check, backups list), which reach machines as clan does. With --allow-deploy, a deploy started from the page reaches machines like up --write"
	webCmd.input = "a browser, until ctrl-c"
}

// offlineSteps refuses, before the first one runs, a list of steps that would
// reach the network: half a deploy is worse than none.
func offlineSteps(c *Ctx, steps []step) error {
	if !c.Offline {
		return nil
	}
	for _, s := range steps {
		if s.cmd.Name != "" && !s.note {
			return fmt.Errorf("%w: step `%s` reaches machines; nothing was run", errOffline, s.text)
		}
	}
	return nil
}
