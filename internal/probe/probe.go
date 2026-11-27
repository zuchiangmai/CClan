// Package probe looks at the federation from the outside: HTTPS endpoints
// for `cclan status` and DNS records for `cclan dns`.
package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zuchiangmai/cclan/internal/compile"
	"github.com/zuchiangmai/cclan/internal/spec"
)

// Endpoint is one public URL the federation serves.
type Endpoint struct {
	Owner string `json:"owner"`
	Kind  string `json:"kind"` // city, svc, portal, app
	Name  string `json:"name"`
	What  string `json:"what"`
	URL   string `json:"url"`
}

// Endpoints lists what `cclan status` probes for the selected owners
// ("commons" and city names); an empty selection means everything deployed.
// A city's pol host answers /.well-known/pol-city (its DID and name) on its
// domain and every alias, and /.well-known/zu-svc (the services it offers);
// the portal answers its registry.
func Endpoints(repo *spec.Repo, only map[string]bool) []Endpoint {
	var out []Endpoint
	want := func(label string) bool { return len(only) == 0 || only[label] }
	for _, c := range repo.Active() {
		if c.Node == nil || !want(c.Name) {
			continue
		}
		for i, h := range c.Hosts() {
			what := "city"
			if i > 0 {
				what = "alias"
			}
			out = append(out, Endpoint{c.Name, "city", c.Name, what, "https://" + h + "/.well-known/pol-city"})
		}
		out = append(out, Endpoint{c.Name, "svc", c.Name, "services", c.URL() + "/.well-known/zu-svc"})
	}
	owners := []*spec.Owner{&repo.Federation.Commons}
	for _, c := range repo.Active() {
		owners = append(owners, &c.Owner)
	}
	for _, o := range owners {
		label := o.Label()
		if !want(label) {
			continue
		}
		b := o.Blocks
		if p := b.Portal; p != nil {
			out = append(out, Endpoint{label, "portal", "portal", "portal", "https://" + p.Hostname + "/.well-known/cclan/registry.json"})
		}
		for _, a := range b.Apps {
			if a.Hostname != "" {
				out = append(out, Endpoint{label, "app", a.Name, "app " + a.Name, "https://" + a.Hostname + a.Health})
			}
		}
	}
	return out
}

// Result is the outcome of probing one endpoint.
type Result struct {
	Endpoint
	Status    string        `json:"status"`
	Code      int           `json:"code,omitempty"`
	Latency   time.Duration `json:"latency_ns,omitempty"`
	TLSExpiry *time.Time    `json:"tls_expiry,omitempty"`
	Detail    string        `json:"detail,omitempty"`
	// Body is the start of the answer, for the JSON endpoints of a city.
	Body []byte `json:"-"`
}

// TLSDays is the number of whole days the certificate stays valid after now.
func (r Result) TLSDays(now time.Time) (int, bool) {
	if r.TLSExpiry == nil {
		return 0, false
	}
	return int(r.TLSExpiry.Sub(now).Hours() / 24), true
}

// Check probes every endpoint concurrently. Redirects count as success and
// are not followed: a portal may redirect to a site hosted elsewhere.
func Check(ctx context.Context, client *http.Client, eps []Endpoint) []Result {
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	out := make([]Result, len(eps))
	var wg sync.WaitGroup
	for i, ep := range eps {
		wg.Add(1)
		go func(i int, ep Endpoint) {
			defer wg.Done()
			out[i] = one(ctx, &c, ep)
		}(i, ep)
	}
	wg.Wait()
	return out
}

func one(ctx context.Context, c *http.Client, ep Endpoint) Result {
	r := Result{Endpoint: ep, Status: "fail"}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep.URL, nil)
	if err != nil {
		r.Detail = err.Error()
		return r
	}
	req.Header.Set("User-Agent", "cclan-status")
	start := time.Now()
	resp, err := c.Do(req)
	r.Latency = time.Since(start)
	if err != nil {
		r.Detail = shorten(err)
		return r
	}
	defer resp.Body.Close()
	r.Code = resp.StatusCode
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		exp := resp.TLS.PeerCertificates[0].NotAfter
		r.TLSExpiry = &exp
	}
	r.Body, _ = io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if resp.StatusCode < 400 {
		r.Status = "ok"
	} else {
		r.Detail = resp.Status
	}
	return r
}

// Short keeps the part of a network error a person needs.
func Short(err error) string { return shorten(err) }

// shorten keeps the part of a network error a person needs.
func shorten(err error) string {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i >= 0 && strings.Contains(s, "Get \"") {
		s = s[i+2:]
	}
	var cert *tls.CertificateVerificationError
	if errors.As(err, &cert) {
		return "certificate: " + cert.Err.Error()
	}
	return s
}

// DNSResult compares one expected record with what resolves today.
type DNSResult struct {
	compile.Record
	Got    []string `json:"got"`
	Status string   `json:"status"`
}

// CheckDNS resolves every record. Wildcards are checked through a label
// that nobody would create by hand.
func CheckDNS(ctx context.Context, r *net.Resolver, recs []compile.Record) []DNSResult {
	out := make([]DNSResult, len(recs))
	var wg sync.WaitGroup
	for i, rec := range recs {
		wg.Add(1)
		go func(i int, rec compile.Record) {
			defer wg.Done()
			out[i] = resolve(ctx, r, rec)
		}(i, rec)
	}
	wg.Wait()
	return out
}

func resolve(ctx context.Context, r *net.Resolver, rec compile.Record) DNSResult {
	res := DNSResult{Record: rec, Status: "missing"}
	name := rec.Name
	if strings.HasPrefix(name, "*.") {
		name = "cclan-dns-check" + name[1:]
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	switch rec.Type {
	case "A", "AAAA":
		network := "ip4"
		if rec.Type == "AAAA" {
			network = "ip6"
		}
		ips, err := r.LookupIP(ctx, network, name)
		if err != nil {
			return res
		}
		for _, ip := range ips {
			res.Got = append(res.Got, ip.String())
		}
		sort.Strings(res.Got)
		res.Status = "mismatch"
		want := net.ParseIP(rec.Value)
		for _, ip := range ips {
			if ip.Equal(want) {
				res.Status = "ok"
			}
		}
	case "CNAME", "ALIAS":
		got, err := r.LookupCNAME(ctx, name)
		if err != nil {
			return res
		}
		res.Got = []string{strings.TrimSuffix(got, ".")}
		res.Status = "mismatch"
		if strings.EqualFold(strings.TrimSuffix(got, "."), rec.Value) {
			res.Status = "ok"
		} else if rec.Type == "ALIAS" {
			// An ALIAS flattens to the target's addresses.
			a, _ := r.LookupHost(ctx, name)
			b, _ := r.LookupHost(ctx, rec.Value)
			if len(a) > 0 && fmt.Sprint(sorted(a)) == fmt.Sprint(sorted(b)) {
				res.Status = "ok"
			}
		}
	}
	return res
}

func sorted(s []string) []string {
	out := append([]string{}, s...)
	sort.Strings(out)
	return out
}
