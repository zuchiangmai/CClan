// Package scaffold writes new federations and new cities. The federation
// template is the same directory `nix flake init -t github:zuchiangmai/CClan`
// copies, embedded here so both paths produce identical repos.
package scaffold

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"text/template"
)

//go:embed all:federation
var federation embed.FS

// InitOptions personalise a new federation.
type InitOptions struct {
	Name    string
	Display string
	Domain  string
	// Operator and SSH become the first [[operators]] entry.
	Operator string
	SSH      string
	// Pol is the flake URL of the pol V0.3 source, e.g.
	// git+file:///home/me/src/pol.
	Pol string
	// Directory is the did:zu directory cities register with (default
	// https://plc.zuzalu.ink).
	Directory string
}

// Template defaults that InitFiles replaces.
var (
	reName     = regexp.MustCompile(`(?m)^name = "my-federation"$`)
	reDisplay  = regexp.MustCompile(`(?m)^display = "My Federation"$`)
	reDomain   = regexp.MustCompile(`(?m)^domain = "example.org"$`)
	reOperator = regexp.MustCompile(`(?m)^name = "me"$`)
	reSSH      = regexp.MustCompile(`(?m)^ssh = "ssh-ed25519 [^"]*replace-me"$`)
	rePol      = regexp.MustCompile(`(?m)^(\s*pol\.url = )"[^"]*";$`)
	reDir      = regexp.MustCompile(`(?m)^directory = "https://plc.zuzalu.ink"$`)
)

// PolSource is where the template's flake finds pol V0.3.
const PolSource = "github:zuchiangmai/pol"

// InitFiles returns the files of a new federation keyed by relative path.
// cclan/clan.json is the template's; callers regenerate it from cclan.toml.
func InitFiles(o InitOptions) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := fs.WalkDir(federation, "federation", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := federation.ReadFile(path)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(path, "federation/")
		if rel == "cclan.toml" {
			data = personalise(data, o)
		}
		if rel == "flake.nix" && o.Pol != "" {
			data = rePol.ReplaceAll(data, []byte("${1}"+strings.ReplaceAll(nixString(o.Pol), "$", "$$")+";"))
		}
		out[rel] = data
		return nil
	})
	return out, err
}

func personalise(data []byte, o InitOptions) []byte {
	s := string(data)
	if o.Name != "" {
		s = reName.ReplaceAllLiteralString(s, "name = "+Quote(o.Name))
	}
	display := o.Display
	if display == "" {
		display = o.Name // the placeholder would end up on the portal and in the registry
	}
	if display != "" {
		s = reDisplay.ReplaceAllLiteralString(s, "display = "+Quote(display))
	}
	if o.Domain != "" {
		s = reDomain.ReplaceAllLiteralString(s, "domain = "+Quote(o.Domain))
	}
	if o.Operator != "" {
		s = reOperator.ReplaceAllLiteralString(s, "name = "+Quote(o.Operator))
	}
	if o.SSH != "" {
		s = reSSH.ReplaceAllLiteralString(s, "ssh = "+Quote(o.SSH))
	}
	if o.Directory != "" {
		s = reDir.ReplaceAllLiteralString(s, "directory = "+Quote(o.Directory))
	}
	return []byte(s)
}

// nixString renders s as a Nix string literal.
func nixString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "${", `\${`)
	return `"` + r.Replace(s) + `"`
}

// Quote renders s as a TOML basic string.
func Quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// CityOptions describe a new city: the fields of a zuzalu.ink order, and
// where it is placed.
type CityOptions struct {
	Name     string // the subdomain
	Display  string
	About    string
	Lang     string
	Domain   string // empty: <name>.<federation domain>
	Aliases  []string
	Kind     string // permanent or popup
	Opens    string
	Closes   string
	Timezone string
	Location string

	Plan         string
	Apps         []string
	Services     []string // nil: derived from the apps
	Coordinators []string
	Admit        string
	Handles      bool
	Order        string
	Contact      string
	Note         string

	Hosting  string // shared or dedicated
	Node     string // shared: the node
	Region   string
	Host     string // dedicated: the machine's address
	Provider string
	Disk     string

	Steward    string
	StewardSSH string
}

