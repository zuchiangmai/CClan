package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zuchiangmai/cclan/internal/spec"
	"github.com/zuchiangmai/cclan/internal/ui"
)

func TestSplitLine(t *testing.T) {
	cases := map[string][]string{
		`cclan city new berlin --name "Zuzalu Berlin"`: {"city", "new", "berlin", "--name", "Zuzalu Berlin"},
		`city new x --about 'it'\''s here' --handles`:  {"city", "new", "x", "--about", "it's here", "--handles"},
		`  city   ls  `:                  {"city", "ls"},
		`dns --zone`:                     {"dns", "--zone"},
		`city new a\ b`:                  {"city", "new", "a b"},
		`city new x --name "say \"hi\""`: {"city", "new", "x", "--name", `say "hi"`},
		``:                               nil,
	}
	for in, want := range cases {
		got, err := SplitLine(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("SplitLine(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := SplitLine(`city new "x`); err == nil {
		t.Error("an open quote is an error")
	}
}

func TestWebAllowed(t *testing.T) {
	ro := &webServer{}
	rw := &webServer{allowWrite: true}
	for _, line := range []string{"", "city ls", "city new tokyo --name x", "plan tokyo", "up tokyo", "status --json", "node show sg1", "help"} {
		args, _ := SplitLine(line)
		if err := allowedErr(ro, ro.operator(), args); err != nil {
			t.Errorf("%q refused: %v", line, err)
		}
	}
	refused := map[string]string{
		"up tokyo --write":     "operator's terminal",
		"ssh tokyo":            "operator's terminal",
		"sunset lanna --write": "operator's terminal",
		"init x --domain y":    "operator's terminal",
		"web":                  "operator's terminal",
		"-C /etc check":        "-C is not available",
		"city new x --write":   "read only",
		"gen --write":          "read only",
		"bogus":                "unknown command",
		"doctor":               "operator's terminal",
	}
	for line, why := range refused {
		args, _ := SplitLine(line)
		if err := allowedErr(ro, ro.operator(), args); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v, want %q", line, err, why)
		}
	}
	for _, line := range []string{"city new x --write", "city found tokyo --write", "gen --write"} {
		args, _ := SplitLine(line)
		if err := allowedErr(rw, rw.operator(), args); err != nil {
			t.Errorf("%q with --allow-write: %v", line, err)
		}
	}
	args, _ := SplitLine("up --write")
	if err := allowedErr(rw, rw.operator(), args); err == nil {
		t.Error("up --write from the page")
	}
}

func TestWebServer(t *testing.T) {
	e := newEnv(t)
	parent := &Ctx{HTTP: http.DefaultClient, Home: e.home, User: "bob"}
	s := &webServer{root: e.dir, token: "secret", allowWrite: true, parent: parent}
	srv := httptest.NewServer(s.handler())
	defer srv.Close()

	do := func(method, path, token string, body any) (int, []byte) {
		t.Helper()
		var b bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&b).Encode(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, &b)
		if token != "" {
			req.Header.Set("X-CClan-Token", token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out bytes.Buffer
		_, _ = out.ReadFrom(resp.Body)
		return resp.StatusCode, out.Bytes()
	}

	code, page := do("GET", "/", "", nil)
	if code != 200 || !bytes.Contains(page, []byte("Design a community")) {
		t.Fatalf("page: %d", code)
	}
	if code, _ := do("GET", "/api/info", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("info without token: %d", code)
	}
	if code, _ := do("GET", "/api/info", "wrong", nil); code != http.StatusUnauthorized {
		t.Fatalf("info with a wrong token: %d", code)
	}
	code, body := do("GET", "/api/info", "secret", nil)
	var info webInfo
	if err := json.Unmarshal(body, &info); code != 200 || err != nil {
		t.Fatalf("info: %d %v %s", code, err, body)
	}
	if info.Federation != "zuzalu" || !info.Write || len(info.Nodes) != 1 || info.Nodes[0].Name != "sg1" ||
		!reflect.DeepEqual(info.AppServices["tape"], []string{"stt"}) || len(info.Services) != 7 {
		t.Fatalf("info = %+v", info)
	}

	run := func(line string) webResult {
		t.Helper()
		code, body := do("POST", "/api/run", "secret", webRun{Line: line})
		var r webResult
		if err := json.Unmarshal(body, &r); code != 200 || err != nil {
			t.Fatalf("run %q: %d %v", line, code, err)
		}
		return r
	}
	if r := run("city ls"); r.Code != 0 || !strings.Contains(r.Out, "tokyo") || !strings.Contains(r.Out, "\x1b[") {
		t.Fatalf("city ls: %+v", r)
	}
	r := run(`city new berlin --name "Zuzalu Berlin" --coordinator did:zu:ewvi7nxzyoun6zhxrhs64oiz --admit open --write`)
	if r.Code != 0 {
		t.Fatalf("city new: %s", r.Out)
	}
	data, err := os.ReadFile(filepath.Join(e.dir, "cities", "berlin.toml"))
	if err != nil || !strings.Contains(string(data), `admit = "open"`) {
		t.Fatalf("berlin.toml: %v\n%s", err, data)
	}
	if r := run("up --write"); r.Code != 2 || !strings.Contains(r.Out, "operator's terminal") {
		t.Fatalf("up --write: %+v", r)
	}
	// up without --write is a plan; it only reads git, and clan never runs.
	if r := run("up berlin"); r.Code != 0 || !strings.Contains(r.Out, "clan machines update") {
		t.Fatalf("up berlin: %+v", r)
	}
}

func allowedErr(s *webServer, who *webCaller, args []string) error {
	_, err := s.allowed(who, args)
	return err
}

func TestWebGrants(t *testing.T) {
	s := &webServer{allowWrite: true}
	tokyo := &webCaller{Role: roleCoordinator, City: "tokyo"}
	for _, line := range []string{"", "help", "city ls", "registry", "city show tokyo", "plan tokyo", "up tokyo", "status tokyo", "dns tokyo --zone",
		"city coordinator tokyo did:zu:ewvi7nxzyoun6zhxrhs64oiz --write"} {
		args, _ := SplitLine(line)
		if err := allowedErr(s, tokyo, args); err != nil {
			t.Errorf("%q refused for tokyo: %v", line, err)
		}
	}
	refused := map[string]string{
		"city show lanna":  "reaches (tokyo) only",
		"plan":             "reaches (tokyo) only",
		"up tokyo lanna":   "reaches (tokyo) only",
		"status":           "reaches (tokyo) only",
		"node ls":          "for operators",
		"check":            "for operators",
		"city new x":       "for operators",
		"gen --write":      "for operators",
		"up tokyo --write": "operator's terminal",
		"city coordinator lanna did:zu:ewvi7nxzyoun6zhxrhs64oiz --write": "(tokyo) only",
	}
	for line, why := range refused {
		args, _ := SplitLine(line)
		if err := allowedErr(s, tokyo, args); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v, want %q", line, err, why)
		}
	}
	// With deploys allowed, `up --write` points at the Deploy button.
	d := &webServer{allowDeploy: true}
	args, _ := SplitLine("up tokyo --write")
	if err := allowedErr(d, d.operator(), args); err == nil || !strings.Contains(err.Error(), "Deploy button") {
		t.Errorf("up --write with deploys: %v", err)
	}

	e := newEnv(t)
	c := &Ctx{UI: ui.New(&bytes.Buffer{}, &bytes.Buffer{}), Dir: e.dir}
	gs, err := parseGrants(c, "tokyo:deploy, lanna")
	if err != nil || len(gs) != 2 || !gs[0].deploy || gs[1].deploy || gs[0].token == gs[1].token || len(gs[0].token) != 32 {
		t.Fatalf("grants: %v %+v", err, gs)
	}
	for v, why := range map[string]string{"berlin": "not a city", "tokyo:admin": ":deploy", "tokyo,tokyo": "twice"} {
		if _, err := parseGrants(c, v); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("--grant %s: %v", v, err)
		}
	}
}

func TestWebDeploy(t *testing.T) {
	e := newEnv(t)
	repo, err := spec.Load(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	// clan vars has every city's keys already: nothing would ask a person.
	for _, city := range repo.Active() {
		if city.Node != nil && city.Node.Host() != nil {
			if err := os.MkdirAll(filepath.Join(e.dir, "vars", "per-machine", city.Node.Host().ID, "pol-"+city.Name+"-keys"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	var log bytes.Buffer
	parent := &Ctx{UI: ui.New(&log, &log), HTTP: http.DefaultClient, Home: e.home, User: "bob", Runner: e.runner, Context: context.Background()}
	s := &webServer{root: e.dir, token: "op", allowDeploy: true, parent: parent, grants: []*webCaller{
		{Role: roleCoordinator, City: "tokyo", deploy: true, token: "tk"},
		{Role: roleCoordinator, City: "lanna", token: "ln"},
	}}
	srv := httptest.NewServer(s.handler())
	defer srv.Close()
	do := func(method, path, token string, body any, into any) int {
		t.Helper()
		var b bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&b).Encode(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, &b)
		req.Header.Set("X-CClan-Token", token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if into != nil {
			_ = json.NewDecoder(resp.Body).Decode(into)
		}
		return resp.StatusCode
	}
	plan := func(token, city string) *webOffer {
		t.Helper()
		var r webResult
		if code := do("POST", "/api/run", token, webRun{Line: "up " + city}, &r); code != 200 || r.Code != 0 {
			t.Fatalf("up %s: %d %+v", city, code, r)
		}
		return r.Deploy
	}

	var info webInfo
	if do("GET", "/api/info", "tk", nil, &info); info.Role != roleCoordinator || info.City != "tokyo" || !info.Deploy {
		t.Fatalf("tokyo's info: %+v", info)
	}
	if do("GET", "/api/info", "ln", nil, &info); info.Deploy {
		t.Fatal("lanna's grant has no deploys")
	}

	off := plan("tk", "tokyo")
	if off == nil || off.Plan == "" || off.Blocked != "" || len(off.Steps) == 0 {
		t.Fatalf("offer: %+v", off)
	}
	if plan("ln", "lanna") != nil {
		t.Fatal("an offer to a grant without deploys")
	}
	var msg map[string]string
	if code := do("POST", "/api/deploy", "tk", webDeployReq{City: "lanna", Plan: off.Plan}, &msg); code != http.StatusForbidden || !strings.Contains(msg["error"], "(tokyo) only") {
		t.Fatalf("tokyo deploys lanna: %d %v", code, msg)
	}
	if code := do("POST", "/api/deploy", "ln", webDeployReq{City: "lanna", Plan: "x"}, &msg); code != http.StatusForbidden || !strings.Contains(msg["error"], "lanna:deploy") {
		t.Fatalf("lanna without :deploy: %d %v", code, msg)
	}
	if code := do("POST", "/api/deploy", "tk", webDeployReq{City: "tokyo", Plan: "0000"}, &msg); code != http.StatusConflict || !strings.Contains(msg["error"], "plan changed") {
		t.Fatalf("another plan: %d %v", code, msg)
	}
	// A city file edited after the plan was shown: the plan is not the same.
	f := filepath.Join(e.dir, "cities", "tokyo.toml")
	data, _ := os.ReadFile(f)
	_ = os.WriteFile(f, append(data, []byte("# edited\n")...), 0o644)
	if code := do("POST", "/api/deploy", "tk", webDeployReq{City: "tokyo", Plan: off.Plan}, &msg); code != http.StatusConflict {
		t.Fatalf("edited after the plan: %d %v", code, msg)
	}
	if len(e.runner.Ran) != 0 {
		t.Fatalf("ran before a deploy: %v", e.runner.Ran)
	}

	off = plan("tk", "tokyo")
	var job webJobState
	if code := do("POST", "/api/deploy", "tk", webDeployReq{City: "tokyo", Plan: off.Plan}, &job); code != 200 || job.ID == "" {
		t.Fatalf("deploy: %d %+v", code, job)
	}
	var out strings.Builder
	for i := 0; i < 500 && !job.Done; i++ {
		time.Sleep(10 * time.Millisecond)
		from := job.Next
		do("GET", "/api/jobs/"+job.ID+"?from="+strconv.Itoa(from), "tk", nil, &job)
		out.WriteString(job.Out)
	}
	if !job.Done || job.Code != 0 {
		t.Fatalf("job: %+v\n%s", job, out.String())
	}
	mustContain(t, out.String(), "clan machines update")
	ran := strings.Join(e.runner.Ran, "\n")
	mustContain(t, ran, "clan vars generate", "clan machines update")
	if code := do("GET", "/api/jobs/"+job.ID, "ln", nil, nil); code != http.StatusNotFound {
		t.Fatalf("lanna reads tokyo's deploy: %d", code)
	}
	mustContain(t, log.String(), "coordinators of (tokyo): deploy of (tokyo) started", "finished with exit 0", "refused: the plan changed")

	// Keys clan vars still has to ask for: no Deploy button, and no deploy.
	if err := os.RemoveAll(filepath.Join(e.dir, "vars", "per-machine", repo.City("tokyo").Node.Host().ID, "pol-tokyo-keys")); err != nil {
		t.Fatal(err)
	}
	if off := plan("op", "tokyo"); off == nil || off.Plan != "" || !strings.Contains(off.Blocked, "clan vars") {
		t.Fatalf("blocked offer: %+v", off)
	}

	// Without --allow-deploy nobody deploys.
	s.allowDeploy = false
	if code := do("POST", "/api/deploy", "op", webDeployReq{City: "tokyo", Plan: "x"}, &msg); code != http.StatusForbidden || !strings.Contains(msg["error"], "--allow-deploy") {
		t.Fatalf("without --allow-deploy: %d %v", code, msg)
	}
}
