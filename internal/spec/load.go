package spec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kurtpan666/cclan/internal/toml"
)

// FederationFile is the file that marks the root of a federation repo.
const FederationFile = "cclan.toml"

// CitiesDir holds one file per city.
const CitiesDir = "cities"

// Problem is one thing wrong with the specs, located in a file.
type Problem struct {
	File string
	Line int
	Msg  string
}

func (p Problem) String() string {
	switch {
	case p.File == "":
		return p.Msg
	case p.Line > 0:
		return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Msg)
	}
	return p.File + ": " + p.Msg
}

// Problems is every problem found; it is an error when non-empty.
type Problems []Problem

func (ps Problems) Error() string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.String()
	}
	return strings.Join(out, "\n")
}

func (ps *Problems) add(file string, line int, format string, a ...any) {
	*ps = append(*ps, Problem{File: file, Line: line, Msg: fmt.Sprintf(format, a...)})
}

// ErrNotFound means no cclan.toml was found walking up from a directory.
var ErrNotFound = errors.New("no cclan.toml found here or in any parent directory, run `cclan init` first")

// Find walks up from dir to the directory holding cclan.toml.
func Find(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(abs, FederationFile)); err == nil {
			return abs, nil
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return "", ErrNotFound
		}
		abs = parent
	}
}

// Load reads cclan.toml and cities/*.toml under root and validates them.
// The repo is returned even when problems are found, so callers can still
// show what was understood; problems come back as a Problems error.
func Load(root string) (*Repo, error) { return LoadWith(root, nil) }

// LoadWith is Load with some files replaced or added before validation, keyed
// by repo-relative path ("cities/lanna.toml"). Commands use it to check a
// change before writing it.
func LoadWith(root string, overlay map[string][]byte) (*Repo, error) {
	var probs Problems
	repo := &Repo{Root: root}
	read := func(rel string) ([]byte, error) {
		if b, ok := overlay[rel]; ok {
			return b, nil
		}
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	}

	data, err := read(FederationFile)
	if err != nil {
		return nil, err
	}
	fed := parseFederation(FederationFile, data, &probs)
	repo.Federation = fed

	names := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(root, CitiesDir, "*.toml"))
	for _, f := range files {
		names[filepath.ToSlash(filepath.Join(CitiesDir, filepath.Base(f)))] = true
	}
	for rel := range overlay {
		if strings.HasPrefix(rel, CitiesDir+"/") && strings.HasSuffix(rel, ".toml") {
			names[rel] = true
		}
	}
	for _, rel := range sortedKeys(names) {
		data, err := read(rel)
		if err != nil {
			probs.add(rel, 0, "%v", err)
			continue
		}
		if c := parseCity(rel, data, fed, &probs); c != nil {
			repo.Cities = append(repo.Cities, c)
		}
	}
	sort.Slice(repo.Cities, func(i, j int) bool { return repo.Cities[i].Name < repo.Cities[j].Name })

	if fed != nil {
		validate(repo, &probs)
	}
	if len(probs) > 0 {
		return repo, probs
	}
	return repo, nil
}

// ParseFederation decodes a federation file on its own (used by tests and init).
func ParseFederation(file string, data []byte) (*Federation, error) {
	var probs Problems
	f := parseFederation(file, data, &probs)
	if len(probs) > 0 {
		return f, probs
	}
	return f, nil
}

