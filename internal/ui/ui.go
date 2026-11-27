// Package ui renders cclan output in the spirit of pico.sh: plain text first,
// setext titles, two-space aligned tables, `--write` notices, and a small
// truecolor palette that degrades to nothing when stdout is not a terminal.
package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

// RGB is a 24-bit terminal color.
type RGB struct{ R, G, B uint8 }

// The palette is taken from the pico.sh TUI (picosh/pico pkg/tui/ui.go), so a
// cclan session sits next to an `ssh pico.sh` session without clashing.
var (
	Purple  = RGB{0xBD, 0x93, 0xF9} // the logo badge
	Green   = RGB{0x04, 0xB5, 0x75} // ok, live
	Red     = RGB{0xED, 0x56, 0x7A} // failures
	Orange  = RGB{0xFF, 0xCA, 0x80} // notices and warnings
	Fuschia = RGB{0xEE, 0x6F, 0xF8} // commands the user can type
	Grey    = RGB{0x5C, 0x5C, 0x5C} // secondary text
	Cream   = RGB{0xFF, 0xFD, 0xF5} // identities
	Black   = RGB{0x28, 0x2A, 0x36} // badge foreground
)

// UI writes human output to Out and diagnostics to Err.
//
// In machine mode (`--json`) stdout carries JSON only: human output moves to
// Err, warnings and errors become one JSON object per line on Err, and
// JSON() still writes to the original stdout.
type UI struct {
	Out   io.Writer
	Err   io.Writer
	Color bool

	machine bool
	stdout  io.Writer
	wroteJS bool
}

// Machine switches to machine mode: stdout is kept for JSON documents.
func (u *UI) Machine() {
	if u.machine {
		return
	}
	u.machine = true
	u.Color = false
	u.stdout = u.Out
	u.Out = u.Err
}

// IsMachine reports whether stdout is reserved for JSON.
func (u *UI) IsMachine() bool { return u.machine }

// WroteJSON reports whether a JSON document went to stdout.
func (u *UI) WroteJSON() bool { return u.wroteJS }

func (u *UI) diag(level, msg string) {
	enc := json.NewEncoder(u.Err)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]string{"level": level, "message": msg})
}

// New returns a UI whose color setting follows the usual conventions:
// NO_COLOR disables, CLICOLOR_FORCE enables, otherwise color is on only when
// out is a character device and TERM is not "dumb".
func New(out, err io.Writer) *UI {
	return &UI{Out: out, Err: err, Color: wantColor(out)}
}

func wantColor(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if v := os.Getenv("CLICOLOR_FORCE"); v != "" && v != "0" {
		return true
	}
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeCharDevice != 0
}

