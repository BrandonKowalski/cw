package ui

import (
	"math"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	minPanelWidth = 40
	maxPanelWidth = 100
	pairWidth     = 76
	ellipsis      = "..."
)

func PanelWidth(term int) int {
	if term < minPanelWidth {
		return 0
	}
	return min(term, maxPanelWidth)
}

func inner(w int) int {
	return w - 4
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, ansi.Strip(s))
}

func pad(s string, w int) string {
	return s + strings.Repeat(" ", max(w-lipgloss.Width(s), 0))
}

func fit(s string, w int) string {
	return pad(ansi.Truncate(clean(s), w, ellipsis), w)
}

func fitRight(s string, w int) string {
	s = ansi.Truncate(clean(s), w, ellipsis)
	return strings.Repeat(" ", max(w-lipgloss.Width(s), 0)) + s
}

func fitEnd(s string, w int) string {
	s = clean(s)
	runes := []rune(s)
	if lipgloss.Width(s) <= w {
		return pad(s, w)
	}
	for len(runes) > 0 && lipgloss.Width(string(runes)) > w-len(ellipsis) {
		runes = runes[1:]
	}
	return pad(ellipsis+string(runes), w)
}

func wrap(s string, w int) []string {
	var out []string
	for _, l := range strings.Split(ansi.Wrap(clean(s), w, "/"), "\n") {
		out = append(out, strings.Split(ansi.Hardwrap(strings.TrimRight(l, " "), w, false), "\n")...)
	}
	return out
}

func bar(frac float64, w int) string {
	n := int(math.Round(min(max(frac, 0), 1) * float64(w)))
	return cyan(strings.Repeat("█", n)) + dim(strings.Repeat("░", w-n))
}

func panel(title string, body []string, w int, paint func(string) string) []string {
	title = ansi.Truncate(clean(title), w-6, ellipsis)
	fill := strings.Repeat("─", w-5-lipgloss.Width(title))
	out := []string{dim("╭─") + " " + paint(title) + " " + dim(fill+"╮")}
	for _, l := range body {
		out = append(out, dim("│")+" "+pad(l, inner(w))+" "+dim("│"))
	}
	return append(out, dim("╰"+strings.Repeat("─", w-2)+"╯"))
}

func pair(lt string, left func(int) []string, rt string, right func(int) []string, w int) []string {
	if w < pairWidth {
		return append(panel(lt, left(inner(w)), w, heading), panel(rt, right(inner(w)), w, heading)...)
	}
	lw := (w - 2) / 2
	rw := w - 2 - lw
	lb, rb := left(inner(lw)), right(inner(rw))
	for len(lb) < len(rb) {
		lb = append(lb, "")
	}
	for len(rb) < len(lb) {
		rb = append(rb, "")
	}
	l, r := panel(lt, lb, lw, heading), panel(rt, rb, rw, heading)
	for i := range l {
		l[i] += "  " + r[i]
	}
	return l
}
