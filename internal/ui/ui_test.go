package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestWidth(t *testing.T) {
	cases := map[string]int{"abc": 3, "四海": 4, "\x1b[38;2;4;181;117mok\x1b[0m": 2, "é": 1, "": 0}
	for s, want := range cases {
		if got := Width(s); got != want {
			t.Errorf("Width(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestTableAlignsColoredAndWideCells(t *testing.T) {
	var out bytes.Buffer
	u := &UI{Out: &out, Err: &out, Color: true}
	u.Table([]string{"Name", "Phase"}, [][]string{{"四海", u.Status("live")}, {"lanna", u.Status("upcoming")}})
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("lines = %q", lines)
	}
	// Every row's second column starts at the same visible offset.
	col := -1
	for _, l := range lines {
		plain := ansi.ReplaceAllString(l, "")
		idx := strings.Index(plain, "  ")
		rest := strings.TrimLeft(plain[idx:], " ")
		offset := Width(plain[:len(plain)-len(rest)])
		if col == -1 {
			col = offset
		} else if offset != col {
			t.Fatalf("misaligned table:\n%s", ansi.ReplaceAllString(out.String(), ""))
		}
	}
}

func TestNoColor(t *testing.T) {
	var out bytes.Buffer
	u := &UI{Out: &out, Err: &out}
	if u.Paint(Green, "ok") != "ok" || u.Badge("cclan") != " cclan " {
		t.Fatal("color leaked without a terminal")
	}
	u.Title("cclan")
	if out.String() != "cclan\n=====\n" {
		t.Fatalf("title = %q", out.String())
	}
}
