package cli

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zuchiangmai/cclan/internal/clan"
	"github.com/zuchiangmai/cclan/internal/spec"
	"github.com/zuchiangmai/cclan/internal/ui"
)

var webCmd = &command{
	name:    "web",
	summary: "Opens cclan in the browser: a terminal where cclan runs as WebAssembly, a form to design a community, and deploys",
	about: "Serves a page with the cclan terminal (the same commands, the same output) and a\n" +
		"form in which an organizer designs a community: name, domain, apps, services,\n" +
		"who may join, hosting and coordinators. The form writes the `cclan city new`\n" +
		"command it stands for, runs it as a preview, and with --allow-write creates\n" +
		"cities/<name>.toml.\n\n" +
		"It listens on 127.0.0.1 and asks for a token: the operator's, printed at start,\n" +
		"and one per --grant, for a city's coordinators. Only reading commands run (check,\n" +
		"plan, city ls/show, node ls/show, registry, dns, status, and up or sunset without\n" +
		"--write); --allow-write lets `city new`, `city coordinator`, `city found` and\n" +
		"`gen` write to the repository. A coordinator's token reaches only commands that\n" +
		"name their own city.\n\n" +
		"With --allow-deploy, the operator (and a grant ending in :deploy, for its city)\n" +
		"may deploy one city from the page: after `up <city>` shows the plan, the Deploy\n" +
		"button runs `cclan up <city> --write --no-input` in the background, but only if\n" +
		"the plan is still the one that was shown. API keys never pass through the page:\n" +
		"while clan vars still has keys to ask for, the deploy stops with exit code 3 and\n" +
		"the operator runs it once on a terminal. Every write and deploy is logged here.\n\n" +
		"Built with `go generate ./internal/cli`, cclan web carries cclan itself as\n" +
		"WebAssembly. The operator's page then runs reading commands in the browser, on\n" +
		"a copy of the repository without .git and vars/, and hands writes, deploys and\n" +
		"the network to this server. Its terminal also runs clan's and git's reading\n" +
		"commands here (clan machines list, clan vars check, git log), streamed as they\n" +
		"print. The same page served as static files is a cclan that lives only in the\n" +
		"browser, offline. In the terminal, `help` lists its keys and builtins.",
	example: []string{
		"cclan web",
		"cclan web --allow-write --listen 127.0.0.1:8484",
		"cclan web --allow-deploy --grant tokyo:deploy,seoul",
	},
	flags: func(fs *flag.FlagSet) {
		fs.String("listen", "127.0.0.1:8484", "address to listen on")
		fs.Bool("allow-write", false, "let the page write city files (city new/coordinator/found, gen)")
		fs.String("token", "", "the operator's token (default: a random one)")
		fs.Bool("allow-deploy", false, "let the operator, and grants ending in :deploy, deploy one city at a time from the page")
		fs.String("grant", "", "tokens for coordinators, comma separated: tokyo (its own commands) or tokyo:deploy (and deploy it, with --allow-deploy)")
	},
	run: runWeb,
}

// webReadable are the commands the page may run; webWritable may also take
// --write when the server allows it. Everything else, `up --write` and ssh
// above all, stays on a terminal.
var (
	webReadable = map[string]bool{
		"help": true, "version": true, "check": true, "plan": true, "registry": true, "dns": true, "status": true,
		"city": true, "city ls": true, "city show": true, "city new": true, "city coordinator": true, "city found": true,
		"node": true, "node ls": true, "node show": true, "gen": true, "up": true, "sunset": true,
	}
	webWritable = map[string]bool{"city new": true, "city coordinator": true, "city found": true, "gen": true}
)

type webServer struct {
	root        string
	token       string // the operator's
	allowWrite  bool
	allowDeploy bool
	grants      []*webCaller // coordinators, one token each
	parent      *Ctx
	mu          sync.Mutex // one command at a time: commands write the repository

	logMu sync.Mutex // the audit log: requests and the running deploy write it
	jobMu sync.Mutex
	jobs  []*webJob // newest last; at most one is running
}

