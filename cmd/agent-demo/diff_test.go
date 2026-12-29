package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

func render(rows []row) string {
	var out []string
	for _, r := range rows {
		out = append(out, fmt.Sprintf("%c%d,%d", " -+~"[r.kind], r.oldLine, r.newLine))
	}
	return strings.Join(out, " ")
}

func TestDiffLines(t *testing.T) {
	for _, c := range []struct{ name, old, new, want string }{
		{"equal", "a\nb\n", "a\nb\n", " 1,1  2,2"},
		{"both empty", "", "", ""},
		{"added", "a\nc\n", "a\nb\nc\n", " 1,1 +0,2  2,3"},
		{"removed", "a\nb\nc\n", "a\nc\n", " 1,1 -2,0  3,2"},
		{"edited", "a\nb\nc\n", "a\nB\nc\n", " 1,1 ~2,2  3,3"},
		{"edited and added", "a\nb\nc\n", "a\nB\nx\nc\n", " 1,1 ~2,2 +0,3  3,4"},
		{"a new file", "", "a\nb\n", "+0,1 +0,2"},
		{"a deleted file", "a\nb\n", "", "-1,0 -2,0"},
		{"no last line break", "a\nb", "a\nb\n", " 1,1 ~2,2"},
		{"other line breaks", "a\r\nb\r\n", "a\nb\r\n", "~1,1  2,2"},
		{"an empty line", "a\n\nb\n", "a\nb\n", " 1,1 -2,0  3,2"},
		{"moved", "a\nb\nc\nd\n", "d\na\nb\nc\n", "+0,1  1,2  2,3  3,4 -4,0"},
		{"repeated lines", "x\nx\na\nx\n", "x\na\nx\nx\n", ""},
	} {
		rows := diffLines(c.old, c.new)
		if got := render(rows); c.want != "" && got != c.want || c.want == "" && c.old == "" && got != "" {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		check(t, c.old, c.new, rows)
	}
}

// check applies the rows to the old text.
func check(t *testing.T, old, new string, rows []row) {
	t.Helper()
	var before, after strings.Builder
	oldLine, newLine := 0, 0
	for _, r := range rows {
		if r.kind != added {
			oldLine++
			before.WriteString(r.old)
			if r.oldLine != oldLine {
				t.Fatalf("line %d has the number %d", oldLine, r.oldLine)
			}
		}
		if r.kind != removed {
			newLine++
			after.WriteString(r.new)
			if r.newLine != newLine {
				t.Fatalf("new line %d has the number %d", newLine, r.newLine)
			}
		}
		if r.kind == same && r.old != r.new {
			t.Fatalf("%q and %q count as equal", r.old, r.new)
		}
		if r.kind == edited && r.old[:r.oldPart[0]]+r.new[r.newPart[0]:r.newPart[1]]+r.old[r.oldPart[1]:] != r.new {
			t.Fatalf("the changed parts of %q and %q are %v and %v", r.old, r.new, r.oldPart, r.newPart)
		}
	}
	if before.String() != old || after.String() != new {
		t.Fatalf("the rows of %q and %q give %q and %q", old, new, before.String(), after.String())
	}
}

func TestDiffRandomTexts(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 1000 {
		words := 2 + r.IntN(30)
		some := func() []string {
			out := make([]string, r.IntN(40))
			for i := range out {
				out[i] = fmt.Sprintf("việt %d", r.IntN(words))
			}
			return out
		}
		old := some()
		new := slices.Clone(old)
		for range r.IntN(8) {
			at := r.IntN(len(new) + 1)
			new = slices.Concat(new[:at], []string{fmt.Sprintf("Việt %d", r.IntN(words))}, new[min(at+r.IntN(3), len(new)):])
		}
		if r.IntN(4) == 0 {
			new = some()
		}
		ends := []string{"", "\n", "\r\n"}
		a, b := strings.Join(old, "\n")+ends[r.IntN(3)], strings.Join(new, "\n")+ends[r.IntN(3)]
		check(t, a, b, diffLines(a, b))
	}
}

func TestChangedPart(t *testing.T) {
	for _, c := range []struct{ old, new, from, to string }{
		{"việt", "Việt", "v", "V"},
		{"xin việt nam", "xin Việt nam", "v", "V"},
		{"tiê\u0301ng", "tiê\u0301\u0323ng", "ê\u0301", "ê\u0301\u0323"}, // marks belong to their letter
		{"ấy", "ậy", "ấ", "ậ"},                                           // which share bytes
		{"a👋🏽b", "a👋🏿b", "👋🏽", "👋🏿"},
		{strings.Repeat("🇻🇳", 9), strings.Repeat("🇻🇳", 8) + "🇻🇺", "🇻🇳", "🇻🇺"},
		{"abc", "abxc", "", "x"},
		{"aa", "aaa", "", "a"},
		{"a\r\n", "a\n", "\r\n", "\n"},
		{"", "a", "", "a"},
	} {
		a, b := changedPart(c.old, c.new)
		if from, to := c.old[a[0]:a[1]], c.new[b[0]:b[1]]; from != c.from || to != c.to {
			t.Errorf("%q to %q: %q became %q, want %q and %q", c.old, c.new, from, to, c.from, c.to)
		}
	}
}

func TestLongDiffIsFast(t *testing.T) {
	var different, repeated strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&different, "line %d\n", i)
		repeated.WriteString([]string{"{\n", "}\n", "\n"}[i%7%3])
	}
	old := syllables(5000, false)
	for name, new := range map[string]string{"edited": syllables(5000, true), "different": different.String(), "repeated": repeated.String()} {
		best := time.Hour
		for range 5 {
			start := time.Now()
			rows := diffLines(old, new)
			best = min(best, time.Since(start))
			check(t, old, new, rows)
		}
		t.Logf("%s: %v", name, best)
		if best > 50*time.Millisecond {
			t.Errorf("%s: 5,000 lines take %v", name, best)
		}
	}
	a, b := repeated.String(), strings.ReplaceAll(repeated.String(), "{\n}\n", "}\n{\n{\n")
	start := time.Now()
	check(t, a, b, diffLines(a, b))
	t.Logf("only repeated lines: %v", time.Since(start))
}

func TestManyMarksAreFast(t *testing.T) {
	marks := strings.Repeat("\u0301", 500_000)
	start := time.Now()
	a, b := changedPart("a"+marks+"b"+marks, "a"+marks+"c"+marks)
	if took := time.Since(start); took > 200*time.Millisecond || a != [2]int{1 + len(marks), 2 + 2*len(marks)} || b != a {
		t.Errorf("%v and %v after %v", a, b, took)
	}
}
