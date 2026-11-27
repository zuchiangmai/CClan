package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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
		if err := ro.allowed(args); err != nil {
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
		if err := ro.allowed(args); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v, want %q", line, err, why)
		}
	}
	for _, line := range []string{"city new x --write", "city found tokyo --write", "gen --write"} {
		args, _ := SplitLine(line)
		if err := rw.allowed(args); err != nil {
			t.Errorf("%q with --allow-write: %v", line, err)
		}
	}
	args, _ := SplitLine("up --write")
	if err := rw.allowed(args); err == nil {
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
