package cli

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/zuchiangmai/cclan/internal/clan"
)

// cclan in the browser. The page loads cclan itself, built for WebAssembly,
// into a Web Worker, and gives it a file system holding a snapshot of the
// repository: reading commands then run in the browser, in milliseconds and
// without a round trip. What needs the host (writes, deploys, the network,
// clan and git) still comes here, through the same checks as before, and
// what clan prints streams back into the page's terminal as it happens.

// webCSP lets the page start its worker and compile cclan; everything else
// stays on this origin.
const webCSP = "default-src 'none'; script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval'; worker-src 'self'; " +
	"style-src 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// webAssets are the files under /app/, with their media types.
var webAssets = map[string]string{
	"worker.js":     "text/javascript; charset=utf-8",
	"wasm_exec.js":  "text/javascript; charset=utf-8",
	"cclan.wasm.gz": "application/gzip",
}

var assetTags sync.Map // file => ETag

func hasWasm() bool {
	_, err1 := fs.Stat(webFiles, "web/cclan.wasm.gz")
	_, err2 := fs.Stat(webFiles, "web/wasm_exec.js")
	return err1 == nil && err2 == nil
}

// asset serves the worker and the WebAssembly build. They are public code,
// the same for every caller, so they need no token; an ETag lets the browser
// keep its copy of the 4 MB build until cclan changes.
func (s *webServer) asset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	ctype, ok := webAssets[name]
	data, err := webFiles.ReadFile("web/" + name)
	if !ok || err != nil {
		http.NotFound(w, r)
		return
	}
	tag, _ := assetTags.Load(name)
	if tag == nil {
		sum := sha256.Sum256(data)
		tag = `"` + hex.EncodeToString(sum[:8]) + `"`
		assetTags.Store(name, tag)
	}
	w.Header().Set("ETag", tag.(string))
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Security-Policy", webCSP)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Header.Get("If-None-Match") == tag.(string) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write(data)
}

// webTree is the repository as the browser's file system holds it.
type webTree struct {
	Root  string            `json:"root"` // where it is mounted in the browser
	Rev   string            `json:"rev"`
	Files map[string]string `json:"files"`
	// Dirs are directories that hold nothing the page gets, kept so that
	// cclan sees them: vars/per-machine/<machine>/<generator> says clan vars
	// has a city's keys, while the encrypted keys themselves stay here.
	Dirs []string `json:"dirs,omitempty"`
}

// Limits of the snapshot: the declarations and cclan/ are a few hundred
// kilobytes; anything larger is not what cclan reads.
const (
	snapFileMax  = 512 << 10
	snapTotalMax = 16 << 20
)

// snapSkip are directories the browser never needs: git's own, Nix results,
// and the encrypted clan vars and sops secrets, which stay on this machine.
var snapSkip = map[string]bool{".git": true, "result": true, "vars": true, "sops": true, "node_modules": true, ".direnv": true}

