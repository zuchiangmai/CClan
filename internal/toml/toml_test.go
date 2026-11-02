package toml

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func mustParse(t *testing.T, src string) *Doc {
	t.Helper()
	d, err := Parse("test.toml", []byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return d
}

func TestDocument(t *testing.T) {
	d := mustParse(t, `
# a city
version = 1

[city]
name = "4seas"            # trailing comment
display = '四海 4Seas'
locales = ["en", "zh",
  "th",   # thai
]
window = { opens = 2027-01-10, closes = "2027-03-10" }
capacity = 1_200
ratio = 0.5
big = 6.02e23
hex = 0xff
oct = 0o17
bin = 0b101
open = true
when = 1979-05-27T07:32:00Z
local = 1979-05-27 07:32:00
alarm = 07:30:00
geo.lat = 18.79
geo.lon = 98.98

[machines.pol]
host = "203.0.113.10"

[[stewards]]
name = "a"

[[stewards]]
name = "b"
ssh = "ssh-ed25519 AAAA"
`)
	city := d.Root["city"].(map[string]any)
	want := map[string]any{
		"name":     "4seas",
		"display":  "四海 4Seas",
		"locales":  []any{"en", "zh", "th"},
		"window":   map[string]any{"opens": "2027-01-10", "closes": "2027-03-10"},
		"capacity": int64(1200),
		"ratio":    0.5,
		"big":      6.02e23,
		"hex":      int64(255),
		"oct":      int64(15),
		"bin":      int64(5),
		"open":     true,
		"when":     "1979-05-27T07:32:00Z",
		"local":    "1979-05-27 07:32:00",
		"alarm":    "07:30:00",
		"geo":      map[string]any{"lat": 18.79, "lon": 98.98},
	}
	if !reflect.DeepEqual(city, want) {
		t.Fatalf("city mismatch\n got %#v\nwant %#v", city, want)
	}
	if d.Root["version"] != int64(1) {
		t.Fatalf("version = %#v", d.Root["version"])
	}
	st := d.Root["stewards"].([]any)
	if len(st) != 2 || st[1].(map[string]any)["ssh"] != "ssh-ed25519 AAAA" {
		t.Fatalf("stewards = %#v", st)
	}
	pol := d.Root["machines"].(map[string]any)["pol"].(map[string]any)
	if pol["host"] != "203.0.113.10" {
		t.Fatalf("machines.pol = %#v", pol)
	}
	lines := map[string]int{
		"city":           5,
		"city.name":      6,
		"city.locales":   8,
		"city.geo.lon":   23,
		"machines.pol":   25,
		"stewards.1":     31,
		"stewards.1.ssh": 33,
	}
	for path, line := range lines {
		if got := d.Line(strings.Split(path, ".")...); got != line {
			t.Errorf("Line(%s) = %d, want %d", path, got, line)
		}
	}
}

func TestStrings(t *testing.T) {
	d := mustParse(t, `
basic = "tab\there \"quoted\" \u00e9 \U00020BB7 \\ end"
lit = 'C:\Users\nodejs'
multi = """
Roses are red
Violets are blue"""
folded = """\
  The quick \
  brown fox."""
quotes = """Here are two quotation marks: "". Simple enough."""
edge = """"This," she said, "is just a pointless statement.""""
rawmulti = '''
first line
  second 'quoted' line'''
`)
	cases := map[string]string{
		"basic":    "tab\there \"quoted\" é 𠮷 \\ end",
		"lit":      `C:\Users\nodejs`,
		"multi":    "Roses are red\nViolets are blue",
		"folded":   "The quick brown fox.",
		"quotes":   `Here are two quotation marks: "". Simple enough.`,
		"edge":     `"This," she said, "is just a pointless statement."`,
		"rawmulti": "first line\n  second 'quoted' line",
	}
	for k, want := range cases {
		if got := d.Root[k]; got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestSpecialFloats(t *testing.T) {
	d := mustParse(t, "a = inf\nb = -inf\nc = nan\n")
	if !math.IsInf(d.Root["a"].(float64), 1) || !math.IsInf(d.Root["b"].(float64), -1) || !math.IsNaN(d.Root["c"].(float64)) {
		t.Fatalf("got %#v", d.Root)
	}
}

func TestTablesAndDottedKeys(t *testing.T) {
	// Sub-tables may be added under tables defined by dotted keys, and a
	// parent created implicitly by a header may be defined once later.
	d := mustParse(t, `
[fruit]
apple.color = "red"
apple.taste.sweet = true

[fruit.apple.texture]
smooth = true

[x.y.z]
w = 1
[x]
v = 2
`)
	apple := d.Root["fruit"].(map[string]any)["apple"].(map[string]any)
	if apple["color"] != "red" || apple["texture"].(map[string]any)["smooth"] != true {
		t.Fatalf("apple = %#v", apple)
	}
	if d.Root["x"].(map[string]any)["v"] != int64(2) {
		t.Fatalf("x = %#v", d.Root["x"])
	}
}

func TestArrayOfTablesSubtables(t *testing.T) {
	d := mustParse(t, `
[[city]]
name = "a"
[city.window]
opens = "2027-01-01"
[[city]]
name = "b"
`)
	cs := d.Root["city"].([]any)
	if len(cs) != 2 {
		t.Fatalf("len = %d", len(cs))
	}
	if cs[0].(map[string]any)["window"].(map[string]any)["opens"] != "2027-01-01" {
		t.Fatalf("city[0] = %#v", cs[0])
	}
	if d.Line("city", "0", "window", "opens") != 5 {
		t.Fatalf("line = %d", d.Line("city", "0", "window", "opens"))
	}
}

func TestErrors(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"duplicate key", "a = 1\na = 2\n", `test.toml:2: key "a" defined twice`},
		{"table twice", "[a]\nx=1\n[a]\ny=2\n", "test.toml:3: table [a] defined twice"},
		{"header after dotted", "[a]\nb.c = 1\n[a.b]\n", "test.toml:3: table [a.b] was already defined with dotted keys"},
		{"dotted into header table", "[a.b]\nc = 1\n[a]\nb.d = 2\n", `test.toml:4: cannot extend table "a.b" with dotted keys here`},
		{"extend inline", "a = { b = 1 }\n[a]\nc = 2\n", "test.toml:2: table [a] was already defined inline"},
		{"dotted into inline", "a = { b = 1 }\na.c = 2\n", `test.toml:2: cannot extend table "a" with dotted keys here`},
		{"array header on static array", "a = [1]\n[[a]]\n", `test.toml:2: key "a" is already defined and is not an array of tables`},
		{"table header on array of tables", "[[a]]\n[a]\n", "test.toml:2: [a] is an array of tables, use [[a]]"},
		{"bare string", "a = hello\n", `test.toml:1: invalid value "hello" (strings must be quoted)`},
		{"unterminated", "a = \"abc\n", "test.toml:1: newline in single-line string"},
		{"missing value", "a =\n", `test.toml:1: missing value for key "a"`},
		{"two values", "a = 1 b = 2\n", `test.toml:1: expected end of line, found 'b'`},
		{"bad escape", `a = "\q"` + "\n", `test.toml:1: invalid escape \q`},
		{"unterminated array", "a = [1, 2\n", "test.toml:2: unterminated array"},
		{"leading zero", "a = 012\n", `test.toml:1: invalid value "012" (strings must be quoted)`},
		{"keyword prefix", "a = trueish\n", `test.toml:1: invalid value starting with "true"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse("test.toml", []byte(c.src))
			if err == nil {
				t.Fatalf("expected error %q", c.want)
			}
			if err.Error() != c.want {
				t.Fatalf("got  %q\nwant %q", err.Error(), c.want)
			}
		})
	}
}

func TestCRLFAndBOM(t *testing.T) {
	d := mustParse(t, "\ufeffa = 1\r\n[b]\r\nc = \"x\"\r\n")
	if d.Root["a"] != int64(1) || d.Root["b"].(map[string]any)["c"] != "x" {
		t.Fatalf("got %#v", d.Root)
	}
}
