// Package toml decodes TOML 1.0 documents into plain Go values and records
// the line of every key, so that spec errors can point at "file:line".
//
// Tables become map[string]any, arrays []any, integers int64, floats float64,
// booleans bool, and strings string. Date and time literals are returned as
// their raw text (a string), which is all cclan needs: dates are validated by
// the spec layer, and the same files stay readable by `builtins.fromTOML`.
//
// It is deliberately small and dependency free. Inline tables and arrays may
// span lines and end with a trailing comma, as TOML 1.1 allows.
package toml

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Doc is a decoded document.
type Doc struct {
	File string
	Root map[string]any
	pos  map[string]int
}

// Line returns the line on which the value at path was defined, or 0.
// Array-of-table elements are addressed by their index, e.g. ("stewards", "0", "ssh").
func (d *Doc) Line(path ...string) int {
	if d == nil {
		return 0
	}
	return d.pos[strings.Join(path, "\x1f")]
}

// Error is a decode error with a location.
type Error struct {
	File string
	Line int
	Msg  string
}

func (e *Error) Error() string {
	if e.File == "" {
		return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
	}
	return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Msg)
}

// Parse decodes data. file is only used in error messages.
func Parse(file string, data []byte) (*Doc, error) {
	if !utf8.Valid(data) {
		return nil, &Error{File: file, Line: 1, Msg: "document is not valid UTF-8"}
	}
	p := &parser{
		file:  file,
		src:   []rune(strings.TrimPrefix(string(data), string(rune(0xFEFF)))),
		line:  1,
		root:  map[string]any{},
		pos:   map[string]int{},
		state: map[string]tstate{},
		owner: map[string]string{},
	}
	p.cur = p.root
	if err := p.parse(); err != nil {
		return nil, err
	}
	return &Doc{File: file, Root: finalize(p.root).(map[string]any), pos: p.pos}, nil
}

// tableArray is the parse-time form of an array of tables ([[x]]).
type tableArray struct{ items []map[string]any }

type parser struct {
	file string
	src  []rune
	i    int
	line int

	root    map[string]any
	cur     map[string]any
	curPath []string

	pos   map[string]int
	state map[string]tstate // how each table path came to exist
	owner map[string]string // for dotted tables: the section that created them
}

// tstate records how a table was created, which decides how it may be extended.
type tstate int

const (
	implicitT tstate = iota // parent of a header, e.g. "a" in [a.b]; may get its own header once
	headerT                 // defined by a [header]
	dottedT                 // defined by dotted keys; only that section may extend it
	frozenT                 // inline table or static array; never extended
)

func (p *parser) errf(format string, a ...any) error {
	return &Error{File: p.file, Line: p.line, Msg: fmt.Sprintf(format, a...)}
}

func (p *parser) eof() bool { return p.i >= len(p.src) }

func (p *parser) peek() rune {
	if p.eof() {
		return 0
	}
	return p.src[p.i]
}

func (p *parser) peekAt(n int) rune {
	if p.i+n >= len(p.src) {
		return 0
	}
	return p.src[p.i+n]
}

func (p *parser) next() rune {
	r := p.src[p.i]
	p.i++
	if r == '\n' {
		p.line++
	}
	return r
}

func (p *parser) hasPrefix(s string) bool {
	rs := []rune(s)
	if p.i+len(rs) > len(p.src) {
		return false
	}
	for k, r := range rs {
		if p.src[p.i+k] != r {
			return false
		}
	}
	return true
}

func (p *parser) skipSpace() {
	for !p.eof() && (p.peek() == ' ' || p.peek() == '\t') {
		p.i++
	}
}

// skipComment consumes a comment up to (not including) the newline.
func (p *parser) skipComment() error {
	if p.peek() != '#' {
		return nil
	}
	for !p.eof() && p.peek() != '\n' {
		r := p.peek()
		if r == '\r' && p.peekAt(1) == '\n' {
			break
		}
		if isControl(r) && r != '\t' {
			return p.errf("control character U+%04X in comment", r)
		}
		p.i++
	}
	return nil
}