func (s *webServer) readTree() (*webTree, error) {
	t := &webTree{Root: "/" + filepath.Base(s.root), Files: map[string]string{}}
	total := 0
	err := filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(s.root, p)
		if d.IsDir() {
			if rel == "vars" {
				t.Dirs = append(t.Dirs, varsDirs(p)...)
			}
			if rel != "." && (snapSkip[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > snapFileMax || total+int(info.Size()) > snapTotalMax {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil || !utf8.Valid(data) {
			return nil
		}
		total += len(data)
		t.Files[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(t.Files))
	for n := range t.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		fmt.Fprintf(h, "%s %d\n%s", n, len(t.Files[n]), t.Files[n])
	}
	for _, d := range t.Dirs {
		fmt.Fprintf(h, "%s/\n", d)
	}
	t.Rev = hex.EncodeToString(h.Sum(nil)[:12])
	return t, nil
}

// varsDirs lists vars/per-machine/<machine>/<generator>, the names only.
func varsDirs(vars string) []string {
	var out []string
	machines, _ := os.ReadDir(filepath.Join(vars, "per-machine"))
	for _, m := range machines {
		gens, _ := os.ReadDir(filepath.Join(vars, "per-machine", m.Name()))
		for _, g := range gens {
			if m.IsDir() && g.IsDir() {
				out = append(out, "vars/per-machine/"+m.Name()+"/"+g.Name())
			}
		}
	}
	return out
}

// snapshot gives the operator's page the repository to run cclan on. A
// coordinator's page does not get it: the repository holds every city's
// contact, so their commands keep running here, through allowed.
func (s *webServer) snapshot(w http.ResponseWriter, _ *http.Request, who *webCaller) {
	if who.Role != roleOperator {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "the repository snapshot is the operator's; this page runs its commands on the server"})
		return
	}
	s.mu.Lock()
	t, err := s.readTree()
	s.mu.Unlock()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// webProgramNames are the programs the page may ask about.
var webProgramNames = []string{"clan", "git", "nix", "ssh"}

func (s *webServer) programs() map[string]string {
	out := map[string]string{}
	for _, name := range webProgramNames {
		bin := name
		if name == "clan" {
			bin = clan.Bin()
		}
		if p, err := exec.LookPath(bin); err == nil {
			out[name] = p
		}
	}
	return out
}

// webExec is one program the page asks the host to run.
type webExec struct {
	Name string   `json:"name"`
	Args []string `json:"args"`
}

// hostAllowed checks a program line from the page and returns the command
// the host runs for it. The list is short and reads only: clan's views and
// git's history. Everything that changes a machine goes through the Deploy
// confirmation (POST /api/deploy), and ssh stays on a terminal.
func (s *webServer) hostAllowed(req webExec) (clan.Cmd, error) {
	args := req.Args
	for _, a := range args {
		// Flags that write files, run programs, or read beyond the
		// repository: another flake, files outside git, nix options.
		if strings.HasPrefix(a, "--output") || strings.HasPrefix(a, "--ext-diff") || strings.HasPrefix(a, "--exec") ||
			strings.HasPrefix(a, "--upload-pack") || strings.HasPrefix(a, "--config") || strings.HasPrefix(a, "--no-index") ||
			strings.HasPrefix(a, "--flake") || strings.HasPrefix(a, "--option") || strings.HasPrefix(a, "--impure") ||
			strings.HasPrefix(a, "--git-dir") || strings.HasPrefix(a, "--work-tree") {
			return clan.Cmd{}, fmt.Errorf("%s %s: the page does not pass %s", req.Name, strings.Join(args, " "), a)
		}
	}
	has := func(prefix ...string) bool {
		if len(args) < len(prefix) {
			return false
		}
		for i, p := range prefix {
			if args[i] != p {
				return false
			}
		}
		return true
	}
	switch req.Name {
	case "clan":
		switch {
		case has("--version"), has("--help"), has("machines", "list"), has("show"),
			has("vars", "check"), has("backups", "list"), has("machines", "--help"), has("vars", "--help"):
			return clan.Cmd{Name: clan.Bin(), Args: args}, nil
		case has("machines", "update"), has("machines", "install"), has("vars", "generate"):
			return clan.Cmd{}, errors.New("this changes machines: run `up <city>` to see the plan, then `up <city> --write` deploys it after you confirm")
		case has("vars", "get"), has("vars", "set"), has("vars", "list"), has("secrets"):
			return clan.Cmd{}, errors.New("secrets never pass through the page; read or set them with clan on a terminal")
		}
		return clan.Cmd{}, fmt.Errorf("`clan %s` is not run from the page; it runs: clan --version, machines list, show, vars check <machine>, backups list <machine>", strings.Join(args, " "))
	case "git":
		// cclan in the browser says -C <its copy>; here that is the repository.
		if len(args) >= 2 && args[0] == "-C" {
			args = args[2:]
		}
		if len(args) == 0 || !(webGit[args[0]] || args[0] == "log" || args[0] == "status" || args[0] == "diff" || args[0] == "branch" && len(args) == 1) {
			return clan.Cmd{}, errors.New("the page reads git: log, status, diff, show, rev-parse, rev-list, ls-tree, cat-file, merge-base, branch")
		}
		return clan.Cmd{Name: "git", Args: append([]string{"-C", s.root, "--no-pager"}, args...)}, nil
	case "nix":
		if has("--version") {
			return clan.Cmd{Name: "nix", Args: args}, nil
		}
		return clan.Cmd{}, errors.New("the page runs only `nix --version`")
	case "ssh":
		return clan.Cmd{}, errors.New("ssh needs a terminal: run `cclan ssh <city>` on yours")
	}
	return clan.Cmd{}, fmt.Errorf("%s: the host runs clan, git and nix --version for the page, nothing else", req.Name)
}

// execLine is one line of the streamed answer of /api/exec: output as it
// comes ("o" on stdout, "e" on stderr), then the exit code.
type execLine struct {
	O    string `json:"o,omitempty"`
	E    string `json:"e,omitempty"`
	Exit *int   `json:"exit,omitempty"`
	Err  string `json:"error,omitempty"`
}

// lineWriter turns writes into JSON lines, flushed at once so the terminal
// in the page sees clan's progress as it happens.
type lineWriter struct {
	mu     *sync.Mutex
	enc    *json.Encoder
	flush  func()
	stderr bool
	pend   []byte // an incomplete UTF-8 sequence from the last write
}

func (lw *lineWriter) Write(p []byte) (int, error) {
	data := append(lw.pend, p...)
	cut := len(data)
	for cut > 0 && cut > len(data)-utf8.UTFMax && !utf8.Valid(data[:cut]) {
		cut--
	}
	if !utf8.Valid(data[:cut]) {
		cut = len(data) // not UTF-8 at all: send it as it is
	}
	lw.pend = append([]byte{}, data[cut:]...)
	if cut == 0 {
		return len(p), nil
	}
	l := execLine{O: string(data[:cut])}
	if lw.stderr {
		l = execLine{E: string(data[:cut])}
	}
	lw.mu.Lock()
	defer lw.mu.Unlock()
	if err := lw.enc.Encode(l); err != nil {
		return 0, err
	}
	lw.flush()
	return len(p), nil
}

// exec runs one listed program for the operator's page and streams it.
func (s *webServer) exec(w http.ResponseWriter, r *http.Request, who *webCaller) {
	if who.Role != roleOperator {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "the host runs programs for the operator's page only"})
		return
	}
	var req webExec
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body is {name, args}"})
		return
	}
	cmd, err := s.hostAllowed(req)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	if s.parent != nil && s.parent.Offline && cmd.Name == clan.Bin() {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "cclan web runs --offline: clan is not started"})
		return
	}
	s.audit(who, "runs %s", cmd.String())
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	flusher, _ := w.(http.Flusher)
	flush := func() {
		if flusher != nil {
			flusher.Flush()
		}
	}
	var mu sync.Mutex
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	stdout := &lineWriter{mu: &mu, enc: enc, flush: flush}
	stderr := &lineWriter{mu: &mu, enc: enc, flush: flush, stderr: true}
	ex := exec.CommandContext(ctx, cmd.Name, cmd.Args...)
	ex.Dir = s.root
	ex.Env = append(os.Environ(), "CLICOLOR_FORCE=1", "GIT_PAGER=cat", "GIT_TERMINAL_PROMPT=0")
	ex.Stdout, ex.Stderr = stdout, stderr
	code := 0
	runErr := ex.Run()
	mu.Lock()
	defer mu.Unlock()
	last := execLine{}
	var exitErr *exec.ExitError
	switch {
	case errors.As(runErr, &exitErr):
		code = exitErr.ExitCode()
	case runErr != nil:
		code = 127
		last.Err = runErr.Error()
	}
	last.Exit = &code
	_ = enc.Encode(last)
	flush()
}

// scanExec reads an /api/exec answer; tests use it.
func scanExec(r io.Reader) (out, errOut string, code int, err error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	code = -1
	for sc.Scan() {
		var l execLine
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			return out, errOut, code, err
		}
		out += l.O
		errOut += l.E
		if l.Exit != nil {
			code = *l.Exit
		}
		if l.Err != "" {
			errOut += l.Err
		}
	}
	return out, errOut, code, sc.Err()
}
