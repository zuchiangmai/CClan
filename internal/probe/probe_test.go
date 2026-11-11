package probe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zuchiangmai/cclan/internal/spec"
)

func TestCheck(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_node":
			w.Write([]byte(`{"code":"2d6d449dd95897ea","keep":true}`))
		case "/moved":
			http.Redirect(w, r, "https://elsewhere.example/", http.StatusFound)
		default:
			http.Error(w, "nope", http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	eps := []Endpoint{
		{"commons", "node", "sg1", "node", srv.URL + "/_node"},
		{"commons", "portal", "portal", "portal", srv.URL + "/moved"},
		{"tokyo", "app", "cas", "app cas", srv.URL + "/healthz"},
		{"tokyo", "app", "gone", "app gone", "https://127.0.0.1:1/"},
	}
	res := Check(context.Background(), srv.Client(), eps)
	want := []string{"ok", "ok", "fail", "fail"}
	for i, r := range res {
		if r.Status != want[i] {
			t.Errorf("%s: %s (%s), want %s", r.What, r.Status, r.Detail, want[i])
		}
	}
	if res[1].Code != http.StatusFound {
		t.Errorf("redirects are not followed, got %d", res[1].Code)
	}
	if !strings.Contains(string(res[0].Body), "2d6d449d") {
		t.Errorf("body = %q", res[0].Body)
	}
	if days, ok := res[0].TLSDays(time.Now()); !ok || days < 1 {
		t.Errorf("tls days = %d, %v", days, ok)
	}
	if res[2].Detail != "502 Bad Gateway" {
		t.Errorf("detail = %q", res[2].Detail)
	}
	if strings.Contains(res[3].Detail, "Get \"") {
		t.Errorf("detail not shortened: %q", res[3].Detail)
	}
}

func TestEndpoints(t *testing.T) {
	repo, err := spec.Load("../../examples/zuzalu")
	if err != nil {
		t.Fatal(err)
	}
	all := Endpoints(repo, nil)
	// 2 nodes, 1 peer, chiangmai with 2 aliases, lanna, tokyo, the portal.
	if len(all) != 9 {
		t.Fatalf("endpoints = %d: %v", len(all), all)
	}
	// Selecting a city selects the shared node it lives on.
	only := Endpoints(repo, map[string]bool{"tokyo": true})
	if len(only) != 2 || only[0].URL != "https://sg1.zuzalu.ink/_node" || only[1].URL != "https://tokyo.zuzalu.ink/hub/_door" {
		t.Fatalf("tokyo endpoints = %v", only)
	}
}
