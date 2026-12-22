package ui

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestPanelWidth(t *testing.T) {
	for term, want := range map[int]int{0: 0, 39: 0, 40: 40, 80: 80, 100: 100, 240: 100} {
		if got := PanelWidth(term); got != want {
			t.Errorf("PanelWidth(%d) = %d, want %d", term, got, want)
		}
	}
}

func TestFit(t *testing.T) {
	cases := []struct {
		in   string
		w    int
		want string
	}{
		{"abc", 5, "abc  "},
		{"abcdef", 5, "ab..."},
		{"Sigur Rós", 9, "Sigur Rós"},
		{"椎名林檎", 6, "椎... "},
		{"a\nb\tc", 5, "a b c"},
		{"a\x1b[31mb", 4, "ab  "},
	}
	for _, c := range cases {
		if got := fit(c.in, c.w); got != c.want {
			t.Errorf("fit(%q, %d) = %q, want %q", c.in, c.w, got, c.want)
		}
	}
	if got := fitEnd("Artist/Album/01 One.flac", 14); got != "...01 One.flac" {
		t.Errorf("fitEnd = %q", got)
	}
}

func TestBarClamps(t *testing.T) {
	for frac, filled := range map[float64]int{-1: 0, 0: 0, 0.5: 5, 1: 10, 3: 10} {
		got := bar(frac, 10)
		if strings.Count(got, "█") != filled || lipgloss.Width(got) != 10 {
			t.Errorf("bar(%v) = %q", frac, got)
		}
	}
}

func TestPanelAndPair(t *testing.T) {
	got := panel("Title", []string{"one", "椎名"}, 14, heading)
	want := []string{
		"╭─ Title ────╮",
		"│ one        │",
		"│ 椎名       │",
		"╰────────────╯",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	left := func(w int) []string { return []string{"a"} }
	right := func(w int) []string { return []string{"b", "c"} }
	wide := pair("L", left, "R", right, 76)
	if len(wide) != 4 {
		t.Fatalf("wide\n%s", strings.Join(wide, "\n"))
	}
	narrow := pair("L", left, "R", right, 75)
	if len(narrow) != 7 {
		t.Fatalf("narrow\n%s", strings.Join(narrow, "\n"))
	}
	for _, l := range wide {
		if lipgloss.Width(l) != 76 {
			t.Errorf("width %d: %s", lipgloss.Width(l), l)
		}
	}
	for _, l := range narrow {
		if lipgloss.Width(l) != 75 {
			t.Errorf("width %d: %s", lipgloss.Width(l), l)
		}
	}
	long := panel(strings.Repeat("x", 50), nil, 20, heading)
	if lipgloss.Width(long[0]) != 20 {
		t.Errorf("long title: %q", long[0])
	}
}

func TestWrapNeverTooWide(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	letters := []rune("abcdefgh  --//.,()椎é")
	for range 5000 {
		msg := make([]rune, 20+r.IntN(200))
		for i := range msg {
			msg[i] = letters[r.IntN(len(letters))]
		}
		for _, w := range []int{31, 36, 72} {
			for _, l := range wrap(string(msg), w) {
				if lipgloss.Width(l) > w {
					t.Fatalf("width %d over %d: %q", lipgloss.Width(l), w, l)
				}
			}
		}
	}
}

func TestWrap(t *testing.T) {
	for _, l := range wrap("no cover art for A/averyveryverylongfilename.flac: bad", 12) {
		if lipgloss.Width(l) > 12 {
			t.Errorf("too wide: %q", l)
		}
	}
	if got := wrap("a\nb", 10); len(got) != 1 || got[0] != "a b" {
		t.Errorf("wrap = %q", got)
	}
}
