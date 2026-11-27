// Package diff renders line diffs of generated files for `cclan plan --diff`.
package diff

import (
	"fmt"
	"strings"
)

// Op is one line of a diff.
type Op struct {
	Kind byte // ' ', '-', '+'
	Text string
}

// Lines computes the line diff between a and b using a longest common
// subsequence table; generated files are small enough for O(n*m).
func Lines(a, b string) []Op {
	x := split(a)
	y := split(b)
	n, m := len(x), len(y)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var ops []Op
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case x[i] == y[j]:
			ops = append(ops, Op{' ', x[i]})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			ops = append(ops, Op{'-', x[i]})
			i++
		default:
			ops = append(ops, Op{'+', y[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, Op{'-', x[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, Op{'+', y[j]})
	}
	return ops
}

func split(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// Changed reports whether ops contain any change.
func Changed(ops []Op) bool {
	for _, op := range ops {
		if op.Kind != ' ' {
			return true
		}
	}
	return false
}

// Unified renders ops as unified-diff hunks with ctx lines of context.
// paint colors a line by its kind; it may be nil.
func Unified(ops []Op, ctx int, paint func(kind byte, line string) string) string {
	if paint == nil {
		paint = func(_ byte, l string) string { return l }
	}
	var b strings.Builder
	// Mark the lines to show: changes and their context.
	show := make([]bool, len(ops))
	for i, op := range ops {
		if op.Kind == ' ' {
			continue
		}
		for k := max(0, i-ctx); k <= min(len(ops)-1, i+ctx); k++ {
			show[k] = true
		}
	}
	aLine, bLine := 1, 1
	for i := 0; i < len(ops); {
		if !show[i] {
			if ops[i].Kind != '+' {
				aLine++
			}
			if ops[i].Kind != '-' {
				bLine++
			}
			i++
			continue
		}
		j := i
		aStart, bStart, aLen, bLen := aLine, bLine, 0, 0
		var body strings.Builder
		for ; j < len(ops) && show[j]; j++ {
			op := ops[j]
			body.WriteString(paint(op.Kind, string(op.Kind)+op.Text) + "\n")
			if op.Kind != '+' {
				aLen++
				aLine++
			}
			if op.Kind != '-' {
				bLen++
				bLine++
			}
		}
		fmt.Fprintf(&b, "%s\n", paint('@', fmt.Sprintf("@@ -%d,%d +%d,%d @@", aStart, aLen, bStart, bLen)))
		b.WriteString(body.String())
		i = j
	}
	return b.String()
}
