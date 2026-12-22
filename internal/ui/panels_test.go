package ui

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/BrandonKowalski/cw/internal/apply"
	"github.com/BrandonKowalski/cw/internal/library"
	"github.com/BrandonKowalski/cw/internal/plan"
	"github.com/BrandonKowalski/cw/internal/state"
)

func item(k plan.Kind, rel, artist, album string) plan.Item {
	return plan.Item{Kind: k, Track: &library.Track{
		Entry: library.Entry{RelPath: rel, Size: 1000000},
		Tags:  library.Tags{Artist: artist, Album: album},
	}}
}

func samplePlan() *plan.Plan {
	return &plan.Plan{
		Items: []plan.Item{
			item(plan.Upload, "Bad Omens/One/01.flac", "Bad Omens", "One"),
			item(plan.Upload, "Bad Omens/One/02.flac", "Bad Omens", "One"),
			item(plan.AudioUpdate, "Beartooth/Two/01.flac", "Beartooth", "Two"),
			item(plan.TagUpdate, "Dayseeker/Three/01.flac", "Dayseeker", "Three\nwith a newline"),
		},
		Deletes: []plan.Delete{
			{RelPath: "Emarosa/Four/01.flac", Track: &state.Track{Tags: library.Tags{Artist: "Emarosa", Album: "Four"}}},
		},
		Warnings:        []string{"possible duplicate: Artist/Some Very Long Album Name: 01 Track.flac, 01 Track (1).flac, 01 Track (2).flac"},
		TrackCountAfter: 2614,
		FreeAfter:       183_100_000_000,
	}
}

func sampleInfo() PlanInfo {
	return PlanInfo{Mount: "/Volumes/iPod", Library: "/Music", Capacity: 255_700_000_000, DirTotals: map[string]int{
		"Bad Omens/One": 2, "Beartooth/Two": 12, "Dayseeker/Three": 1,
	}}
}

func planOut(p *plan.Plan, verbose bool, w int) string {
	var b bytes.Buffer
	RenderPlanPanels(&b, sampleInfo(), p, verbose, w)
	return b.String()
}

func checkWidth(t *testing.T, out string, w int) {
	t.Helper()
	for _, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if lipgloss.Width(l) > w {
			t.Errorf("width %d over %d: %s", lipgloss.Width(l), w, l)
		}
	}
}

func has(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, s := range wants {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q in:\n%s", s, out)
		}
	}
}

func hasNot(t *testing.T, out string, bad ...string) {
	t.Helper()
	for _, s := range bad {
		if strings.Contains(out, s) {
			t.Errorf("unexpected %q in:\n%s", s, out)
		}
	}
}

func TestPlanPanelsFitEveryWidth(t *testing.T) {
	p := samplePlan()
	p.Blockers = []string{"not enough space on iPod: need 300.0 GB, have 183.1 GB and that will not do"}
	p.Failures = []plan.Failure{{RelPath: strings.Repeat("long", 40) + ".flac", Err: errors.New("bad header")}}
	for _, w := range []int{100, 76, 75, 60, 40} {
		for _, v := range []bool{false, true} {
			out := planOut(p, v, w)
			checkWidth(t, out, w)
			has(t, out, "Cannot sync", "Unreadable", "Changes", "iPod after sync", "Warnings")
		}
	}
}

func TestPlanPanelsContent(t *testing.T) {
	out := planOut(samplePlan(), false, 100)
	has(t, out, "Add ", "Retag", "Re-encode", "Delete", "2,614", "183.1 GB", "28%", "~2.2 MB", "1 of 12", "+  Bad Omens", "~  Beartooth", "-  Emarosa", "Three with a newline")
	hasNot(t, out, "Not managed", "Cannot sync", "01.flac │")
	order := []string{"Changes", "Warnings", "Albums"}
	last := -1
	for _, s := range order {
		i := strings.Index(out, s)
		if i <= last {
			t.Fatalf("%s out of order:\n%s", s, out)
		}
		last = i
	}
}

func TestPlanPanelsPartialDelete(t *testing.T) {
	p := &plan.Plan{Deletes: []plan.Delete{{RelPath: "Beartooth/Two/09.flac", Track: &state.Track{Tags: library.Tags{Artist: "Beartooth", Album: "Two"}}}}}
	has(t, planOut(p, false, 100), "1 of 13")
}

func TestPlanPanelsRenameCountsAlbumOnce(t *testing.T) {
	p := &plan.Plan{
		Items:   []plan.Item{item(plan.Upload, "Beartooth/Two/01 New.flac", "Beartooth", "Two")},
		Deletes: []plan.Delete{{RelPath: "Beartooth/Two/01 Old.flac", Track: &state.Track{Tags: library.Tags{Artist: "Beartooth", Album: "Two"}}}},
	}
	out := planOut(p, false, 100)
	if strings.Count(out, "1 of 12") != 2 {
		t.Fatal(out)
	}
}