// skipBlank consumes whitespace, newlines and comments.
func (p *parser) skipBlank() error {
	for !p.eof() {
		switch p.peek() {
		case ' ', '\t':
			p.i++
		case '\n':
			p.next()
		case '\r':
			if p.peekAt(1) != '\n' {
				return p.errf("bare carriage return")
			}
			p.i++
		case '#':
			if err := p.skipComment(); err != nil {
				return err
			}
		default:
			return nil
		}
	}
	return nil
}

// endOfLine requires the rest of the line to be blank or a comment.
func (p *parser) endOfLine() error {
	p.skipSpace()
	if err := p.skipComment(); err != nil {
		return err
	}
	if p.eof() {
		return nil
	}
	if p.peek() == '\r' && p.peekAt(1) == '\n' {
		p.i++
	}
	if p.peek() != '\n' {
		return p.errf("expected end of line, found %q", p.peek())
	}
	p.next()
	return nil
}

func (p *parser) parse() error {
	for {
		if err := p.skipBlank(); err != nil {
			return err
		}
		if p.eof() {
			return nil
		}
		var err error
		switch {
		case p.hasPrefix("[["):
			err = p.parseArrayHeader()
		case p.peek() == '[':
			err = p.parseTableHeader()
		default:
			err = p.parseKeyValue(p.cur, p.curPath)
		}
		if err != nil {
			return err
		}
		if err := p.endOfLine(); err != nil {
			return err
		}
	}
}

func joinPath(path []string) string { return strings.Join(path, "\x1f") }

func (p *parser) parseTableHeader() error {
	line := p.line
	p.next() // [
	p.skipSpace()
	key, err := p.parseKey()
	if err != nil {
		return err
	}
	p.skipSpace()
	if p.peek() != ']' {
		return p.errf("expected ] to close table header")
	}
	p.next()
	parent, parentPath, err := p.walk(key[:len(key)-1])
	if err != nil {
		return err
	}
	last := key[len(key)-1]
	path := append(append([]string{}, parentPath...), last)
	jp := joinPath(path)
	name := strings.Join(key, ".")
	switch v := parent[last].(type) {
	case nil:
		t := map[string]any{}
		parent[last] = t
		p.state[jp] = headerT
		p.pos[jp] = line
		p.cur = t
	case map[string]any:
		switch p.state[jp] {
		case implicitT:
			p.state[jp] = headerT
			p.pos[jp] = line
			p.cur = v
		case headerT:
			return &Error{File: p.file, Line: line, Msg: fmt.Sprintf("table [%s] defined twice", name)}
		case dottedT:
			return &Error{File: p.file, Line: line, Msg: fmt.Sprintf("table [%s] was already defined with dotted keys", name)}
		default:
			return &Error{File: p.file, Line: line, Msg: fmt.Sprintf("table [%s] was already defined inline", name)}
		}
	case *tableArray:
		return &Error{File: p.file, Line: line, Msg: fmt.Sprintf("[%s] is an array of tables, use [[%s]]", name, name)}
	default:
		_ = v
		return &Error{File: p.file, Line: line, Msg: fmt.Sprintf("key %q is already defined as a value", name)}
	}
	p.curPath = path
	return nil
}

func (p *parser) parseArrayHeader() error {
	line := p.line
	p.next()
	p.next() // [[
	p.skipSpace()
	key, err := p.parseKey()
	if err != nil {
		return err
	}
	p.skipSpace()
	if !p.hasPrefix("]]") {
		return p.errf("expected ]] to close array of tables header")
	}
	p.next()
	p.next()
	parent, parentPath, err := p.walk(key[:len(key)-1])
	if err != nil {
		return err
	}
	last := key[len(key)-1]
	arrPath := append(append([]string{}, parentPath...), last)
	var arr *tableArray
	switch existing := parent[last].(type) {
	case nil:
		arr = &tableArray{}
		parent[last] = arr
		p.pos[joinPath(arrPath)] = line
	case *tableArray:
		arr = existing
	default:
		return &Error{File: p.file, Line: line, Msg: fmt.Sprintf("key %q is already defined and is not an array of tables", strings.Join(key, "."))}
	}
	tbl := map[string]any{}
	arr.items = append(arr.items, tbl)
	path := append(arrPath, strconv.Itoa(len(arr.items)-1))
	jp := joinPath(path)
	p.state[jp] = headerT
	p.pos[jp] = line
	p.cur, p.curPath = tbl, path
	return nil
}