var cityTemplate = template.Must(template.New("city").Funcs(template.FuncMap{"q": Quote, "list": list}).Parse(
	`# {{.Name}}: {{if eq .Kind "popup"}}a pop-up city, open {{.Opens}} to {{.Closes}}{{else}}a city-state{{end}}{{if eq .Hosting "shared"}} on the shared node {{.Node}}{{else}} with its own node{{end}}.
#
# Written by ` + "`cclan city new`" + `. Edit freely, then run ` + "`cclan check`" + ` and
# ` + "`cclan plan`" + `. Nothing is deployed until ` + "`cclan up {{.Name}} --write`" + `.

version = 3

[city]
name = {{q .Name}}
display = {{q .Display}}
{{- if .About}}
about = {{q .About}}
{{- end}}
lang = {{q .Lang}}
{{- if .Domain}}
domain = {{q .Domain}}
{{- end}}
{{- if .Aliases}}
aliases = {{list .Aliases}}
{{- end}}
kind = {{q .Kind}}
timezone = {{q .Timezone}}
{{- if .Location}}
location = {{q .Location}}
{{- end}}
plan = {{q .Plan}}
{{- if eq .Plan "custom"}}
apps = {{list .Apps}}
{{- end}}
{{- if .Services}}
# Host services, each with the API keys clan vars asks for once.
services = {{list .Services}}
{{- end}}
# manual: coordinators admit who asks to join; open: everyone is admitted.
admit = {{q .Admit}}
{{- if .Handles}}
# Every resident name is also <name>.<domain>: needs *.<domain> in DNS.
handles = true
{{- end}}
{{- if .Coordinators}}
# The city appoints these as coordinators when its host first starts: the
# did:zu under Settings › Identity of the organizer.
coordinators = {{list .Coordinators}}
{{- else}}
# coordinators = ["did:zu:..."]   # cclan city coordinator {{.Name}} <did>
{{- end}}
{{- if .Order}}
order = {{q .Order}}
{{- end}}
{{- if .Contact}}
contact = {{q .Contact}}   # operators only, never in the registry
{{- end}}
{{- if .Note}}
note = {{q .Note}}
{{- end}}
{{- if eq .Kind "popup"}}

[city.window]
opens = {{q .Opens}}
closes = {{q .Closes}}
{{- end}}

[hosting]
mode = {{q .Hosting}}
{{- if eq .Hosting "shared"}}
node = {{q .Node}}
{{- end}}
{{- if .Region}}
region = {{q .Region}}
{{- end}}
{{- if .StewardSSH}}

# Stewards get root on this city's machines and can decrypt this city's
# secrets, and nothing else. The ssh key is also their age recipient.
[[stewards]]
name = {{q .Steward}}
ssh = {{q .StewardSSH}}
{{- end}}
{{- if eq .Hosting "dedicated"}}
{{- if .Host}}

[machines.node]
host = {{q .Host}}
{{- if .Provider}}
provider = {{q .Provider}}
{{- end}}
{{- if .Region}}
region = {{q .Region}}
{{- end}}
{{- if .Disk}}
disk = {{q .Disk}}
{{- else}}
# disk = "/dev/disk/by-id/..."   # needed once, by ` + "`cclan up --install`" + `
{{- end}}
{{- else}}

# The city's own server. Until it is declared the order waits as approved.
#
# [machines.node]
# host = "203.0.113.10"
# disk = "/dev/disk/by-id/..."
{{- end}}

# The city's pol host runs on the machine above, on the city's domain.
[node]
{{- end}}
`))

func list(items []string) string {
	var parts []string
	for _, s := range items {
		parts = append(parts, Quote(s))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// City renders a new city file.
func City(o CityOptions) ([]byte, error) {
	if o.Display == "" {
		o.Display = o.Name
	}
	if o.Kind == "" {
		o.Kind = "permanent"
	}
	if o.Timezone == "" {
		o.Timezone = "UTC"
	}
	if o.Lang == "" {
		o.Lang = "en"
	}
	if o.Hosting == "" {
		o.Hosting = "shared"
	}
	if o.Plan == "" {
		o.Plan = "gathering"
	}
	if o.Admit == "" {
		o.Admit = "manual"
	}
	var buf bytes.Buffer
	if err := cityTemplate.Execute(&buf, o); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
