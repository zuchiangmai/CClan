package probe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kurtpan666/cclan/internal/spec"
)

func TestCheck(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/xrpc/_health":
			w.Write([]byte(`{"version":"0.4"}`))
		case "/moved":
			http.Redirect(w, r, "https://elsewhere.example/", http.StatusFound)
		default:
			http.Error(w, "nope", http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	eps := []Endpoint{
		{"4seas", "pds", srv.URL + "/xrpc/_health"},
		{"4seas", "portal", srv.URL + "/moved"},
		{"4seas", "app cas", srv.URL + "/healthz"},
		{"4seas", "app gone", "https://127.0.0.1:1/"},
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
	if len(all) != 8 {
		t.Fatalf("endpoints = %d: %v", len(all), all)
	}
	only := Endpoints(repo, map[string]bool{"4seas": true})
	if len(only) != 3 || only[1].URL != "https://pol.4seas.xyz/xrpc/_health" || only[2].URL != "https://cas.4seas.xyz/healthz" {
		t.Fatalf("4seas endpoints = %v", only)
	}
}
