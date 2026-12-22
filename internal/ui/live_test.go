package ui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BrandonKowalski/cw/internal/library"
)

type screen struct {
	w, h   int
	rows   [][]rune
	y, x   int
	writes int
}

func (s *screen) row(y int) []rune {
	for len(s.rows) <= y {
		s.rows = append(s.rows, nil)
	}
	return s.rows[y]
}

func (s *screen) Write(b []byte) (int, error) {
	s.writes++
	rs := []rune(string(b))
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; r {
		case '\r':
			s.x = 0
		case '\n':
			s.y++
			s.x = 0
			s.row(s.y)
		case '\x1b':
			i += 2
			num := ""
			for rs[i] >= '0' && rs[i] <= '9' || rs[i] == ';' {
				num += string(rs[i])
				i++
			}
			n, _ := strconv.Atoi(num)
			switch rs[i] {
			case 'A':
				if n > s.h-1 {
					n = s.h - 1
				}
				s.y = max(s.y-n, 0)
			case 'K':
				s.row(s.y)
				s.rows[s.y] = nil
			case 'J':
				s.row(s.y)
				s.rows = s.rows[:s.y+1]
				s.rows[s.y] = s.rows[s.y][:min(s.x, len(s.rows[s.y]))]
			}
		default:
			if s.x == s.w {
				s.y++
				s.x = 0
			}
			row := s.row(s.y)
			for len(row) <= s.x {
				row = append(row, ' ')
			}
			row[s.x] = r
			s.rows[s.y] = row
			s.x++
		}
	}
	return len(b), nil
}

func (s *screen) shrink(w int) {
	var rows [][]rune
	for i, r := range s.rows {
		if i == s.y {
			s.y = len(rows)
		}
		for len(r) > w {
			rows = append(rows, r[:w:w])
			r = r[w:]
		}
		rows = append(rows, r)
	}
	s.rows, s.w = rows, w
}