// walk descends from the root along the parents named in a header, creating
// implicit tables. Arrays of tables continue into their last element.
func (p *parser) walk(key []string) (map[string]any, []string, error) {
	t := p.root
	var path []string
	for _, k := range key {
		path = append(path, k)
		jp := joinPath(path)
		switch v := t[k].(type) {
		case nil:
			nt := map[string]any{}
			t[k] = nt
			p.state[jp] = implicitT
			p.pos[jp] = p.line
			t = nt
		case map[string]any:
			if p.state[jp] == frozenT {
				return nil, nil, p.errf("cannot extend inline table %q", strings.Join(path, "."))
			}
			t = v
		case *tableArray:
			path = append(path, strconv.Itoa(len(v.items)-1))
			t = v.items[len(v.items)-1]
		default:
			return nil, nil, p.errf("key %q is already defined as a value", strings.Join(path, "."))
		}
	}
	return t, path, nil
}

// parseKeyValue parses `key = value` into tbl. section is the path of the
// table the pair is written in; dotted keys create tables owned by it.
func (p *parser) parseKeyValue(tbl map[string]any, section []string) error {
	line := p.line
	key, err := p.parseKey()
	if err != nil {
		return err
	}
	p.skipSpace()
	if p.peek() != '=' {
		return p.errf("expected = after key %q", strings.Join(key, "."))
	}
	p.next()
	p.skipSpace()
	if p.eof() || p.peek() == '\n' || p.peek() == '#' {
		return p.errf("missing value for key %q", strings.Join(key, "."))
	}
	sec := joinPath(section)
	path := append([]string{}, section...)
	t := tbl
	for _, k := range key[:len(key)-1] {
		path = append(path, k)
		jp := joinPath(path)
		switch v := t[k].(type) {
		case nil:
			nt := map[string]any{}
			t[k] = nt
			p.state[jp] = dottedT
			p.owner[jp] = sec
			p.pos[jp] = line
			t = nt
		case map[string]any:
			if p.state[jp] != dottedT || p.owner[jp] != sec {
				return p.errf("cannot extend table %q with dotted keys here", strings.Join(path, "."))
			}
			t = v
		default:
			return p.errf("key %q is already defined", strings.Join(path, "."))
		}
	}
	last := key[len(key)-1]
	path = append(path, last)
	if _, exists := t[last]; exists {
		return &Error{File: p.file, Line: line, Msg: fmt.Sprintf("key %q defined twice", strings.Join(key, "."))}
	}
	val, err := p.parseValue(path)
	if err != nil {
		return err
	}
	t[last] = val
	p.pos[joinPath(path)] = line
	return nil
}

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+`)

func (p *parser) parseKey() ([]string, error) {
	var parts []string
	for {
		p.skipSpace()
		var part string
		switch p.peek() {
		case '"':
			if p.hasPrefix(`"""`) {
				return nil, p.errf("multi-line strings are not allowed as keys")
			}
			s, err := p.parseBasicString()
			if err != nil {
				return nil, err
			}
			part = s
		case '\'':
			if p.hasPrefix(`'''`) {
				return nil, p.errf("multi-line strings are not allowed as keys")
			}
			s, err := p.parseLiteralString()
			if err != nil {
				return nil, err
			}
			part = s
		default:
			rest := string(p.src[p.i:min(len(p.src), p.i+256)])
			m := bareKey.FindString(rest)
			if m == "" {
				if p.eof() {
					return nil, p.errf("expected a key, found end of file")
				}
				return nil, p.errf("expected a key, found %q", p.peek())
			}
			p.i += utf8.RuneCountInString(m)
			part = m
		}
		parts = append(parts, part)
		p.skipSpace()
		if p.peek() != '.' {
			return parts, nil
		}
		p.next()
	}
}

func (p *parser) parseValue(path []string) (any, error) {
	switch c := p.peek(); {
	case p.hasPrefix(`"""`):
		return p.parseMultiBasic()
	case c == '"':
		return p.parseBasicString()
	case p.hasPrefix(`'''`):
		return p.parseMultiLiteral()
	case c == '\'':
		return p.parseLiteralString()
	case c == '[':
		v, err := p.parseArray(path)
		p.state[joinPath(path)] = frozenT
		return v, err
	case c == '{':
		v, err := p.parseInlineTable(path)
		p.state[joinPath(path)] = frozenT
		return v, err
	case p.hasPrefix("true"):
		p.i += 4
		return true, p.atomEnd("true")
	case p.hasPrefix("false"):
		p.i += 5
		return false, p.atomEnd("false")
	default:
		return p.parseScalar()
	}
}

// atomEnd checks that a keyword is not immediately followed by key characters.
func (p *parser) atomEnd(word string) error {
	if r := p.peek(); r != 0 && (r == '_' || r == '-' || r == '.' || isAlnum(r)) {
		return p.errf("invalid value starting with %q", word)
	}
	return nil
}

var (
	reInt      = regexp.MustCompile(`^[+-]?(0|[1-9](_?[0-9])*)$`)
	reHex      = regexp.MustCompile(`^0x[0-9A-Fa-f](_?[0-9A-Fa-f])*$`)
	reOct      = regexp.MustCompile(`^0o[0-7](_?[0-7])*$`)
	reBin      = regexp.MustCompile(`^0b[01](_?[01])*$`)
	reFloat    = regexp.MustCompile(`^[+-]?(0|[1-9](_?[0-9])*)(\.[0-9](_?[0-9])*)?([eE][+-]?[0-9](_?[0-9])*)?$`)
	reDate     = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	reTime     = regexp.MustCompile(`^[0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]+)?)?$`)
	reDateTime = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}[Tt ][0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]+)?)?([Zz]|[+-][0-9]{2}:[0-9]{2})?$`)
)

func (p *parser) parseScalar() (any, error) {
	start := p.i
	for !p.eof() && isScalarRune(p.peek()) {
		p.i++
	}
	tok := string(p.src[start:p.i])
	// A local date may be followed by a space and a time.
	if reDate.MatchString(tok) && p.peek() == ' ' && isDigit(p.peekAt(1)) && isDigit(p.peekAt(2)) && p.peekAt(3) == ':' {
		p.i++
		for !p.eof() && isScalarRune(p.peek()) {
			p.i++
		}
		tok = string(p.src[start:p.i])
	}
	switch {
	case tok == "":
		if p.eof() {
			return nil, p.errf("expected a value, found end of file")
		}
		return nil, p.errf("expected a value, found %q", p.peek())
	case tok == "inf" || tok == "+inf":
		return math.Inf(1), nil
	case tok == "-inf":
		return math.Inf(-1), nil
	case tok == "nan" || tok == "+nan" || tok == "-nan":
		return math.NaN(), nil
	case reDateTime.MatchString(tok) || reDate.MatchString(tok) || reTime.MatchString(tok):
		return tok, nil
	case reHex.MatchString(tok):
		return p.parseIntBase(tok[2:], 16)
	case reOct.MatchString(tok):
		return p.parseIntBase(tok[2:], 8)
	case reBin.MatchString(tok):
		return p.parseIntBase(tok[2:], 2)
	case reInt.MatchString(tok):
		return p.parseIntBase(tok, 10)
	case reFloat.MatchString(tok):
		f, err := strconv.ParseFloat(strings.ReplaceAll(tok, "_", ""), 64)
		if err != nil {
			return nil, p.errf("invalid float %q", tok)
		}
		return f, nil
	}
	return nil, p.errf("invalid value %q (strings must be quoted)", tok)
}

func (p *parser) parseIntBase(s string, base int) (any, error) {
	n, err := strconv.ParseInt(strings.ReplaceAll(s, "_", ""), base, 64)
	if err != nil {
		return nil, p.errf("integer %q out of range", s)
	}
	return n, nil
}

func (p *parser) parseArray(path []string) ([]any, error) {
	p.next() // [
	out := []any{}
	for {
		if err := p.skipBlank(); err != nil {
			return nil, err
		}
		if p.eof() {
			return nil, p.errf("unterminated array")
		}
		if p.peek() == ']' {
			p.next()
			return out, nil
		}
		v, err := p.parseValue(append(append([]string{}, path...), strconv.Itoa(len(out))))
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if err := p.skipBlank(); err != nil {
			return nil, err
		}
		switch p.peek() {
		case ',':
			p.next()
		case ']':
			p.next()
			return out, nil
		default:
			if p.eof() {
				return nil, p.errf("unterminated array")
			}
			return nil, p.errf("expected , or ] in array, found %q", p.peek())
		}
	}
}

func (p *parser) parseInlineTable(path []string) (map[string]any, error) {
	p.next() // {
	tbl := map[string]any{}
	for {
		if err := p.skipBlank(); err != nil {
			return nil, err
		}
		if p.eof() {
			return nil, p.errf("unterminated inline table")
		}
		if p.peek() == '}' {
			p.next()
			return tbl, nil
		}
		if err := p.parseKeyValue(tbl, path); err != nil {
			return nil, err
		}
		if err := p.skipBlank(); err != nil {
			return nil, err
		}
		switch p.peek() {
		case ',':
			p.next()
		case '}':
			p.next()
			return tbl, nil
		default:
			if p.eof() {
				return nil, p.errf("unterminated inline table")
			}
			return nil, p.errf("expected , or } in inline table, found %q", p.peek())
		}
	}
}

func (p *parser) parseBasicString() (string, error) {
	p.next() // "
	var b strings.Builder
	for {
		if p.eof() {
			return "", p.errf("unterminated string")
		}
		r := p.peek()
		switch {
		case r == '"':
			p.next()
			return b.String(), nil
		case r == '\n' || r == '\r':
			return "", p.errf("newline in single-line string")
		case r == '\\':
			p.next()
			s, err := p.parseEscape()
			if err != nil {
				return "", err
			}
			b.WriteString(s)
		case isControl(r) && r != '\t':
			return "", p.errf("control character U+%04X in string", r)
		default:
			b.WriteRune(p.next())
		}
	}
}

func (p *parser) parseEscape() (string, error) {
	if p.eof() {
		return "", p.errf("unterminated escape")
	}
	switch r := p.next(); r {
	case 'b':
		return "\b", nil
	case 't':
		return "\t", nil
	case 'n':
		return "\n", nil
	case 'f':
		return "\f", nil
	case 'r':
		return "\r", nil
	case 'e':
		return "\x1b", nil
	case '"':
		return `"`, nil
	case '\\':
		return `\`, nil
	case 'x':
		return p.parseHexEscape(2)
	case 'u':
		return p.parseHexEscape(4)
	case 'U':
		return p.parseHexEscape(8)
	default:
		return "", p.errf("invalid escape \\%c", r)
	}
}

func (p *parser) parseHexEscape(n int) (string, error) {
	if p.i+n > len(p.src) {
		return "", p.errf("short unicode escape")
	}
	hex := string(p.src[p.i : p.i+n])
	p.i += n
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return "", p.errf("invalid unicode escape %q", hex)
	}
	r := rune(v)
	if !utf8.ValidRune(r) {
		return "", p.errf("escape %q is not a unicode scalar value", hex)
	}
	return string(r), nil
}

func (p *parser) parseLiteralString() (string, error) {
	p.next() // '
	start := p.i
	for {
		if p.eof() {
			return "", p.errf("unterminated literal string")
		}
		r := p.peek()
		if r == '\'' {
			s := string(p.src[start:p.i])
			p.next()
			return s, nil
		}
		if r == '\n' || r == '\r' {
			return "", p.errf("newline in literal string")
		}
		if isControl(r) && r != '\t' {
			return "", p.errf("control character U+%04X in string", r)
		}
		p.i++
	}
}

// trimLeadingNewline drops a newline that immediately follows an opening delimiter.
func (p *parser) trimLeadingNewline() {
	if p.peek() == '\n' {
		p.next()
	} else if p.peek() == '\r' && p.peekAt(1) == '\n' {
		p.i++
		p.next()
	}
}

// closeQuotes handles a run of quote runes at a closing delimiter: up to two
// extra quotes before the closing three belong to the content.
func (p *parser) closeQuotes(q rune, b *strings.Builder) bool {
	n := 0
	for p.peekAt(n) == q {
		n++
	}
	if n < 3 {
		return false
	}
	if n > 5 {
		n = 5
	}
	for k := 0; k < n-3; k++ {
		b.WriteRune(q)
	}
	p.i += n
	return true
}

func (p *parser) parseMultiBasic() (string, error) {
	p.i += 3
	p.trimLeadingNewline()
	var b strings.Builder
	for {
		if p.eof() {
			return "", p.errf("unterminated multi-line string")
		}
		r := p.peek()
		switch {
		case r == '"':
			if p.closeQuotes('"', &b) {
				return b.String(), nil
			}
			b.WriteRune(p.next())
		case r == '\\':
			// Line-ending backslash: trim whitespace up to the next content.
			j := p.i + 1
			for j < len(p.src) && (p.src[j] == ' ' || p.src[j] == '\t') {
				j++
			}
			if j < len(p.src) && (p.src[j] == '\n' || (p.src[j] == '\r' && j+1 < len(p.src) && p.src[j+1] == '\n')) {
				p.i = j
				for !p.eof() && (p.peek() == ' ' || p.peek() == '\t' || p.peek() == '\n' || p.peek() == '\r') {
					p.next()
				}
				continue
			}
			p.next()
			s, err := p.parseEscape()
			if err != nil {
				return "", err
			}
			b.WriteString(s)
		case r == '\r':
			if p.peekAt(1) != '\n' {
				return "", p.errf("bare carriage return in string")
			}
			p.i++
		case isControl(r) && r != '\t' && r != '\n':
			return "", p.errf("control character U+%04X in string", r)
		default:
			b.WriteRune(p.next())
		}
	}
}

func (p *parser) parseMultiLiteral() (string, error) {
	p.i += 3
	p.trimLeadingNewline()
	var b strings.Builder
	for {
		if p.eof() {
			return "", p.errf("unterminated multi-line literal string")
		}
		r := p.peek()
		switch {
		case r == '\'':
			if p.closeQuotes('\'', &b) {
				return b.String(), nil
			}
			b.WriteRune(p.next())
		case r == '\r':
			if p.peekAt(1) != '\n' {
				return "", p.errf("bare carriage return in string")
			}
			p.i++
		case isControl(r) && r != '\t' && r != '\n':
			return "", p.errf("control character U+%04X in string", r)
		default:
			b.WriteRune(p.next())
		}
	}
}

func finalize(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = finalize(x)
		}
		return t
	case *tableArray:
		out := make([]any, len(t.items))
		for i, m := range t.items {
			out[i] = finalize(m)
		}
		return out
	case []any:
		for i, x := range t {
			t[i] = finalize(x)
		}
		return t
	}
	return v
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f }
func isDigit(r rune) bool   { return r >= '0' && r <= '9' }
func isAlnum(r rune) bool {
	return isDigit(r) || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func isScalarRune(r rune) bool {
	return isAlnum(r) || r == '_' || r == '-' || r == '+' || r == '.' || r == ':'
}