func runWeb(c *Ctx, fs *flag.FlagSet, args []string) error {
	if len(args) > 0 {
		return errors.New("usage: cclan web [--listen addr] [--allow-write]")
	}
	root, err := c.Root()
	if err != nil {
		return err
	}
	if _, err := c.Repo(); err != nil {
		return err
	}
	token := fs.Lookup("token").Value.String()
	if token == "" {
		token = randomToken()
	}
	s := &webServer{
		root: root, token: token, parent: c,
		allowWrite:  fs.Lookup("allow-write").Value.String() == "true",
		allowDeploy: fs.Lookup("allow-deploy").Value.String() == "true",
	}
	if s.grants, err = parseGrants(c, fs.Lookup("grant").Value.String()); err != nil {
		return err
	}
	if s.allowDeploy && c.Offline {
		return errors.New("--allow-deploy with --offline: a deploy reaches machines")
	}
	addr := fs.Lookup("listen").Value.String()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	host, _, _ := net.SplitHostPort(ln.Addr().String())
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		c.UI.Warn("listening on %s, beyond this machine: anyone with the token can read the federation", ln.Addr())
	}
	u := c.UI
	op := s.operator()
	u.Header("web")
	u.Println()
	u.Printf("(%s) %s\n", spec.FederationFile, root)
	u.Println()
	u.Printf("operator, %s:\n", s.modeOf(op))
	u.Example("open http://"+ln.Addr().String()+"/#t="+token, "")
	for _, g := range s.grants {
		u.Printf("coordinators of (%s), %s:\n", g.City, s.modeOf(g))
		u.Example("open http://"+ln.Addr().String()+"/#t="+g.token, "")
	}
	u.Println()
	u.Println(u.Dim("every write and deploy from the page is logged below; ctrl-c stops it"))
	srv := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-c.Context.Done()
		_ = srv.Close()
	}()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *webServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		page, _ := webFiles.ReadFile("web/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Security-Policy", webCSP)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /app/{file}", s.asset)
	mux.HandleFunc("GET /api/info", s.auth(s.info))
	mux.HandleFunc("GET /api/fs", s.auth(s.snapshot))
	mux.HandleFunc("POST /api/exec", s.auth(s.exec))
	mux.HandleFunc("POST /api/run", s.auth(s.run))
	mux.HandleFunc("POST /api/deploy", s.auth(s.deploy))
	mux.HandleFunc("GET /api/jobs/{id}", s.auth(s.jobLog))
	return mux
}

type webHandler func(w http.ResponseWriter, r *http.Request, who *webCaller)

// auth finds who sent a request by the token it carries. Every token is
// compared, in constant time, so the answer does not tell which one was near.
func (s *webServer) auth(next webHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("X-CClan-Token"))
		var who *webCaller
		for _, c := range append([]*webCaller{s.operator()}, s.grants...) {
			if subtle.ConstantTimeCompare(got, []byte(c.token)) == 1 {
				who = c
			}
		}
		if who == nil || len(got) == 0 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "open the address `cclan web` printed, with its #t= token"})
			return
		}
		next(w, r, who)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// webInfo is what the form is built from: the catalog, the presets, the
// host services and where a city can be placed.
type webInfo struct {
	Federation  string              `json:"federation"`
	Display     string              `json:"display"`
	Domain      string              `json:"domain"`
	Directory   string              `json:"directory"`
	Write       bool                `json:"write"`
	Role        string              `json:"role"`
	City        string              `json:"city,omitempty"`
	Deploy      bool                `json:"deploy"`
	Job         *webJobState        `json:"job,omitempty"`
	Apps        []webApp            `json:"apps"`
	Presets     map[string][]string `json:"presets"`
	DefaultPlan string              `json:"defaultPlan"`
	Services    []webService        `json:"services"`
	AppServices map[string][]string `json:"appServices"`
	Nodes       []webNode           `json:"nodes"`
	Machines    []string            `json:"machines,omitempty"` // clan machine names, for completion
	Taken       []string            `json:"taken"`
	Reserved    []string            `json:"reserved"`
	Problems    []string            `json:"problems,omitempty"`
	// What the in-browser cclan needs: whether the WebAssembly build is
	// here, the revision of the repository snapshot (GET /api/fs), and the
	// programs the host can run for the page (POST /api/exec), operator only.
	Wasm     bool              `json:"wasm"`
	Rev      string            `json:"rev,omitempty"`
	Programs map[string]string `json:"programs,omitempty"`
}

type webApp struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type webService struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Keys []string `json:"keys"`
}

type webNode struct {
	Name     string `json:"name"`
	Region   string `json:"region"`
	Capacity int    `json:"capacity"`
	Cities   int    `json:"cities"`
}

func (s *webServer) info(w http.ResponseWriter, _ *http.Request, who *webCaller) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out, err := webInfoOf(s.root)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	out.Write, out.Role, out.City, out.Deploy = s.canWrite(who), who.Role, who.City, s.canDeploy(who, who.City)
	if j := s.lastJob(who); j != nil {
		st := j.state(0)
		out.Job = &st
	}
	out.Wasm = hasWasm()
	if who.Role == roleOperator {
		if snap, err := s.readTree(); err == nil {
			out.Rev = snap.Rev
		}
		out.Programs = s.programs()
	}
	writeJSON(w, http.StatusOK, out)
}