func parseFederation(file string, data []byte, probs *Problems) *Federation {
	doc, err := toml.Parse(file, data)
	if err != nil {
		addParseError(probs, file, err)
		return nil
	}
	r := &reader{doc: doc, probs: probs}
	root := r.root()
	checkVersion(root)

	fed := &Federation{File: file}
	f := root.child("federation")
	if f == nil {
		root.addf("", "missing [federation] table")
		f = r.empty("federation")
	}
	fed.Name = f.str("name", "")
	fed.Display = f.str("display", fed.Name)
	fed.Domain = f.str("domain", "")
	fed.InfraDomain = f.str("infra_domain", "")
	if fed.InfraDomain == "" && fed.Domain != "" {
		fed.InfraDomain = "infra." + fed.Domain
	}
	fed.Summary = f.str("summary", "")
	fed.ACMEEmail = f.str("acme_email", "")
	if fed.ACMEEmail == "" && fed.Domain != "" {
		fed.ACMEEmail = "hostmaster@" + fed.Domain
	}
	switch {
	case fed.Name == "":
		f.addf("name", "federation.name is required")
	case !ValidName(fed.Name):
		f.addf("name", "federation.name (%s) must be lowercase letters, digits and dashes", fed.Name)
	}
	switch {
	case fed.Domain == "":
		f.addf("domain", "federation.domain is required")
	case !ValidDomain(fed.Domain):
		f.addf("domain", "federation.domain (%s) is not a valid domain", fed.Domain)
	}
	if fed.InfraDomain != "" && !ValidDomain(fed.InfraDomain) {
		f.addf("infra_domain", "federation.infra_domain (%s) is not a valid domain", fed.InfraDomain)
	}
	if fed.ACMEEmail != "" && !strings.Contains(fed.ACMEEmail, "@") {
		f.addf("acme_email", "federation.acme_email (%s) is not an email address", fed.ACMEEmail)
	}
	fed.Lines = Lines{"federation": f.line(""), "name": f.line("name"), "domain": f.line("domain")}
	f.done()

	id := root.child("identity")
	if id == nil {
		id = r.empty("identity")
	}
	fed.Identity = Identity{
		DIDMethod:        id.str("did_method", "plc"),
		PLC:              id.str("plc", "https://plc.directory"),
		AppView:          id.str("appview", "https://api.bsky.app"),
		AppViewDID:       id.str("appview_did", "did:web:api.bsky.app"),
		ReportService:    id.str("report_service", "https://mod.bsky.app"),
		ReportServiceDID: id.str("report_service_did", "did:plc:ar7c4by46qjdydhdevvrndac"),
		Crawlers:         id.strList("crawlers", []string{"https://bsky.network"}),
	}
	if !ValidName(fed.Identity.DIDMethod) {
		id.addf("did_method", "identity.did_method (%s) must be a method name like plc or zu", fed.Identity.DIDMethod)
	}
	for _, k := range []string{"plc", "appview", "report_service"} {
		if u := map[string]string{"plc": fed.Identity.PLC, "appview": fed.Identity.AppView, "report_service": fed.Identity.ReportService}[k]; !validURL(u) {
			id.addf(k, "identity.%s (%s) must be an http(s) URL", k, u)
		}
	}
	for _, u := range fed.Identity.Crawlers {
		if !validURL(u) {
			id.addf("crawlers", "identity.crawlers: (%s) must be an http(s) URL", u)
		}
	}
	for _, k := range []string{"appview_did", "report_service_did"} {
		if d := map[string]string{"appview_did": fed.Identity.AppViewDID, "report_service_did": fed.Identity.ReportServiceDID}[k]; !strings.HasPrefix(d, "did:") {
			id.addf(k, "identity.%s (%s) must be a DID", k, d)
		}
	}
	id.done()

	sec := root.child("secrets")
	if sec == nil {
		sec = r.empty("secrets")
	}
	fed.Secrets.Store = sec.str("store", "age")
	if fed.Secrets.Store != "age" && fed.Secrets.Store != "sops" {
		sec.addf("store", "secrets.store (%s) must be age or sops", fed.Secrets.Store)
	}
	sec.done()

	for _, p := range root.children("operators") {
		fed.Operators = append(fed.Operators, readPerson(p))
	}
	if len(fed.Operators) == 0 {
		root.addf("", "at least one [[operators]] entry is required, otherwise nobody can deploy or decrypt anything")
	}

	fed.Commons = Owner{Kind: KindCommons, Name: fed.Name, File: file, Domain: fed.Domain}
	if c := root.child("commons"); c != nil {
		readOwner(c, &fed.Commons, fed.Name)
		c.done()
	}
	root.done()
	return fed
}

