package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zuchiangmai/cclan/internal/clan"
	"github.com/zuchiangmai/cclan/internal/spec"
)

// Who may do what from `cclan web`. The operator started the server and holds
// its token; each --grant gives one city's coordinators a token of their own
// that reaches only that city. Deploying needs --allow-deploy on top, and for
// a coordinator a grant that ends in :deploy.

const (
	roleOperator    = "operator"
	roleCoordinator = "coordinator"
)

type webCaller struct {
	Role   string
	City   string // a coordinator's city
	deploy bool   // may deploy, if the server allows deploys
	token  string
}

func (w *webCaller) label() string {
	if w.Role == roleCoordinator {
		return "coordinators of (" + w.City + ")"
	}
	return "operator"
}

func (s *webServer) operator() *webCaller {
	return &webCaller{Role: roleOperator, deploy: true, token: s.token}
}

func (s *webServer) canWrite(who *webCaller) bool { return s.allowWrite }

// canDeploy says whether who may deploy city; an empty city asks whether who
// may deploy at all.
func (s *webServer) canDeploy(who *webCaller, city string) bool {
	if !s.allowDeploy || !who.deploy {
		return false
	}
	return who.Role == roleOperator || city == "" || city == who.City
}

func (s *webServer) modeOf(who *webCaller) string {
	var parts []string
	if who.Role == roleCoordinator {
		parts = append(parts, "only this city")
	}
	if s.canWrite(who) && who.Role == roleCoordinator {
		parts = append(parts, "may add coordinators")
	} else if s.canWrite(who) {
		parts = append(parts, "may write city files")
	} else {
		parts = append(parts, "read only")
	}
	if s.canDeploy(who, "") {
		parts = append(parts, "may deploy")
	}
	return strings.Join(parts, ", ")
}

// parseGrants reads --grant: "tokyo,seoul:deploy".
func parseGrants(c *Ctx, v string) ([]*webCaller, error) {
	if strings.TrimSpace(v) == "" {
		return nil, nil
	}
	repo, err := c.Repo()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []*webCaller
	for _, g := range strings.Split(v, ",") {
		g = strings.TrimSpace(g)
		city, what, _ := strings.Cut(g, ":")
		if what != "" && what != "deploy" {
			return nil, fmt.Errorf("--grant %s: after the city comes nothing or :deploy", g)
		}
		if repo.City(city) == nil {
			return nil, fmt.Errorf("--grant %s: (%s) is not a city here; cities: %s", g, city, cityNames(repo))
		}
		if seen[city] {
			return nil, fmt.Errorf("--grant: (%s) is granted twice", city)
		}
		seen[city] = true
		out = append(out, &webCaller{Role: roleCoordinator, City: city, deploy: what == "deploy", token: randomToken()})
	}
	return out, nil
}

func randomToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported systems
	}
	return hex.EncodeToString(b)
}

// audit logs what the page changed, on the terminal `cclan web` runs in.
func (s *webServer) audit(who *webCaller, format string, a ...any) {
	if s.parent == nil || s.parent.UI == nil {
		return
	}
	s.logMu.Lock()
	defer s.logMu.Unlock()
	fmt.Fprintf(s.parent.UI.Err, "%s %s: %s\n", time.Now().Format("2006-01-02 15:04:05"), who.label(), fmt.Sprintf(format, a...))
}

// webOffer is what the Deploy button confirms: one city and the plan that
// was shown for it. Plan is a hash of the steps, the keys clan vars would ask
// for, and the federation's declarations; the server computes it again before
// a deploy and refuses one whose plan changed in between.
type webOffer struct {
	City    string   `json:"city"`
	Plan    string   `json:"plan,omitempty"`
	Steps   []string `json:"steps"`
	Blocked string   `json:"blocked,omitempty"`
}

func offerOf(city string, c *Ctx, root string) *webOffer {
	off := &webOffer{City: city, Steps: []string{}}
	steps, _ := c.result["steps"].([]map[string]string)
	for _, st := range steps {
		off.Steps = append(off.Steps, st["run"])
	}
	prompts, _ := c.result["prompts"].([]prompt)
	switch {
	case len(steps) == 0:
		off.Blocked = "nothing to run"
		return off
	case len(prompts) > 0:
		keys := map[string]bool{}
		for _, p := range prompts {
			keys[p.Key] = true
		}
		off.Blocked = fmt.Sprintf("clan vars still has %s to ask for on this machine; the operator runs `cclan up %s --write` on a terminal once, then the page can deploy",
			plural(len(prompts), "API key", "API keys"), city)
		return off
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode(c.result["steps"])
	_ = enc.Encode(c.result["notes"])
	_ = enc.Encode(prompts)
	files, _ := filepath.Glob(filepath.Join(root, spec.CitiesDir, "*.toml"))
	files = append(files, filepath.Join(root, spec.FederationFile))
	sort.Strings(files)
	for _, f := range files {
		data, _ := os.ReadFile(f)
		fmt.Fprintf(h, "%s %d\n", filepath.Base(f), len(data))
		h.Write(data)
	}
	off.Plan = hex.EncodeToString(h.Sum(nil))[:16]
	return off
}

// A webJob is one deploy running in the background: deploys take longer than
// a request may, so the page polls its log.
type webJob struct {
	ID      string
	City    string
	Who     *webCaller
	Started time.Time

	mu   sync.Mutex
	out  bytes.Buffer
	done bool
	code int
}

type webJobState struct {
	ID      string `json:"id"`
	City    string `json:"city"`
	Who     string `json:"who"`
	Started string `json:"started"`
	Done    bool   `json:"done"`
	Code    int    `json:"code"`
	Out     string `json:"out"`
	Next    int    `json:"next"`
}

func (j *webJob) Write(p []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.out.Write(p)
}

func (j *webJob) state(from int) webJobState {
	j.mu.Lock()
	defer j.mu.Unlock()
	b := j.out.Bytes()
	if from < 0 || from > len(b) {
		from = len(b)
	}
	return webJobState{
		ID: j.ID, City: j.City, Who: j.Who.label(), Started: j.Started.Format(time.RFC3339),
		Done: j.done, Code: j.code, Out: string(b[from:]), Next: len(b),
	}
}

func (j *webJob) finish(code int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.done, j.code = true, code
}

func (j *webJob) isDone() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.done
}