func (s *screen) String() string {
	var out []string
	for _, r := range s.rows {
		out = append(out, strings.TrimRight(string(r), " "))
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }

func newLive(w, h int) (*Live, *screen, *clock) {
	s := &screen{w: w, h: h}
	c := &clock{t: time.Unix(1000, 0)}
	return NewLive(s, func() (int, int) { return s.w, s.h }, c.now), s, c
}

func tags(artist string, n int, title string) library.Tags {
	return library.Tags{Artist: artist, TrackNumber: n, Title: title}
}

func TestLiveTranscoding(t *testing.T) {
	l, s, c := newLive(80, 24)
	l.Phase("transcoding", 38)
	l.Start("a", tags("Beartooth", 10, "Ten"))
	l.Start("b", tags("Dayseeker", 1, "One"))
	c.add(68 * time.Second)
	l.Step("a")
	out := s.String()
	has(t, out, "Syncing to iPod", "now Transcode", "next Update iPod", "next Database", "next Clean up", "1/38", "3%", "Elapsed 1m08s", "Working on", "Dayseeker", "01 One")
	hasNot(t, out, "Beartooth", "left")
	if strings.Count(out, "Syncing to iPod") != 1 {
		t.Fatal(out)
	}
	checkWidth(t, out, 80)
}

func TestLiveTimeLeftAfterFiveTracks(t *testing.T) {
	l, s, c := newLive(80, 24)
	l.Phase("transcoding", 10)
	for i := range 4 {
		c.add(10 * time.Second)
		l.Step(fmt.Sprint(i))
	}
	hasNot(t, s.String(), "left")
	c.add(10 * time.Second)
	l.Step("4")
	has(t, s.String(), "About 50s left")
	l.Done()
	c.add(time.Second)
	l.Phase("updating", 10)
	has(t, s.String(), "done Transcode", "now Update iPod")
	hasNot(t, s.String(), "left", "Working on")
}

func TestLiveFailuresAndNotesStayAbove(t *testing.T) {
	l, s, _ := newLive(80, 24)
	l.Phase("transcoding", 3)
	l.Start("bad.flac", tags("A", 1, "Bad"))
	l.Fail("bad.flac", errors.New(strings.Repeat("very long reason ", 10)))
	l.Note("hold on")
	out := s.String()
	has(t, out, "failed: bad.flac: very long reason", "hold on", "1/3")
	if strings.Index(out, "hold on") > strings.Index(out, "Syncing to iPod") || strings.Count(out, "Syncing to iPod") != 1 {
		t.Fatal(out)
	}
	l.Close()
	out = s.String()
	has(t, out, "failed: bad.flac", "hold on")
	hasNot(t, out, "Syncing", "╭", "╰")
	l.Tick()
	hasNot(t, s.String(), "Syncing")
}

func TestLiveResizeLeavesNothingBehind(t *testing.T) {
	l, s, c := newLive(100, 24)
	l.Phase("transcoding", 3)
	l.Start("a", tags("A", 1, "One"))
	for _, w := range []int{60, 41, 30} {
		s.shrink(w)
		c.add(time.Second)
		l.Tick()
		out := s.String()
		checkWidth(t, out, w)
		if strings.Count(out, "0/3") != 1 || strings.Count(out, "╭") > 2 {
			t.Fatalf("width %d:\n%s", w, out)
		}
	}
	l.Close()
	if s.String() != "" {
		t.Fatalf("left behind:\n%s", s.String())
	}
}

func TestLiveNarrowingWithManyTracks(t *testing.T) {
	check := func(h int, widths []int) {
		l, s, c := newLive(100, h)
		s.Write([]byte("history\n"))
		l.Phase("transcoding", 50)
		for i := range 12 {
			l.Start(fmt.Sprint(i), tags("Artist", i+1, "T"))
		}
		for _, w := range widths {
			s.shrink(w)
			c.add(time.Second)
			l.Tick()
			if strings.Count(s.String(), "0/50") != 1 {
				t.Fatalf("height %d widths %v at %d:\n%s", h, widths, w, s)
			}
		}
		l.Close()
		if s.String() != "history" {
			t.Fatalf("height %d widths %v left behind:\n%s", h, widths, s)
		}
	}
	var drag []int
	for w := 99; w >= 20; w -= 3 {
		drag = append(drag, w)
	}
	for h := 5; h <= 60; h++ {
		check(h, drag)
		for w := 50; w < 100; w += 7 {
			check(h, []int{w})
		}
	}
}

func TestLiveFitsHeight(t *testing.T) {
	for h := 3; h <= 40; h++ {
		l, s, c := newLive(80, h)
		l.Phase("transcoding", 50)
		for i := range 12 {
			l.Start(fmt.Sprint(i), tags("Artist", i+1, "T"))
		}
		c.add(time.Second)
		l.Tick()
		out := s.String()
		if n := len(strings.Split(out, "\n")); n > max((h-1)/2, 1) {
			t.Errorf("height %d used %d rows:\n%s", h, n, out)
		}
		has(t, out, "0/50")
		if h == 40 {
			has(t, out, "and 4 more", "08 T")
			hasNot(t, out, "09 T")
		}
	}
}

func TestLiveThrottlesRedraws(t *testing.T) {
	l, s, c := newLive(80, 24)
	l.Phase("cleaning up", 1000)
	before := s.writes
	for i := range 1000 {
		c.add(time.Millisecond)
		l.Step(fmt.Sprint(i))
	}
	if n := s.writes - before; n > 25 {
		t.Fatalf("%d redraws", n)
	}
	l.Done()
	has(t, s.String(), "1000/1000", "100%")
}

func TestLiveEmptyPhase(t *testing.T) {
	l, s, _ := newLive(80, 24)
	l.Phase("transcoding", 0)
	l.Done()
	l.Phase("updating", 2)
	has(t, s.String(), "done Transcode", "0/2")
	hasNot(t, s.String(), "NaN")
}

func TestLiveUntaggedTrackShowsFileName(t *testing.T) {
	l, s, _ := newLive(80, 24)
	l.Phase("transcoding", 1)
	l.Start("dir/mystery.flac", library.Tags{})
	has(t, s.String(), "mystery.flac")
}

func TestLiveDropsFinishedTrackWhenNextStartsFirst(t *testing.T) {
	l, s, _ := newLive(80, 24)
	l.Phase("transcoding", 5)
	l.Start("a", tags("Old", 1, "One"))
	l.Start("b", tags("New", 2, "Two"))
	l.Step("a")
	has(t, s.String(), "New", "1/5")
	hasNot(t, s.String(), "Old")
}

func TestLiveLongTimesFitNarrowPanels(t *testing.T) {
	for w := 40; w <= 50; w++ {
		l, s, c := newLive(w, 24)
		l.Phase("transcoding", 1000)
		c.add(11 * time.Hour)
		for i := range 6 {
			l.Step(fmt.Sprint(i))
		}
		c.add(time.Second)
		l.Tick()
		if n := len(strings.Split(s.String(), "\n")); n != 6 {
			t.Fatalf("width %d wrapped:\n%s", w, s.String())
		}
	}
}