func TestPlanPanelsCapsAlbums(t *testing.T) {
	p := &plan.Plan{}
	for i := range 163 {
		p.Items = append(p.Items, item(plan.Upload, fmt.Sprintf("A/%03d/1.flac", i), "A", fmt.Sprintf("Album %03d", i)))
	}
	out := planOut(p, false, 100)
	has(t, out, "Album 019", "and 143 more")
	hasNot(t, out, "Album 020")
	out = planOut(p, true, 100)
	has(t, out, "Files", "A/162/1.flac")
	hasNot(t, out, "more")
}

func TestPlanPanelsMixedFolders(t *testing.T) {
	p := &plan.Plan{Items: []plan.Item{
		item(plan.Upload, "Comp/Hits/1.flac", "A", "Hits"),
		item(plan.Upload, "Comp/Hits/2.flac", "B", "Hits"),
		item(plan.Upload, "loose/x.flac", "", ""),
	}}
	out := planOut(p, false, 100)
	has(t, out, "Various Artists", "loose")
	if strings.Count(out, "Hits") != 1 {
		t.Fatal(out)
	}
}

func TestPlanPanelsSplitsAlbumsInOneFolder(t *testing.T) {
	p := &plan.Plan{Items: []plan.Item{
		item(plan.Upload, "Beck/1.flac", "Beck", "Odelay"),
		item(plan.Upload, "Beck/2.flac", "Beck", "Guero"),
		item(plan.Upload, "top.flac", "", ""),
	}}
	var b bytes.Buffer
	RenderPlanPanels(&b, PlanInfo{DirTotals: map[string]int{"Beck": 30, ".": 1}}, p, false, 100)
	has(t, b.String(), "Odelay", "Guero", "Unknown album")
	hasNot(t, b.String(), "of 30", variousArtists)
}

func TestPlanPanelsInSync(t *testing.T) {
	if out := planOut(&plan.Plan{}, false, 100); out != "Already in sync.\n" {
		t.Fatalf("%q", out)
	}
}

func TestPlanPanelsUnmanaged(t *testing.T) {
	p := &plan.Plan{Unmanaged: []string{"iPod_Control/Music/F00/AAAA.m4a"}}
	out := planOut(p, false, 100)
	has(t, out, "Not managed", "1")
	hasNot(t, out, "AAAA.m4a", "Albums")
	has(t, planOut(p, true, 100), "AAAA.m4a")
}

func TestReportPanels(t *testing.T) {
	r := apply.Report{Uploaded: 38, TagUpdated: 10, Deleted: 12, Elapsed: 112 * time.Second,
		Warnings: []string{"no cover art for a.flac: broken"},
		Failures: []plan.Failure{{RelPath: "b.flac", Err: errors.New("boom")}}}
	for _, w := range []int{100, 76, 60, 40} {
		var b bytes.Buffer
		RenderReportPanels(&b, "Synced in", r, &Storage{Tracks: 2614, Capacity: 255_700_000_000, Free: 183_100_000_000}, w)
		checkWidth(t, b.String(), w)
		has(t, b.String(), "Synced in 1m52s", "Added 38", "Retagged 10", "Deleted 12", "Failed 1", "2,614 tracks", "183.1 GB free", "b.flac: boom", "Warnings")
		hasNot(t, b.String(), "Re-encoded", "Not managed")
	}
	r.AudioUpdated, r.Unmanaged = 3, 4
	var b bytes.Buffer
	RenderReportPanels(&b, "Stopped after", r, nil, 100)
	has(t, b.String(), "Stopped after 1m52s", "Re-encoded 3", "Not managed 4")
	hasNot(t, b.String(), "tracks", "free")
}

func TestInfoPanels(t *testing.T) {
	i := Info{Mount: "/Volumes/iPod", Model: "xA446", Library: "/Users/someone/With A Long Path/Music", Tracks: 2588, Capacity: 255_700_000_000, Free: 183_900_000_000}
	for _, w := range []int{100, 76, 60, 40} {
		var b bytes.Buffer
		RenderInfoPanels(&b, i, w)
		checkWidth(t, b.String(), w)
		has(t, b.String(), "xA446", "/Volumes/iPod", "2,588 tracks", "Synced never", "183.9 GB free", "Path/Music")
	}
	var b bytes.Buffer
	i.Model, i.Library = "", ""
	RenderInfoPanels(&b, i, 100)
	hasNot(t, b.String(), "Model")
	checkWidth(t, b.String(), 100)
}