// webInfoOf is what the form is built from, for the federation at root. The
// page gets it from the server, and cclan in the browser computes the same
// for a federation that lives only in the browser.
func webInfoOf(root string) (webInfo, error) {
	repo, err := spec.Load(root)
	out := webInfo{
		Presets: spec.Presets, DefaultPlan: spec.DefaultPlan, Role: roleOperator,
		AppServices: map[string][]string{}, Apps: []webApp{}, Services: []webService{}, Nodes: []webNode{},
	}
	var ps spec.Problems
	switch {
	case errors.As(err, &ps):
		for _, p := range ps {
			out.Problems = append(out.Problems, p.String())
		}
	case err != nil:
		return out, err
	}
	fed := repo.Federation
	out.Federation, out.Display, out.Domain, out.Directory = fed.Name, fed.Display, fed.Domain, fed.Pol.Directory
	for _, a := range spec.Catalog {
		out.Apps = append(out.Apps, webApp{a.ID, a.Name, string(a.Status)})
		if sv := spec.DefaultServices([]string{a.ID}); len(sv) > 0 {
			out.AppServices[a.ID] = sv
		}
	}
	for _, sv := range spec.Services {
		keys := sv.Keys
		if keys == nil {
			keys = []string{}
		}
		out.Services = append(out.Services, webService{sv.ID, sv.Name, keys})
	}
	for _, o := range repo.Owners() {
		for _, m := range o.Machines {
			out.Machines = append(out.Machines, m.ID)
		}
	}
	sort.Strings(out.Machines)
	for _, n := range fed.Nodes {
		out.Nodes = append(out.Nodes, webNode{n.Name, n.Region, n.Capacity, len(repo.CitiesOn(n))})
	}
	out.Reserved = spec.ReservedNames(fed)
	for _, c := range repo.Cities {
		out.Taken = append(out.Taken, c.Name)
	}
	for _, n := range fed.Nodes {
		out.Taken = append(out.Taken, n.Name)
	}
	return out, nil
}

// WebInfoJSON is webInfoOf as JSON, for cclan in the browser.
func WebInfoJSON(root string) string {
	out, err := webInfoOf(root)
	if err != nil {
		b, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(b)
	}
	out.Write = true
	b, _ := json.Marshal(out)
	return string(b)
}

type webRun struct {
	Line  string `json:"line"`
	Stdin string `json:"stdin"`
}

type webResult struct {
	Code   int       `json:"code"`
	Out    string    `json:"out"`
	Deploy *webOffer `json:"deploy,omitempty"`
}