func parseCity(file string, data []byte, fed *Federation, probs *Problems) *City {
	doc, err := toml.Parse(file, data)
	if err != nil {
		addParseError(probs, file, err)
		return nil
	}
	r := &reader{doc: doc, probs: probs}
	root := r.root()
	checkVersion(root)

	city := &City{}
	c := root.child("city")
	if c == nil {
		root.addf("", "missing [city] table")
		c = r.empty("city")
	}
	base := strings.TrimSuffix(filepath.Base(file), ".toml")
	city.Name = c.str("name", base)
	if city.Name != base {
		c.addf("name", "city.name (%s) must match the file name (%s.toml)", city.Name, base)
	}
	switch {
	case !ValidName(city.Name):
		c.addf("name", "city name (%s) must be lowercase letters, digits and dashes", city.Name)
	case reservedNames[city.Name] || (fed != nil && city.Name == fed.Name):
		c.addf("name", "city name (%s) is reserved", city.Name)
	}
	city.Display = c.str("display", city.Name)
	city.Summary = c.str("summary", "")
	city.Domain = c.str("domain", "")
	switch {
	case city.Domain == "":
		c.addf("domain", "city.domain is required")
	case !ValidDomain(city.Domain):
		c.addf("domain", "city.domain (%s) is not a valid domain", city.Domain)
	}
	city.Kind = c.str("kind", CityPermanent)
	if city.Kind != CityPermanent && city.Kind != CityPopup {
		c.addf("kind", "city.kind (%s) must be permanent or popup", city.Kind)
	}
	city.Status = c.str("status", StatusActive)
	if city.Status != StatusActive && city.Status != StatusArchived {
		c.addf("status", "city.status (%s) must be active or archived", city.Status)
	}
	city.Timezone = c.str("timezone", "UTC")
	if _, err := time.LoadLocation(city.Timezone); err != nil {
		c.addf("timezone", "city.timezone (%s) is not an IANA time zone", city.Timezone)
	}
	city.Location = c.str("location", "")
	city.Locales = c.strList("locales", []string{"en"})
	for _, l := range city.Locales {
		if !reLocale.MatchString(l) {
			c.addf("locales", "city.locales: (%s) is not a language tag", l)
		}
	}
	city.Lines = Lines{"city": c.line(""), "domain": c.line("domain"), "window": c.line("window")}
	if w := c.child("window"); w != nil {
		if s := w.str("opens", ""); s != "" {
			d, err := ParseDate(s)
			if err != nil {
				w.addf("opens", "window.opens: %v", err)
			}
			city.Opens = d
		}
		if s := w.str("closes", ""); s != "" {
			d, err := ParseDate(s)
			if err != nil {
				w.addf("closes", "window.closes: %v", err)
			}
			city.Closes = d
		}
		switch {
		case city.Kind != CityPopup:
			w.addf("", "only popup cities have a window, set kind = \"popup\" or remove [city.window]")
		case city.Opens == nil || city.Closes == nil:
			w.addf("", "a popup city needs both window.opens and window.closes")
		case city.Closes.Before(city.Opens.Time):
			w.addf("closes", "window.closes (%s) is before window.opens (%s)", city.Closes, city.Opens)
		}
		w.done()
	} else if city.Kind == CityPopup {
		c.addf("kind", "a popup city needs [city.window] with opens and closes")
	}
	c.done()

	city.Owner.Kind = KindCity
	city.Owner.File = file
	for _, p := range root.children("stewards") {
		city.Stewards = append(city.Stewards, readPerson(p))
	}
	readOwner(root, &city.Owner, city.Name)
	root.done()
	return city
}

func checkVersion(root *obj) {
	if v := root.integer("version", Version); v != Version {
		root.addf("version", "spec version %d is not supported by this cclan (wants %d)", v, Version)
	}
}

func addParseError(probs *Problems, file string, err error) {
	var te *toml.Error
	if errors.As(err, &te) {
		probs.add(te.File, te.Line, "%s", te.Msg)
		return
	}
	probs.add(file, 0, "%v", err)
}

func readPerson(p *obj) Person {
	person := Person{
		Name:  p.str("name", ""),
		SSH:   p.str("ssh", ""),
		Age:   p.str("age", ""),
		Email: p.str("email", ""),
		Line:  p.line(""),
	}
	p.done()
	return person
}

