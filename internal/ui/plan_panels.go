package ui

import (
	"fmt"
	"io"
	"path"

	"github.com/BrandonKowalski/cw/internal/library"
	"github.com/BrandonKowalski/cw/internal/plan"
	"github.com/BrandonKowalski/cw/internal/units"
)

const (
	albumLimit     = 20
	variousArtists = "Various Artists"
	unknownAlbum   = "Unknown album"
)

type change struct {
	label, mark string
	paint       func(string) string
	rows        []row
	bytes       int64
	sized       bool
	deletes     bool
}

type albumRow struct {
	c             *change
	artist, album string
	count, total  int
	bytes         int64
}

func RenderPlanPanels(w io.Writer, info PlanInfo, p *plan.Plan, verbose bool, width int) {
	if (p.Empty() || p.OnlyTouched()) && len(p.Failures) == 0 {
		fmt.Fprintln(w, green("Already in sync."))
		return
	}
	messagePanel(w, "Cannot sync", p.Blockers, width, red)
	messagePanel(w, "Unreadable", failureLines(p.Failures), width, red)

	changes := planChanges(p)
	printLines(w, pair("Changes", func(int) []string {
		return changeLines(changes, len(p.Unmanaged))
	}, "iPod after sync", func(in int) []string {
		return []string{
			fit("Tracks", 9) + FormatCount(p.TrackCountAfter),
			fit("Free", 9) + units.Size(p.FreeAfter),
			usageLine(info.Capacity, p.FreeAfter, in),
		}
	}, width))

	messagePanel(w, "Warnings", p.Warnings, width, yellow)
	if verbose {
		linesPanel(w, "Files", fileLines(changes, p.Unmanaged, inner(width)), width)
		return
	}
	linesPanel(w, "Albums", albumLines(groupAlbums(changes, info.DirTotals), inner(width)), width)
}

func planChanges(p *plan.Plan) []*change {
	add := &change{label: "Add", mark: "+", paint: green, sized: true}
	encode := &change{label: "Re-encode", mark: "~", paint: yellow, sized: true}
	retag := &change{label: "Retag", mark: "~", paint: yellow}
	del := &change{label: "Delete", mark: "-", paint: red, deletes: true}
	for _, it := range p.Items {
		c := add
		switch it.Kind {
		case plan.AudioUpdate:
			c = encode
		case plan.TagUpdate:
			c = retag
		}
		r := row{rel: it.Track.Entry.RelPath, tags: it.Track.Tags}
		if c.sized {
			r.bytes = plan.EstimateBytes(it.Track.Entry.Size)
			c.bytes += r.bytes
		}
		c.rows = append(c.rows, r)
	}
	for _, d := range p.Deletes {
		del.rows = append(del.rows, row{rel: d.RelPath, tags: d.Track.Tags})
	}
	return []*change{add, encode, retag, del}
}

func changeLines(changes []*change, unmanaged int) []string {
	var out []string
	for _, c := range changes {
		if len(c.rows) == 0 {
			continue
		}
		l := c.paint(fit(c.label, 12)) + fitRight(FormatCount(len(c.rows)), 6)
		if c.sized {
			l += "   ~" + units.Size(c.bytes)
		}
		out = append(out, l)
	}
	if unmanaged > 0 {
		out = append(out, red(fit("Not managed", 12))+fitRight(FormatCount(unmanaged), 6))
	}
	if len(out) == 0 {
		return []string{dim("Nothing to change")}
	}
	return out
}

func usageLine(capacity, free int64, in int) string {
	if capacity <= 0 {
		return ""
	}
	used := 1 - float64(free)/float64(capacity)
	return bar(used, in-6) + fitRight(fmt.Sprintf("%.0f%%", used*100), 6)
}

func groupAlbums(changes []*change, totals map[string]int) []albumRow {
	added, deleted := map[string]int{}, map[string]int{}
	for _, r := range changes[0].rows {
		added[path.Dir(r.rel)]++
	}
	for _, r := range changes[len(changes)-1].rows {
		deleted[path.Dir(r.rel)]++
	}
	mixed, seen := map[string]bool{}, map[string]string{}
	for _, c := range changes {
		for _, r := range c.rows {
			dir := path.Dir(r.rel)
			_, album := albumNames(r.tags, dir)
			if first, ok := seen[dir]; ok && first != album {
				mixed[dir] = true
			}
			seen[dir] = album
		}
	}
	var out []albumRow
	for _, c := range changes {
		index := map[[2]string]int{}
		for _, r := range c.rows {
			dir := path.Dir(r.rel)
			artist, album := albumNames(r.tags, dir)
			key := [2]string{dir, album}
			i, ok := index[key]
			if !ok {
				i = len(out)
				index[key] = i
				total := totals[dir]
				if c.deletes {
					total += deleted[dir] - added[dir]
				}
				if mixed[dir] {
					total = 0
				}
				out = append(out, albumRow{c: c, artist: artist, album: album, total: total})
			}
			a := &out[i]
			if a.artist != artist {
				a.artist = variousArtists
			}
			a.count++
			a.bytes += r.bytes
		}
	}
	return out
}

func albumNames(t library.Tags, dir string) (string, string) {
	artist, album := t.AlbumArtist, t.Album
	if artist == "" {
		artist = t.Artist
	}
	if album == "" && dir != "." {
		album = path.Base(dir)
	}
	if album == "" {
		album = unknownAlbum
	}
	return artist, album
}

func albumLines(albums []albumRow, in int) []string {
	const mark, count, size = 3, 12, 11
	names := in - mark - count
	sized := in >= 60
	if sized {
		names -= size
	}
	artist := names / 2
	var out []string
	for i, a := range albums {
		if i == albumLimit {
			return append(out, dim(fmt.Sprintf("and %s more", FormatCount(len(albums)-i))))
		}
		n := FormatCount(a.count)
		if a.count < a.total {
			n += " of " + FormatCount(a.total)
		}
		l := a.c.paint(fit(a.c.mark, mark)) + fit(a.artist, artist-1) + " " + fit(a.album, names-artist) + fitRight(n, count)
		if sized && a.c.sized {
			l += fitRight(units.Size(a.bytes), size)
		}
		out = append(out, l)
	}
	return out
}

func fileLines(changes []*change, unmanaged []string, in int) []string {
	var out []string
	for _, c := range changes {
		for _, r := range c.rows {
			out = append(out, c.paint(fit(c.mark, 3))+fitEnd(r.rel, in-3))
		}
	}
	for _, f := range unmanaged {
		out = append(out, red(fit("-", 3))+fitEnd(f, in-3))
	}
	return out
}

func failureLines(fs []plan.Failure) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, fmt.Sprintf("%s: %v", f.RelPath, f.Err))
	}
	return out
}

func messagePanel(w io.Writer, title string, msgs []string, width int, paint func(string) string) {
	if len(msgs) == 0 {
		return
	}
	var body []string
	for _, m := range msgs {
		body = append(body, wrap(m, inner(width))...)
	}
	printLines(w, panel(title, body, width, paint))
}

func linesPanel(w io.Writer, title string, body []string, width int) {
	if len(body) > 0 {
		printLines(w, panel(title, body, width, heading))
	}
}

func printLines(w io.Writer, lines []string) {
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
}