func (s *webServer) run(w http.ResponseWriter, r *http.Request, who *webCaller) {
	var req webRun
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body is {line, stdin}"})
		return
	}
	args, err := SplitLine(req.Line)
	var cl webLine
	if err == nil {
		cl, err = s.allowed(who, args)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil && cl.write && s.running() != nil {
		err = errors.New("a deploy is running; the page writes again once it is done")
	}
	if err != nil {
		writeJSON(w, http.StatusOK, webResult{Code: 2, Out: "\x1b[38;2;237;86;122merror:\x1b[0m " + err.Error() + "\n"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	var buf bytes.Buffer
	c := s.ctx(ctx, &buf, req.Stdin)
	code := run(c, args)
	res := webResult{Code: code, Out: buf.String()}
	if cl.write {
		s.audit(who, "%s => exit %d", strings.Join(args, " "), code)
	}
	// A plan for one city is what the Deploy button confirms.
	if cl.key == "up" && !cl.write && code == 0 && len(cl.pos) == 1 && s.canDeploy(who, cl.pos[0]) {
		res.Deploy = offerOf(cl.pos[0], c, s.root)
	}
	writeJSON(w, http.StatusOK, res)
}

// ctx is a fresh context for one command from the page: colored output into
// buf, the server's repository, and a runner that only reads git.
func (s *webServer) ctx(ctx context.Context, buf io.Writer, stdin string) *Ctx {
	u := ui.New(buf, buf)
	u.Color = true
	return &Ctx{
		UI:       u,
		Stdin:    strings.NewReader(stdin),
		Dir:      s.root,
		Now:      time.Now(),
		HTTP:     s.parent.HTTP,
		Resolver: s.parent.Resolver,
		Home:     s.parent.Home,
		User:     s.parent.User,
		Offline:  s.parent.Offline,
		Context:  ctx,
		Runner:   webRunner{},
	}
}

// webLine is a command line the page may run: the command, its positional
// arguments and whether it writes.
type webLine struct {
	key   string
	pos   []string
	write bool
}

// coordinatorCmds are what a coordinator's token reaches, each only for
// their own city (the first argument), except the federation-wide public views.
var coordinatorCmds = map[string]bool{
	"help": true, "version": true, "city": true, "city ls": true, "registry": true,
	"city show": true, "plan": true, "up": true, "status": true, "dns": true, "city coordinator": true,
}

// allowed checks a command line against what the page may run for who.
func (s *webServer) allowed(who *webCaller, args []string) (webLine, error) {
	write := false
	var words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
		switch {
		case !strings.HasPrefix(a, "-"):
			words = append(words, a)
		case name == "C" || name == "dir":
			return webLine{}, errors.New("the page works in the repository `cclan web` was started in; -C is not available here")
		case name == "write":
			write = true
		case name == "now" && !strings.Contains(a, "="):
			i++
		}
	}
	if len(words) == 0 {
		return webLine{}, nil // the home page
	}
	cmd, path := root, []string{}
	for _, w := range words {
		next := cmd.find(w)
		if next == nil || len(cmd.subs) == 0 {
			break
		}
		cmd = next
		path = append(path, w)
	}
	key := strings.Join(path, " ")
	line := webLine{key: key, pos: words[len(path):], write: write}
	if key == "" {
		return line, fmt.Errorf("unknown command %q, see `help`", words[0])
	}
	if !webReadable[key] {
		return line, fmt.Errorf("`cclan %s` runs on an operator's terminal, not in the browser", key)
	}
	if who.Role == roleCoordinator {
		if !coordinatorCmds[key] {
			return line, fmt.Errorf("`cclan %s` is for operators; this page is for the coordinators of (%s)", key, who.City)
		}
		switch key {
		case "help", "version", "city", "city ls", "registry":
		case "city coordinator":
			if len(line.pos) != 2 || line.pos[0] != who.City {
				return line, fmt.Errorf("this page adds coordinators to (%s) only: city coordinator %s <did>", who.City, who.City)
			}
		default:
			if len(line.pos) != 1 || line.pos[0] != who.City {
				return line, fmt.Errorf("this page reaches (%s) only: %s %s", who.City, key, who.City)
			}
		}
	}
	if write && key == "up" && s.canDeploy(who, "") {
		return line, errors.New("deploy with the Deploy button, after `up <city>` has shown the plan it will run")
	}
	if write && !webWritable[key] {
		return line, fmt.Errorf("`cclan %s --write` runs on an operator's terminal: it deploys or archives", key)
	}
	if write && !s.canWrite(who) {
		return line, errors.New("this page is read only; start it with `cclan web --allow-write` to create cities from it")
	}
	return line, nil
}

// webRunner lets the page's commands read git and nothing else: no clan, no
// ssh, no nix. Those need the operator's terminal and keys.
type webRunner struct{}

var webGit = map[string]bool{"show": true, "rev-list": true, "rev-parse": true, "cat-file": true, "merge-base": true, "ls-tree": true}

func (webRunner) Run(context.Context, clan.Cmd) error {
	return errors.New("cclan web does not run programs; run this on your terminal")
}

func (webRunner) Output(ctx context.Context, cmd clan.Cmd) ([]byte, error) {
	if cmd.Name == "git" && len(cmd.Args) >= 3 && cmd.Args[0] == "-C" && webGit[cmd.Args[2]] {
		return (&clan.Exec{}).Output(ctx, cmd)
	}
	return nil, fmt.Errorf("cclan web does not run %s", cmd.Name)
}

func (webRunner) LookPath(name string) (string, error) {
	return "", fmt.Errorf("cclan web does not run %s", name)
}

// SplitLine splits a command line the way a shell would for plain words:
// spaces separate, single quotes keep everything, double quotes keep
// everything but \" and \\, and a backslash outside quotes escapes the next
// character. A leading "cclan" is dropped.
func SplitLine(line string) ([]string, error) {
	var out []string
	var cur strings.Builder
	inWord := false
	quote := rune(0)
	escape := false
	for _, r := range line {
		switch {
		case escape:
			cur.WriteRune(r)
			escape = false
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case quote == '"':
			switch r {
			case '"':
				quote = 0
			case '\\':
				escape = true
			default:
				cur.WriteRune(r)
			}
		case r == '\\':
			escape, inWord = true, true
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 || escape {
		return nil, errors.New("the command line ends inside a quote")
	}
	if inWord {
		out = append(out, cur.String())
	}
	if len(out) > 0 && out[0] == "cclan" {
		out = out[1:]
	}
	return out, nil
}
