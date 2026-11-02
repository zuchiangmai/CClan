// Package scaffold writes new federations and new cities. The federation
// template is the same directory `nix flake init -t github:kurtpan666/cclan`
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
}

// Template defaults that InitFiles replaces.
var (
	reName     = regexp.MustCompile(`(?m)^name = "my-federation"$`)
	reDisplay  = regexp.MustCompile(`(?m)^display = "My Federation"$`)
	reDomain   = regexp.MustCompile(`(?m)^domain = "example.org"$`)
	reOperator = regexp.MustCompile(`(?m)^name = "me"$`)
	reSSH      = regexp.MustCompile(`(?m)^ssh = "ssh-ed25519 [^"]*replace-me"$`)
)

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
	if o.Display != "" {
		s = reDisplay.ReplaceAllLiteralString(s, "display = "+Quote(o.Display))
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
	return []byte(s)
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

// CityOptions describe a new city.
type CityOptions struct {
	Name       string
	Display    string
	Domain     string
	Kind       string // permanent or popup
	Opens      string
	Closes     string
	Timezone   string
	Location   string
	Summary    string
	Locales    []string
	Steward    string
	StewardSSH string
	Host       string
	Provider   string
	Region     string
	Invites    string
}

var cityTemplate = template.Must(template.New("city").Funcs(template.FuncMap{"q": Quote}).Parse(
	`# {{.Name}}: {{if eq .Kind "popup"}}a pop-up city, open {{.Opens}} to {{.Closes}}{{else}}a city-state{{end}}.
#
# Written by ` + "`cclan city new`" + `. Edit freely, then run ` + "`cclan check`" + ` and
# ` + "`cclan plan`" + `. Nothing is deployed until ` + "`cclan up {{.Name}} --write`" + `.

version = 1

[city]
name = {{q .Name}}
display = {{q .Display}}
domain = {{q .Domain}}
kind = {{q .Kind}}
timezone = {{q .Timezone}}
{{- if .Location}}
location = {{q .Location}}
{{- end}}
locales = [{{range $i, $l := .Locales}}{{if $i}}, {{end}}{{q $l}}{{end}}]
{{- if .Summary}}
summary = {{q .Summary}}
{{- end}}
{{- if eq .Kind "popup"}}

[city.window]
opens = {{q .Opens}}
closes = {{q .Closes}}
{{- end}}
{{- if .StewardSSH}}

# Stewards get root on this city's machines and can decrypt this city's
# secrets, and nothing else. The ssh key is also their age recipient.
[[stewards]]
name = {{q .Steward}}
ssh = {{q .StewardSSH}}
{{- end}}

{{if .Host -}}
[machines.pol]
host = {{q .Host}}
{{- if .Provider}}
provider = {{q .Provider}}
{{- end}}
{{- if .Region}}
region = {{q .Region}}
{{- end}}
# disk = "/dev/disk/by-id/..."   # needed once, by ` + "`cclan up --install`" + `

# Citizens live on https://pol.{{.Domain}}, handles under .{{.Domain}}.
[blocks.pds]
invites = {{q .Invites}}

# https://{{.Domain}}: a page rendered from [city]. Set root = "sites/{{.Name}}"
# for your own files, or redirect = "https://..." for a site hosted elsewhere.
[blocks.portal]
{{- else -}}
# The city's server. Without a host, clan reaches it over iroh, but public
# blocks need a machine with a public host.
#
# [machines.pol]
# host = "203.0.113.10"
# disk = "/dev/disk/by-id/..."
#
# [blocks.pds]                   # https://pol.{{.Domain}}
# invites = {{q .Invites}}
#
# [blocks.portal]                # https://{{.Domain}}
{{- end}}
`))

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
	if len(o.Locales) == 0 {
		o.Locales = []string{"en"}
	}
	if o.Invites == "" {
		o.Invites = "required"
	}
	var buf bytes.Buffer
	if err := cityTemplate.Execute(&buf, o); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