// Paint colors the foreground of s.
func (u *UI) Paint(c RGB, s string) string {
	if !u.Color || s == "" {
		return s
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[0m", c.R, c.G, c.B, s)
}

// Bold renders s in bold.
func (u *UI) Bold(s string) string {
	if !u.Color || s == "" {
		return s
	}
	return "\x1b[1m" + s + "\x1b[0m"
}

// Dim renders secondary text.
func (u *UI) Dim(s string) string { return u.Paint(Grey, s) }

// Cmd renders something the user is expected to type.
func (u *UI) Cmd(s string) string { return u.Paint(Fuschia, s) }

// Badge renders the purple logo block used in the pico.sh header.
func (u *UI) Badge(s string) string {
	s = " " + s + " "
	if !u.Color {
		return s
	}
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm\x1b[38;2;%d;%d;%dm%s\x1b[0m",
		Purple.R, Purple.G, Purple.B, Black.R, Black.G, Black.B, s)
}

// Header prints the one-line pico header: the badge, a bullet and the page.
func (u *UI) Header(page string) {
	line := u.Badge("cclan")
	if page != "" {
		line += u.Paint(Green, " • "+page)
	}
	fmt.Fprintln(u.Out, line)
}

// Title prints a setext heading, the way pico's `help` screens start.
func (u *UI) Title(s string) {
	fmt.Fprintln(u.Out, u.Bold(s))
	fmt.Fprintln(u.Out, strings.Repeat("=", Width(s)))
}

// Println writes a line to Out.
func (u *UI) Println(a ...any) { fmt.Fprintln(u.Out, a...) }

// Printf writes formatted text to Out.
func (u *UI) Printf(format string, a ...any) { fmt.Fprintf(u.Out, format, a...) }

// Example prints an indented command and, optionally, what it yields.
func (u *UI) Example(cmd, result string) {
	fmt.Fprintln(u.Out, "    "+u.Cmd(cmd))
	if result != "" {
		fmt.Fprintln(u.Out, "    "+u.Dim("# => "+result))
	}
}

// Notice prints the dry-run reminder used by every command that changes things.
func (u *UI) Notice() {
	fmt.Fprintln(u.Out)
	fmt.Fprintln(u.Out, u.Paint(Orange, "NOTICE:")+" changes not committed, use `--write` to save operation")
}

// Warn prints a warning line to Err.
func (u *UI) Warn(format string, a ...any) {
	if u.machine {
		u.diag("warn", fmt.Sprintf(format, a...))
		return
	}
	fmt.Fprintln(u.Err, u.Paint(Orange, "warn:")+" "+fmt.Sprintf(format, a...))
}

// Error prints an error line to Err.
func (u *UI) Error(err error) {
	if u.machine {
		u.diag("error", err.Error())
		return
	}
	fmt.Fprintln(u.Err, u.Paint(Red, "error:")+" "+err.Error())
}

// JSON prints v as indented JSON.
func (u *UI) JSON(v any) error {
	w := u.Out
	if u.machine {
		w = u.stdout
		u.wroteJS = true
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// Status colors a status word: ok, fail, warn, skip and friends.
func (u *UI) Status(s string) string {
	switch s {
	case "ok", "live", "up", "match", "yes", "written", "same", "ready":
		return u.Paint(Green, s)
	case "fail", "missing", "mismatch", "error", "down", "no", "conflict":
		return u.Paint(Red, s)
	case "warn", "sunset", "stale", "changed", "pending", "new", "removed":
		return u.Paint(Orange, s)
	case "upcoming", "planned", "install", "deploying":
		return u.Paint(Fuschia, s)
	case "skip", "archived", "draft", "approved", "-", "n/a":
		return u.Paint(Grey, s)
	}
	return s
}

// Table prints rows under a header and a row of "=" underlines, aligned on
// visible width so colored and CJK cells line up.
func (u *UI) Table(head []string, rows [][]string) {
	cols := len(head)
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	width := make([]int, cols)
	measure := func(r []string) {
		for i, c := range r {
			if w := Width(c); w > width[i] {
				width[i] = w
			}
		}
	}
	under := make([]string, len(head))
	for i, h := range head {
		under[i] = strings.Repeat("=", Width(h))
	}
	measure(head)
	for _, r := range rows {
		measure(r)
	}
	line := func(r []string, style func(string) string) {
		var b strings.Builder
		for i, c := range r {
			cell := c
			if style != nil {
				cell = style(c)
			}
			b.WriteString(cell)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", width[i]-Width(c)+2))
			}
		}
		fmt.Fprintln(u.Out, strings.TrimRight(b.String(), " "))
	}
	line(head, u.Bold)
	line(under, u.Dim)
	for _, r := range rows {
		line(r, nil)
	}
}

// KV prints aligned key/value pairs like the pico TUI info panes.
func (u *UI) KV(pairs [][2]string) {
	w := 0
	for _, p := range pairs {
		if n := Width(p[0]); n > w {
			w = n
		}
	}
	for _, p := range pairs {
		fmt.Fprintf(u.Out, "%s%s%s\n", u.Dim(p[0]), strings.Repeat(" ", w-Width(p[0])+2), p[1])
	}
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

// Width is the number of terminal cells s occupies: ANSI escapes count zero,
// East Asian wide runes count two.
func Width(s string) int {
	s = ansi.ReplaceAllString(s, "")
	n := 0
	for _, r := range s {
		n += runeWidth(r)
	}
	return n
}

func runeWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r >= 0x300 && r <= 0x36F: // combining diacritics
		return 0
	case r >= 0x1100 && r <= 0x115F,
		r >= 0x2E80 && r <= 0xA4CF,
		r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE30 && r <= 0xFE4F,
		r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x20000 && r <= 0x3FFFD:
		return 2
	}
	return 1
}
