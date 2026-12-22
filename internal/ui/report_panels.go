package ui

import (
	"io"

	"github.com/charmbracelet/lipgloss"

	"github.com/BrandonKowalski/cw/internal/apply"
	"github.com/BrandonKowalski/cw/internal/units"
)

type Storage struct {
	Tracks         int
	Capacity, Free int64
}

func RenderReportPanels(w io.Writer, verb string, r apply.Report, s *Storage, width int) {
	counts := []struct {
		label  string
		n      int
		paint  func(string) string
		always bool
	}{
		{"Added", r.Uploaded, green, true},
		{"Retagged", r.TagUpdated, yellow, true},
		{"Re-encoded", r.AudioUpdated, yellow, false},
		{"Deleted", r.Deleted, red, true},
		{"Not managed", r.Unmanaged, red, false},
		{"Failed", len(r.Failures), red, true},
	}
	var items []string
	for _, c := range counts {
		if c.n == 0 && !c.always {
			continue
		}
		text := c.label + " " + FormatCount(c.n)
		if c.n == 0 {
			text = dim(text)
		} else {
			text = c.paint(text)
		}
		items = append(items, text)
	}
	body := flow(items, "     ", inner(width))
	if s != nil {
		body = append(body, "")
		tracks := FormatCount(s.Tracks) + " tracks"
		if inner(width) < 60 {
			body = append(body, tracks, storageLine(s.Capacity, s.Free, inner(width)))
		} else {
			body = append(body, tracks+"     "+storageLine(s.Capacity, s.Free, inner(width)-len(tracks)-5))
		}
	}
	paint := green
	if verb != "Synced in" || len(r.Failures) > 0 {
		paint = yellow
	}
	printLines(w, panel(verb+" "+FormatDuration(r.Elapsed), body, width, paint))
	messagePanel(w, "Warnings", r.Warnings, width, yellow)
	messagePanel(w, "Failed", failureLines(r.Failures), width, red)
}

func RenderInfoPanels(w io.Writer, i Info, width int) {
	printLines(w, pair("iPod", func(in int) []string {
		var out []string
		field := func(k, v string) {
			if v != "" {
				out = append(out, dim(fit(k, 10))+fitEnd(v, in-10))
			}
		}
		field("Model", i.Model)
		field("Mount", i.Mount)
		field("Library", i.Library)
		return out
	}, "Library", func(in int) []string {
		last := "never"
		if !i.LastSync.IsZero() {
			last = i.LastSync.Format("2006-01-02 15:04")
		}
		return []string{
			FormatCount(i.Tracks) + " tracks",
			dim("Synced") + " " + last,
			storageLine(i.Capacity, i.Free, in),
		}
	}, width))
}

func storageLine(capacity, free int64, in int) string {
	text := units.Size(free) + " free"
	if capacity <= 0 {
		return text
	}
	return bar(1-float64(free)/float64(capacity), min(in-len(text)-2, 40)) + "  " + text
}

func flow(items []string, sep string, w int) []string {
	var out []string
	line := ""
	for _, it := range items {
		switch {
		case line == "":
			line = it
		case lipgloss.Width(line)+len(sep)+lipgloss.Width(it) <= w:
			line += sep + it
		default:
			out = append(out, line)
			line = it
		}
	}
	return append(out, line)
}
