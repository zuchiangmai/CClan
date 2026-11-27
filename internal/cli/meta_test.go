package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// In --json mode stdout is exactly one JSON document, for every command.
func oneDoc(t *testing.T, out string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(out))
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\n%s", err, out)
	}
	if dec.More() {
		t.Fatalf("stdout holds more than one JSON document:\n%s", out)
	}
	return doc
}

func TestJSONEnvelope(t *testing.T) {
	e := newEnv(t)

	// A command with human output only: the envelope, with what it recorded.
	out, errOut, code := e.run("--json", "city", "new", "kyoto", "--name", "Kyoto", "--region", "sg")
	if code != 0 {
		t.Fatalf("%d %s", code, errOut)
	}
	doc := oneDoc(t, out)
	if doc["command"] != "city new" || doc["ok"] != true || doc["written"] != false || doc["file"] != "cities/kyoto.toml" {
		t.Fatalf("%v", doc)
	}
	if !strings.Contains(doc["content"].(string), `display = "Kyoto"`) {
		t.Fatalf("content: %v", doc["content"])
	}
	// The warning about coordinators is a JSON line on stderr.
	mustContain(t, errOut, `{"level":"warn","message":"(kyoto) has no coordinators`)

	// Usage errors: exit 2, the error in the envelope and as a JSON line.
	out, errOut, code = e.run("--json", "bogus")
	doc = oneDoc(t, out)
	if code != exitUsage || doc["exit"] != float64(exitUsage) || doc["ok"] != false || !strings.Contains(doc["error"].(string), "unknown command") {
		t.Fatalf("%d %v", code, doc)
	}
	mustContain(t, errOut, `{"level":"error"`)

	// A command with JSON of its own keeps it, and nothing else goes to stdout.
	out, _, code = e.run("--json", "check")
	if code != 0 || oneDoc(t, out)["ok"] != true {
		t.Fatalf("check: %d %s", code, out)
	}

	// up records its plan: steps, and the API keys clan vars will ask for.
	out, _, _ = e.run("--json", "up", "tokyo")
	doc = oneDoc(t, out)
	steps := doc["steps"].([]any)
	if len(steps) == 0 || doc["write"] != false {
		t.Fatalf("%v", doc)
	}
	prompts := doc["prompts"].([]any)
	first := prompts[0].(map[string]any)
	if first["generator"] == "" || first["key"] == "" || first["machine"] == "" {
		t.Fatalf("prompts: %v", prompts)
	}
	for _, p := range prompts {
		if _, ok := p.(map[string]any)["value"]; ok {
			t.Fatal("a prompt carries a value: cclan must never see keys")
		}
	}
}

func TestDescribe(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("--json")
	if code != 0 {
		t.Fatal(code)
	}
	var d rootDoc
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatal(err)
	}
	if d.ExitCodes["3"] == "" || len(d.Data) == 0 || len(d.Globals) == 0 {
		t.Fatalf("%+v", d)
	}
	var up, found *commandDoc
	for i := range d.Commands {
		switch d.Commands[i].Command {
		case "up":
			up = &d.Commands[i]
		case "city":
			for j := range d.Commands[i].Commands {
				if d.Commands[i].Commands[j].Command == "city found" {
					found = &d.Commands[i].Commands[j]
				}
			}
		}
	}
	if up == nil || !up.Write || up.Input == "" || up.Network == "" || found == nil || found.Network == "" {
		t.Fatalf("up %+v found %+v", up, found)
	}

	// One command: `cclan city found -h --json`.
	out, _, _ = e.run("city", "found", "-h", "--json")
	doc := oneDoc(t, out)
	if doc["command"] != "city found" || doc["flags"] == nil {
		t.Fatalf("%v", doc)
	}
}

func TestOffline(t *testing.T) {
	e := newEnv(t)
	_, errOut, code := e.run("--offline", "city", "found", "tokyo")
	if code != exitProblem || !strings.Contains(errOut, "offline") || len(e.sent) != 0 {
		t.Fatalf("found: %d %s, %d requests", code, errOut, len(e.sent))
	}
	_, _, code = e.run("--offline", "status", "tokyo")
	if code != exitProblem || len(e.sent) != 0 {
		t.Fatalf("status: %d, %d requests", code, len(e.sent))
	}
	// A deploy is refused before its first step, not half way.
	_, errOut, code = e.run("--offline", "up", "tokyo", "--write")
	if code != exitProblem || !strings.Contains(errOut, "nothing was run") {
		t.Fatalf("up: %d %s", code, errOut)
	}
	for _, r := range e.runner.Ran {
		if strings.HasPrefix(r, "clan ") {
			t.Fatalf("ran %s offline", r)
		}
	}
	// What needs no network still works.
	if _, errOut, code := e.run("--offline", "city", "found", "tokyo", "--did", "did:zu:ewvi7nxzyoun6zhxrhs64oiz", "--write"); code != 0 {
		t.Fatalf("found --did: %d %s", code, errOut)
	}
}

func TestNoInput(t *testing.T) {
	e := newEnv(t)
	_, errOut, code := e.run("--no-input", "up", "tokyo", "--write")
	if code != exitPerson || !strings.Contains(errOut, "clan vars would ask a person") {
		t.Fatalf("up: %d %s", code, errOut)
	}
	for _, r := range e.runner.Ran {
		if strings.HasPrefix(r, "clan ") {
			t.Fatalf("ran %s with --no-input", r)
		}
	}
	// Without --write nothing would ask: the plan is shown as usual.
	if _, _, code := e.run("--no-input", "up", "tokyo"); code != 0 {
		t.Fatalf("plan: %d", code)
	}
	if _, _, code := e.run("--no-input", "ssh", "tokyo"); code != exitPerson {
		t.Fatalf("ssh: %d", code)
	}
}