// readOwner reads [machines.*] and [blocks.*] from t into o.
func readOwner(t *obj, o *Owner, prefix string) {
	if ms := t.child("machines"); ms != nil {
		for _, name := range ms.keys() {
			mt := ms.child(name)
			if mt == nil {
				continue
			}
			m := &Machine{
				Name:      name,
				ID:        prefix + "-" + name,
				Host:      mt.str("host", ""),
				IPv6:      mt.str("ipv6", ""),
				User:      mt.str("user", "root"),
				Port:      mt.integer("port", 22),
				System:    mt.str("system", "x86_64-linux"),
				Provider:  mt.str("provider", ""),
				Region:    mt.str("region", ""),
				Disk:      mt.str("disk", ""),
				BuildHost: mt.str("build_host", ""),
				Tags:      mt.strList("tags", nil),
				Line:      mt.line(""),
			}
			o.Machines = append(o.Machines, m)
			mt.done()
		}
		ms.done()
	}
	b := t.child("blocks")
	if b == nil {
		return
	}
	defaultMachine := ""
	if len(o.Machines) == 1 {
		defaultMachine = o.Machines[0].Name
	}
	city := o.Kind == KindCity

	if x := b.child("pds"); x != nil {
		if !city {
			x.addf("", "the pds block belongs to a city; citizens live on their city's PDS")
		}
		o.Blocks.PDS = &PDS{
			Machine:     x.str("machine", defaultMachine),
			Hostname:    x.str("hostname", "pol."+o.Domain),
			Handles:     x.strList("handles", []string{"." + o.Domain}),
			Invites:     x.str("invites", "required"),
			Contact:     x.str("contact", ""),
			Port:        x.integer("port", 3000),
			BlobLimitMB: x.integer("blob_limit_mb", 0),
			Line:        x.line(""),
		}
		x.done()
	}
	if x := b.child("portal"); x != nil {
		o.Blocks.Portal = &Portal{
			Machine:  x.str("machine", defaultMachine),
			Hostname: x.str("hostname", o.Domain),
			Root:     x.str("root", ""),
			Redirect: x.str("redirect", ""),
			Line:     x.line(""),
		}
		x.done()
	}
	if x := b.child("plc"); x != nil {
		if city {
			x.addf("", "plc is a federation service, declare it under [commons.blocks.plc] in cclan.toml")
		}
		o.Blocks.PLC = &PLC{
			Machine:  x.str("machine", defaultMachine),
			Hostname: x.str("hostname", "plc."+o.Domain),
			Image:    x.str("image", ""),
			Port:     x.integer("port", 2582),
			Line:     x.line(""),
		}
		x.done()
	}
	if x := b.child("backup"); x != nil {
		bk := &Backup{
			Enable:  x.boolean("enable", true),
			StartAt: x.str("start_at", "*-*-* 03:00:00"),
			Line:    x.line(""),
		}
		if city {
			if x.has("machine") {
				x.addf("machine", "cities do not host the vault; backups go to the commons vault")
			}
		} else {
			bk.Machine = x.str("machine", defaultMachine)
		}
		o.Blocks.Backup = bk
		x.done()
	}
	if x := b.child("monitoring"); x != nil {
		if city {
			x.addf("", "monitoring is a federation service, declare it under [commons.blocks.monitoring]")
		}
		o.Blocks.Monitoring = &Monitoring{
			Machine: x.str("machine", defaultMachine),
			Grafana: x.boolean("grafana", true),
			Line:    x.line(""),
		}
		x.done()
	}
	if x := b.child("mesh"); x != nil {
		if city {
			x.addf("", "the mesh is a federation service, declare it under [commons.blocks.mesh]")
		}
		var hosts []string
		for _, m := range o.Machines {
			if m.Host != "" {
				hosts = append(hosts, m.Name)
			}
		}
		o.Blocks.Mesh = &Mesh{
			Controllers: x.strList("controllers", hosts),
			Port:        x.integer("port", 51820),
			Line:        x.line(""),
		}
		x.done()
	}
	if apps := b.child("app"); apps != nil {
		for _, name := range apps.keys() {
			x := apps.child(name)
			if x == nil {
				continue
			}
			o.Blocks.Apps = append(o.Blocks.Apps, &App{
				Name:     name,
				Machine:  x.str("machine", defaultMachine),
				Image:    x.str("image", ""),
				Port:     x.integer("port", 0),
				Hostname: x.str("hostname", ""),
				Health:   x.str("health", "/"),
				Env:      x.strMap("env"),
				Secrets:  x.strList("secrets", nil),
				Prompts:  x.strList("prompts", nil),
				Volumes:  x.strList("volumes", nil),
				Postgres: x.boolean("postgres", false),
				PGScheme: x.str("postgres_scheme", "postgresql"),
				Cmd:      x.strList("cmd", nil),
				Line:     x.line(""),
			})
			x.done()
		}
		apps.done()
	}
	b.done()
}

// reader walks a decoded document, recording problems with their lines and
// noticing keys nobody asked for.
type reader struct {
	doc   *toml.Doc
	probs *Problems
}

func (r *reader) root() *obj { return &obj{r: r, m: r.doc.Root, used: map[string]bool{}} }

// empty stands in for a missing optional table so defaults still apply.
func (r *reader) empty(name string) *obj {
	return &obj{r: r, path: []string{name}, m: map[string]any{}, used: map[string]bool{}}
}

