package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWebHostAllowed(t *testing.T) {
	s := &webServer{root: "/repo"}
	ok := map[string]string{
		"clan --version":             "clan --version",
		"clan machines list":         "clan machines list",
		"clan vars check zuzalu-sg1": "clan vars check zuzalu-sg1",
		"git log --oneline -n 5":     "git -C /repo --no-pager log --oneline -n 5",
		"git -C /zuzalu show HEAD:x": "git -C /repo --no-pager show HEAD:x",
		"git status":                 "git -C /repo --no-pager status",
		"nix --version":              "nix --version",
	}
	for line, want := range ok {
		f := strings.Fields(line)
		cmd, err := s.hostAllowed(webExec{Name: f[0], Args: f[1:]})
		if err != nil || cmd.String() != want {
			t.Errorf("%q = %q, %v; want %q", line, cmd.String(), err, want)
		}
	}
	refused := map[string]string{
		"clan machines update zuzalu-sg1":           "changes machines",
		"clan vars generate zuzalu-sg1":             "changes machines",
		"clan vars get zuzalu-sg1 pol-tokyo-keys":   "never pass through the page",
		"clan vars list zuzalu-sg1":                 "never pass through the page",
		"clan machines list --flake github:x/y":     "does not pass",
		"clan ssh zuzalu-sg1":                       "not run from the page",
		"git push":                                  "reads git",
		"git branch -D main":                        "reads git",
		"git log --output=/tmp/x":                   "does not pass",
		"git diff --no-index /etc/passwd /dev/null": "does not pass",
		"ssh root@203.0.113.20":                     "needs a terminal",
		"nix build":                                 "only `nix --version`",
		"sh -c id":                                  "nothing else",
	}
	for line, want := range refused {
		f := strings.Fields(line)
		if _, err := s.hostAllowed(webExec{Name: f[0], Args: f[1:]}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v; want an error with %q", line, err, want)
		}
	}
}

func TestWebSnapshotAndExec(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake clan is a shell script")
	}
	e := newEnv(t)
	// clan vars has keys for tokyo: the page sees the directory, never the key
	keys := filepath.Join(e.dir, "vars", "per-machine", "zuzalu-sg1", "pol-tokyo-keys", "DEEPSEEK_API_KEY")
	if err := os.MkdirAll(keys, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(keys, "secret"), []byte("ENC[age,very-secret]"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(e.dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.dir, ".git", "config"), []byte("[core]"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	fake := "#!/bin/sh\nprintf 'zuzalu-hub\\n'; printf 'warming up\\n' >&2; printf 'zuzalu-sg1\\n'; exit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "clan"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CCLAN_CLAN", filepath.Join(bin, "clan"))

	parent := &Ctx{HTTP: http.DefaultClient, Home: e.home, User: "bob"}
	s := &webServer{root: e.dir, token: "secret", parent: parent, grants: []*webCaller{{Role: roleCoordinator, City: "tokyo", token: "coord"}}}
	srv := httptest.NewServer(s.handler())
	defer srv.Close()
	do := func(method, path, token string, body any) (*http.Response, []byte) {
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
		return resp, out.Bytes()
	}

	// The worker is public code; the WebAssembly build is there once generated.
	resp, body := do("GET", "/app/worker.js", "", nil)
	if resp.StatusCode != 200 || !bytes.Contains(body, []byte("cclanHost")) || resp.Header.Get("ETag") == "" {
		t.Fatalf("worker.js: %d %q", resp.StatusCode, resp.Header)
	}
	if r2, _ := do("GET", "/app/worker.js", "", nil); r2.Header.Get("ETag") != resp.Header.Get("ETag") {
		t.Fatal("the ETag changes between requests")
	}
	if resp, _ := do("GET", "/app/index.html", "", nil); resp.StatusCode != 404 {
		t.Fatalf("only the listed assets are served: %d", resp.StatusCode)
	}
	if resp, _ := do("GET", "/", "", nil); !strings.Contains(resp.Header.Get("Content-Security-Policy"), "'wasm-unsafe-eval'") {
		t.Fatalf("the page may not compile cclan: %s", resp.Header.Get("Content-Security-Policy"))
	}

	// The snapshot: the operator's only, without git and without vars' contents.
	if resp, _ := do("GET", "/api/fs", "coord", nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("a coordinator got the snapshot: %d", resp.StatusCode)
	}
	resp, body = do("GET", "/api/fs", "secret", nil)
	var tree webTree
	if err := json.Unmarshal(body, &tree); resp.StatusCode != 200 || err != nil {
		t.Fatalf("fs: %d %v", resp.StatusCode, err)
	}
	if _, ok := tree.Files["cities/tokyo.toml"]; !ok || tree.Root != "/"+filepath.Base(e.dir) || tree.Rev == "" {
		t.Fatalf("tree: root %q rev %q, %d files", tree.Root, tree.Rev, len(tree.Files))
	}
	for name := range tree.Files {
		if strings.HasPrefix(name, ".git") || strings.HasPrefix(name, "vars/") {
			t.Errorf("the snapshot has %s", name)
		}
	}
	if !bytes.Contains(body, []byte(`"vars/per-machine/zuzalu-sg1/pol-tokyo-keys"`)) || bytes.Contains(body, []byte("very-secret")) {
		t.Fatalf("vars: dirs %q", tree.Dirs)
	}
	_, body = do("GET", "/api/info", "secret", nil)
	var info webInfo
	_ = json.Unmarshal(body, &info)
	if info.Rev != tree.Rev || info.Programs["clan"] == "" {
		t.Fatalf("info: rev %q, programs %v", info.Rev, info.Programs)
	}

	// exec: the listed programs stream, for the operator only.
	if resp, _ := do("POST", "/api/exec", "coord", webExec{Name: "clan", Args: []string{"machines", "list"}}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("a coordinator ran clan: %d", resp.StatusCode)
	}
	if resp, _ := do("POST", "/api/exec", "secret", webExec{Name: "clan", Args: []string{"machines", "update"}}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("clan machines update ran: %d", resp.StatusCode)
	}
	resp, body = do("POST", "/api/exec", "secret", webExec{Name: "clan", Args: []string{"machines", "list"}})
	out, errOut, code, err := scanExec(bytes.NewReader(body))
	if resp.StatusCode != 200 || err != nil || code != 0 || out != "zuzalu-hub\nzuzalu-sg1\n" || errOut != "warming up\n" {
		t.Fatalf("exec: %d %v code %d out %q err %q", resp.StatusCode, err, code, out, errOut)
	}
}
