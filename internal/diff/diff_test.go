package diff

import (
	"strings"
	"testing"
)

func TestLines(t *testing.T) {
	ops := Lines("a\nb\nc\n", "a\nx\nc\nd\n")
	var got []string
	for _, op := range ops {
		got = append(got, string(op.Kind)+op.Text)
	}
	if strings.Join(got, ",") != " a,-b,+x, c,+d" {
		t.Fatalf("ops = %v", got)
	}
	if !Changed(ops) || Changed(Lines("same\n", "same\n")) {
		t.Fatal("Changed")
	}
}

func TestUnified(t *testing.T) {
	a := strings.Repeat("keep\n", 10) + "old\n" + strings.Repeat("tail\n", 10)
	b := strings.Repeat("keep\n", 10) + "new\n" + strings.Repeat("tail\n", 10)
	out := Unified(Lines(a, b), 2, nil)
	want := "@@ -9,5 +9,5 @@\n keep\n keep\n-old\n+new\n tail\n tail\n"
	if out != want {
		t.Fatalf("got\n%s\nwant\n%s", out, want)
	}
}