type obj struct {
	r    *reader
	path []string
	m    map[string]any
	used map[string]bool
}

func (o *obj) name(key string) string {
	parts := append(append([]string{}, o.path...), key)
	var out []string
	for _, p := range parts {
		if p == "" {
			continue
		}
		if isIndex(p) && len(out) > 0 {
			out[len(out)-1] += "[" + p + "]"
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, ".")
}

func isIndex(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func (o *obj) line(key string) int {
	if key == "" {
		return o.r.doc.Line(o.path...)
	}
	if l := o.r.doc.Line(append(append([]string{}, o.path...), key)...); l > 0 {
		return l
	}
	return o.r.doc.Line(o.path...)
}

func (o *obj) addf(key, format string, a ...any) {
	o.r.probs.add(o.r.doc.File, o.line(key), format, a...)
}

func (o *obj) has(key string) bool {
	_, ok := o.m[key]
	return ok
}

func (o *obj) get(key string) (any, bool) {
	o.used[key] = true
	v, ok := o.m[key]
	return v, ok
}

func (o *obj) str(key, def string) string {
	v, ok := o.get(key)
	if !ok {
		return def
	}
	s, ok := v.(string)
	if !ok {
		o.addf(key, "%s must be a string", o.name(key))
		return def
	}
	return strings.TrimSpace(s)
}

func (o *obj) strList(key string, def []string) []string {
	v, ok := o.get(key)
	if !ok {
		return def
	}
	arr, ok := v.([]any)
	if !ok {
		o.addf(key, "%s must be a list of strings", o.name(key))
		return def
	}
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		s, ok := x.(string)
		if !ok {
			o.addf(key, "%s must be a list of strings", o.name(key))
			return def
		}
		out = append(out, strings.TrimSpace(s))
	}
	return out
}

func (o *obj) integer(key string, def int) int {
	v, ok := o.get(key)
	if !ok {
		return def
	}
	n, ok := v.(int64)
	if !ok {
		o.addf(key, "%s must be an integer", o.name(key))
		return def
	}
	return int(n)
}

func (o *obj) boolean(key string, def bool) bool {
	v, ok := o.get(key)
	if !ok {
		return def
	}
	b, ok := v.(bool)
	if !ok {
		o.addf(key, "%s must be true or false", o.name(key))
		return def
	}
	return b
}

func (o *obj) child(key string) *obj {
	v, ok := o.get(key)
	if !ok {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		o.addf(key, "%s must be a table", o.name(key))
		return nil
	}
	return &obj{r: o.r, path: append(append([]string{}, o.path...), key), m: m, used: map[string]bool{}}
}

func (o *obj) children(key string) []*obj {
	v, ok := o.get(key)
	if !ok {
		return nil
	}
	arr, ok := v.([]any)
	if !ok {
		o.addf(key, "%s must be an array of tables, write [[%s]]", o.name(key), o.name(key))
		return nil
	}
	var out []*obj
	for i, x := range arr {
		m, ok := x.(map[string]any)
		if !ok {
			o.addf(key, "%s must be an array of tables, write [[%s]]", o.name(key), o.name(key))
			return nil
		}
		p := append(append([]string{}, o.path...), key, fmt.Sprint(i))
		out = append(out, &obj{r: o.r, path: p, m: m, used: map[string]bool{}})
	}
	return out
}

func (o *obj) strMap(key string) map[string]string {
	c := o.child(key)
	if c == nil {
		return nil
	}
	out := map[string]string{}
	for _, k := range c.keys() {
		out[k] = c.str(k, "")
	}
	c.done()
	return out
}

func (o *obj) keys() []string { return sortedKeys(o.m) }

// done reports keys that were never read, suggesting the closest known key.
func (o *obj) done() {
	for _, k := range o.keys() {
		if o.used[k] {
			continue
		}
		msg := fmt.Sprintf("unknown key %s", o.name(k))
		if s := closest(k, o.used); s != "" {
			msg += fmt.Sprintf(", did you mean %s?", o.name(s))
		}
		o.r.probs.add(o.r.doc.File, o.line(k), "%s", msg)
	}
}

func closest(k string, known map[string]bool) string {
	best, bestD := "", 3
	for _, c := range sortedKeys(known) {
		if d := distance(k, c); d < bestD {
			best, bestD = c, d
		}
	}
	return best
}

// distance is the Levenshtein distance between a and b.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
