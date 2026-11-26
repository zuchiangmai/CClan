package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/zuchiangmai/cclan/internal/clan"
	"github.com/zuchiangmai/cclan/internal/spec"
	"github.com/zuchiangmai/cclan/internal/ui"
)

//go:embed web/index.html
var webFiles embed.FS

var webCmd = &command{
	name:    "web",
	summary: "Opens cclan in the browser: a terminal and a form to design a community",
	about: "Serves a page with the cclan terminal (the same commands, the same output) and a\n" +
		"form in which an organizer designs a community: name, domain, apps, services,\n" +
		"who may join, hosting and coordinators. The form writes the `cclan city new`\n" +
		"command it stands for, runs it as a preview, and with --allow-write creates\n" +
		"cities/<name>.toml. The page never deploys: `cclan up` stays on an operator's\n" +
		"terminal, where clan vars asks for the API keys.\n\n" +
		"It listens on 127.0.0.1 and asks for the token it prints, so only you reach it.\n" +
		"Only reading commands run (check, plan, city ls/show, node ls/show, registry, dns,\n" +
		"status, and up or sunset without --write); --allow-write lets `city new`,\n" +
		"`city coordinator`, `city found` and `gen` write to the repository.",
	example: []string{
		"cclan web",
		"cclan web --allow-write --listen 127.0.0.1:8484",
	},
	flags: func(fs *flag.FlagSet) {
		fs.String("listen", "127.0.0.1:8484", "address to listen on")
		fs.Bool("allow-write", false, "let the page write city files (city new/coordinator/found, gen)")
		fs.String("token", "", "the token the page must send (default: a random one)")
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
	root       string
	token      string
	allowWrite bool
	parent     *Ctx
	mu         sync.Mutex // one command at a time: commands write the repository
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
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		token = hex.EncodeToString(b)
	}
	s := &webServer{root: root, token: token, allowWrite: fs.Lookup("allow-write").Value.String() == "true", parent: c}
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
	mode := "read only"
	if s.allowWrite {
		mode = "may write city files"
	}
	u.Header("web")
	u.Println()
	u.Printf("(%s) %s, %s\n", spec.FederationFile, root, mode)
	u.Example("open http://"+ln.Addr().String()+"/#t="+token, "")
	u.Println(u.Dim("ctrl-c stops it"))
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
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /api/info", s.auth(s.info))
	mux.HandleFunc("POST /api/run", s.auth(s.run))
	return mux
}

func (s *webServer) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-CClan-Token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "open the address `cclan web` printed, with its #t= token"})
			return
		}
		next(w, r)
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
	Apps        []webApp            `json:"apps"`
	Presets     map[string][]string `json:"presets"`
	DefaultPlan string              `json:"defaultPlan"`
	Services    []webService        `json:"services"`
	AppServices map[string][]string `json:"appServices"`
	Nodes       []webNode           `json:"nodes"`
	Taken       []string            `json:"taken"`
	Reserved    []string            `json:"reserved"`
	Problems    []string            `json:"problems,omitempty"`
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

func (s *webServer) info(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	repo, err := spec.Load(s.root)
	out := webInfo{
		Write: s.allowWrite, Presets: spec.Presets, DefaultPlan: spec.DefaultPlan,
		AppServices: map[string][]string{}, Apps: []webApp{}, Services: []webService{}, Nodes: []webNode{},
	}
	var ps spec.Problems
	switch {
	case errors.As(err, &ps):
		for _, p := range ps {
			out.Problems = append(out.Problems, p.String())
		}
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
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
	writeJSON(w, http.StatusOK, out)
}

type webRun struct {
	Line  string `json:"line"`
	Stdin string `json:"stdin"`
}

type webResult struct {
	Code int    `json:"code"`
	Out  string `json:"out"`
}

func (s *webServer) run(w http.ResponseWriter, r *http.Request) {
	var req webRun
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body is {line, stdin}"})
		return
	}
	args, err := SplitLine(req.Line)
	if err == nil {
		err = s.allowed(args)
	}
	if err != nil {
		writeJSON(w, http.StatusOK, webResult{Code: 2, Out: "\x1b[38;2;237;86;122merror:\x1b[0m " + err.Error() + "\n"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var buf bytes.Buffer
	u := ui.New(&buf, &buf)
	u.Color = true
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	c := &Ctx{
		UI:       u,
		Stdin:    strings.NewReader(req.Stdin),
		Dir:      s.root,
		Now:      time.Now(),
		HTTP:     s.parent.HTTP,
		Resolver: s.parent.Resolver,
		Home:     s.parent.Home,
		User:     s.parent.User,
		Context:  ctx,
		Runner:   webRunner{},
	}
	code := run(c, args)
	writeJSON(w, http.StatusOK, webResult{Code: code, Out: buf.String()})
}

// allowed checks a command line against what the page may run.
func (s *webServer) allowed(args []string) error {
	write := false
	var words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
		switch {
		case !strings.HasPrefix(a, "-"):
			words = append(words, a)
		case name == "C" || name == "dir":
			return errors.New("the page works in the repository `cclan web` was started in; -C is not available here")
		case name == "write":
			write = true
		case name == "now" && !strings.Contains(a, "="):
			i++
		}
	}
	if len(words) == 0 {
		return nil // the home page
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
	if key == "" {
		return fmt.Errorf("unknown command %q, see `help`", words[0])
	}
	if !webReadable[key] {
		return fmt.Errorf("`cclan %s` runs on an operator's terminal, not in the browser", key)
	}
	if write && !webWritable[key] {
		return fmt.Errorf("`cclan %s --write` runs on an operator's terminal: it deploys or archives", key)
	}
	if write && !s.allowWrite {
		return errors.New("this page is read only; start it with `cclan web --allow-write` to create cities from it")
	}
	return nil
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