// running is the deploy in progress, if any.
func (s *webServer) running() *webJob {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	for _, j := range s.jobs {
		if !j.isDone() {
			return j
		}
	}
	return nil
}

func (s *webServer) visible(who *webCaller, j *webJob) bool {
	return who.Role == roleOperator || j.City == who.City
}

func (s *webServer) lastJob(who *webCaller) *webJob {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	for i := len(s.jobs) - 1; i >= 0; i-- {
		if s.visible(who, s.jobs[i]) {
			return s.jobs[i]
		}
	}
	return nil
}

type webDeployReq struct {
	City string `json:"city"`
	Plan string `json:"plan"`
}

func (s *webServer) deploy(w http.ResponseWriter, r *http.Request, who *webCaller) {
	var req webDeployReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || req.City == "" || req.Plan == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body is {city, plan}, from the plan `up <city>` showed"})
		return
	}
	if !s.canDeploy(who, req.City) {
		s.audit(who, "deploy of (%s) refused: not allowed", req.City)
		writeJSON(w, http.StatusForbidden, map[string]string{"error": s.deployRefusal(who, req.City)})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.running(); j != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("a deploy of (%s) by the %s is running", j.City, j.Who.label())})
		return
	}
	// The plan again, now: it must be the one that was shown.
	var buf bytes.Buffer
	c := s.ctx(r.Context(), &buf, "")
	if code := run(c, []string{"up", req.City}); code != 0 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the plan no longer runs; preview again", "out": buf.String()})
		return
	}
	off := offerOf(req.City, c, s.root)
	switch {
	case off.Blocked != "":
		writeJSON(w, http.StatusConflict, map[string]string{"error": off.Blocked})
		return
	case off.Plan != req.Plan:
		s.audit(who, "deploy of (%s) refused: the plan changed since it was shown", req.City)
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the plan changed since it was shown; run `up " + req.City + "` again and check it"})
		return
	}
	j := &webJob{ID: randomToken()[:12], City: req.City, Who: who, Started: time.Now()}
	s.jobMu.Lock()
	s.jobs = append(s.jobs, j)
	if len(s.jobs) > 20 {
		s.jobs = s.jobs[len(s.jobs)-20:]
	}
	s.jobMu.Unlock()
	s.audit(who, "deploy of (%s) started, plan %s, job %s: %s", req.City, req.Plan, j.ID, strings.Join(off.Steps, "; "))
	go s.runJob(j)
	writeJSON(w, http.StatusOK, j.state(0))
}

func (s *webServer) deployRefusal(who *webCaller, city string) string {
	switch {
	case !s.allowDeploy:
		return "this page does not deploy; the operator starts it with `cclan web --allow-deploy`"
	case who.Role == roleCoordinator && city != who.City:
		return fmt.Sprintf("this page reaches (%s) only", who.City)
	default:
		return fmt.Sprintf("the grant for (%s) does not include deploys; the operator grants them with --grant %s:deploy", who.City, who.City)
	}
}

// runJob runs `cclan up <city> --write --no-input` with the operator's own
// runner, its output going into the job's log. --no-input: clan never waits
// for a key here; those are asked on the operator's terminal.
func (s *webServer) runJob(j *webJob) {
	base := s.parent.Context
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithTimeout(base, 2*time.Hour)
	defer cancel()
	c := s.ctx(ctx, j, "")
	c.Runner = jobRunner(s.parent.Runner, j)
	code := run(c, []string{"up", j.City, "--write", "--no-input"})
	s.audit(j.Who, "deploy of (%s), job %s, finished with exit %d", j.City, j.ID, code)
	j.finish(code)
}

// jobRunner is the operator's runner with programs' output sent to w.
func jobRunner(r clan.Runner, w io.Writer) clan.Runner {
	switch x := r.(type) {
	case *clan.Exec:
		return &clan.Exec{Dir: x.Dir, Stdout: w, Stderr: w}
	case offlineRunner:
		return offlineRunner{inner: jobRunner(x.inner, w)}
	case nil:
		return &clan.Exec{Stdout: w, Stderr: w}
	}
	return r
}

func (s *webServer) jobLog(w http.ResponseWriter, r *http.Request, who *webCaller) {
	id := r.PathValue("id")
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	s.jobMu.Lock()
	var job *webJob
	for _, j := range s.jobs {
		if j.ID == id && s.visible(who, j) {
			job = j
		}
	}
	s.jobMu.Unlock()
	if job == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such deploy"})
		return
	}
	writeJSON(w, http.StatusOK, job.state(from))
}
