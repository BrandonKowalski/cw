package ui

import (
	"fmt"
	"io"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/BrandonKowalski/cw/internal/library"
)

const (
	workingLimit   = 8
	redrawEvery    = 50 * time.Millisecond
	etaAfter       = 5
	progressHeight = 6
)

var steps = []struct{ phase, label string }{
	{"transcoding", "Transcode"},
	{"updating", "Update iPod"},
	{"writing database", "Database"},
	{"cleaning up", "Clean up"},
}

type working struct {
	label string
	tags  library.Tags
}

type Live struct {
	mu         sync.Mutex
	w          io.Writer
	size       func() (int, int)
	now        func() time.Time
	start      time.Time
	phaseStart time.Time
	drawn      time.Time
	step       int
	n, total   int
	work       []working
	last       []string
	closed     bool
}

func NewLive(w io.Writer, size func() (int, int), now func() time.Time) *Live {
	return &Live{w: w, size: size, now: now, start: now()}
}

func (l *Live) Phase(name string, total int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, s := range steps {
		if s.phase == name {
			l.step = i
		}
	}
	l.n, l.total, l.phaseStart, l.work = 0, total, l.now(), nil
	l.draw("")
}

func (l *Live) Start(label string, tags library.Tags) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.work = append(l.work, working{label, tags})
	l.draw("")
}

func (l *Live) Step(label string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.finish(label)
	if l.transcoding() || l.now().Sub(l.drawn) >= redrawEvery {
		l.draw("")
	}
}

func (l *Live) Fail(label string, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.finish(label)
	l.draw(red("failed: ") + clean(fmt.Sprintf("%s: %v", label, err)) + "\n")
}

func (l *Live) Note(msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.draw(yellow(clean(msg)) + "\n")
}

func (l *Live) Done() {
	l.Tick()
}

func (l *Live) Tick() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.draw("")
}

func (l *Live) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}
	l.closed = true
	w, _ := l.size()
	io.WriteString(l.w, l.rewind(w)+"\x1b[J")
}

func (l *Live) transcoding() bool {
	return steps[l.step].phase == "transcoding"
}

func (l *Live) finish(label string) {
	l.n++
	for i, t := range l.work {
		if t.label == label {
			l.work = append(l.work[:i], l.work[i+1:]...)
			return
		}
	}
}

func (l *Live) rewind(w int) string {
	rows := 0
	for _, line := range l.last {
		rows += max((lipgloss.Width(line)+w-1)/max(w, 1), 1)
	}
	if rows == 0 {
		return "\r"
	}
	return fmt.Sprintf("\r\x1b[%dA", rows)
}

func (l *Live) draw(above string) {
	if l.closed {
		io.WriteString(l.w, above)
		return
	}
	w, h := l.size()
	var b strings.Builder
	b.WriteString(l.rewind(w))
	if above != "" {
		b.WriteString("\x1b[J" + above)
	}
	l.last = l.view(w, h)
	for _, line := range l.last {
		b.WriteString("\x1b[2K" + line + "\n")
	}
	b.WriteString("\x1b[J")
	io.WriteString(l.w, b.String())
	l.drawn = l.now()
}

func (l *Live) view(w, h int) []string {
	width := PanelWidth(w)
	limit := (h - 1) / 2
	if width == 0 || limit < progressHeight {
		return []string{ansi.Truncate(fmt.Sprintf("%s  %d/%d", steps[l.step].label, l.n, l.total), max(w-1, 0), "")}
	}
	in := inner(width)
	frac := 1.0
	if l.total > 0 {
		frac = float64(l.n) / float64(l.total)
	}
	count := fmt.Sprintf("  %d/%d  %3.0f%%", l.n, l.total, frac*100)
	out := panel("Syncing to iPod", []string{
		l.stepLine(in),
		"",
		bar(frac, in-len(count)) + count,
		dim(l.timeLine(in)),
	}, width, heading)
	room := limit - progressHeight - 2
	rows := min(workingLimit, room)
	if len(l.work) > rows {
		rows = min(workingLimit, room-1)
	}
	if !l.transcoding() || len(l.work) == 0 || rows < 1 {
		return out
	}
	return append(out, panel("Working on", l.workLines(rows, in), width, heading)...)
}

func (l *Live) stepLine(in int) string {
	var parts []string
	for i, s := range steps {
		switch {
		case i < l.step:
			parts = append(parts, green("done")+" "+s.label)
		case i == l.step:
			parts = append(parts, cyan("now")+" "+heading(s.label))
		default:
			parts = append(parts, dim("next "+s.label))
		}
	}
	line := strings.Join(parts, "   ")
	if lipgloss.Width(line) > in {
		return fmt.Sprintf("Step %d of %d: %s", l.step+1, len(steps), heading(steps[l.step].label))
	}
	return line
}

func (l *Live) timeLine(in int) string {
	line := "Elapsed " + FormatDuration(l.now().Sub(l.start))
	if l.transcoding() && l.n >= etaAfter && l.n < l.total {
		spent := l.now().Sub(l.phaseStart)
		left := time.Duration(float64(spent) / float64(l.n) * float64(l.total-l.n))
		if about := "    About " + FormatDuration(left) + " left"; len(line)+len(about) <= in {
			line += about
		}
	}
	return line
}

func (l *Live) workLines(rows, in int) []string {
	shown := l.work[:min(rows, len(l.work))]
	artist := in / 3
	var out []string
	for _, t := range shown {
		title := t.tags.Title
		if title == "" {
			title = path.Base(t.label)
		} else if t.tags.TrackNumber > 0 {
			title = fmt.Sprintf("%02d %s", t.tags.TrackNumber, title)
		}
		out = append(out, cyan("▸")+" "+fit(t.tags.Artist, artist-1)+" "+fit(title, in-artist-2))
	}
	if more := len(l.work) - len(shown); more > 0 {
		out = append(out, dim(fmt.Sprintf("and %d more", more)))
	}
	return out
}
