package rmrender

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/rm6"
)

func refFixture(t *testing.T, name string) []byte {
	t.Helper()
	p := filepath.Join(os.Getenv("HOME"), "codes", "rmfakecloud-ref", "fixtures", "rmscene", name)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Skipf("fixture %s not available: %v", name, err)
	}
	return b
}

func makeLineDoc(line *rm6.Line) []byte {
	doc := &rm6.Document{Blocks: []rm6.Block{
		&rm6.LineItemBlock{
			Header: rm6.BlockHeader{BlockType: 5, MinVersion: 2, CurrentVersion: 2},
			Item: rm6.SceneItemBase{
				ParentID: rm6.CrdtId{Part1: 0, Part2: 1},
				ItemID:   rm6.CrdtId{Part1: 1, Part2: 10},
				HasValue: true, ItemType: 3,
			},
			Line: line,
		},
	}}
	b, err := doc.Write()
	if err != nil {
		panic(err)
	}
	return b
}

func TestRenderTypedText(t *testing.T) {
	data := refFixture(t, "Normal_AB.rm")
	svg, err := Render(data, Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := string(svg)
	for _, want := range []string{`<svg`, `width="1404"`, `height="1872"`, `<rect`, `fill="#ffffff"`, `>AB<`, `RM Serif`} {
		if !strings.Contains(s, want) {
			t.Errorf("SVG missing %q", want)
		}
	}
	if !HasInk(data) {
		t.Error("typed page should have ink")
	}
}

func TestRenderTransparentAndHiddenLayer(t *testing.T) {
	data := refFixture(t, "Normal_A_stroke_2_layers_v3.3.2.rm")
	tr, err := Render(data, Options{Transparent: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(tr), `fill="#ffffff"`) {
		t.Error("transparent SVG should not have white background")
	}
	doc, err := rm6.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	scene := doc.Scene()
	hidden := 0
	for _, g := range scene.Groups {
		if g.NodeID == (rm6.CrdtId{Part1: 1, Part2: 68}) {
			g.Visible.Value = false
			hidden++
		}
	}
	if hidden != 1 {
		t.Fatalf("expected to hide one layer, got %d", hidden)
	}
	// Apply visibility by updating the TreeNodeBlock in the document.
	for _, b := range doc.Blocks {
		if tb, ok := b.(*rm6.TreeNodeBlock); ok && tb.Group.NodeID == (rm6.CrdtId{Part1: 1, Part2: 68}) {
			tb.Group.Visible.Value = false
		}
	}
	modified, err := doc.Write()
	if err != nil {
		t.Fatal(err)
	}
	hiddenSVG, err := Render(modified, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(hiddenSVG), "<path") >= strings.Count(string(tr), "<path") {
		t.Errorf("hidden layer still rendered: hidden %d vs all %d",
			strings.Count(string(hiddenSVG), "<path"), strings.Count(string(tr), "<path"))
	}
}

func TestRenderHighlighterAndEraser(t *testing.T) {
	hl := &rm6.Line{
		Tool: rm6.ToolHighlighter2, Color: rm6.ColorHighlight,
		Points:    []rm6.Point{{X: -100, Y: 100, Width: 30}, {X: 100, Y: 100, Width: 30}},
		ColorRGBA: &rm6.RGBA{R: 255, G: 237, B: 117, A: 255},
	}
	svg, err := Render(makeLineDoc(hl), Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := string(svg)
	if !strings.Contains(s, `class="highlights"`) || !strings.Contains(s, "mix-blend-mode:multiply") {
		t.Errorf("highlighter not in multiply group: %s", s)
	}
	eraser := &rm6.Line{
		Tool:   rm6.ToolEraser,
		Points: []rm6.Point{{X: -100, Y: 100, Width: 10}, {X: 100, Y: 100, Width: 10}},
	}
	esvg, err := Render(makeLineDoc(eraser), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(esvg), "<path") || strings.Contains(string(esvg), "<circle") {
		t.Error("eraser stroke must not be drawn")
	}
	if HasInk(makeLineDoc(eraser)) {
		t.Error("eraser-only page should not report ink")
	}
}

func TestPageGrowsDownwards(t *testing.T) {
	line := &rm6.Line{
		Tool: rm6.ToolFineliner2, Color: rm6.ColorRed,
		Points: []rm6.Point{{X: -100, Y: 2000, Width: 10}, {X: 100, Y: 2050, Width: 10}},
	}
	svg, err := Render(makeLineDoc(line), Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := string(svg)
	if strings.Contains(s, `height="1872"`) {
		t.Fatalf("page height did not grow: %s", s[:200])
	}
	if !strings.Contains(s, `stroke="#e53935"`) {
		t.Errorf("red colour missing")
	}
}

func TestRenderLegacyV3V5(t *testing.T) {
	for _, ver := range []int{3, 5} {
		var buf []byte
		header := "reMarkable .lines file, version=3          "
		if ver == 5 {
			header = "reMarkable .lines file, version=5          "
		}
		buf = append(buf, header...)
		u32 := func(v uint32) {
			buf = append(buf, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
		}
		f32 := func(v float32) {
			u32(uint32(float32bits(v)))
		}
		u32(1) // layers
		u32(1) // lines
		u32(4) // fineliner
		u32(0) // black
		u32(0) // padding
		f32(2) // brush size
		if ver == 5 {
			f32(0)
		}
		u32(2) // points
		for _, p := range [][2]float32{{200, 300}, {600, 400}} {
			f32(p[0])
			f32(p[1])
			f32(0)
			f32(0)
			f32(8)
			f32(0.5)
		}
		svg, err := Render(buf, Options{})
		if err != nil {
			t.Fatalf("v%d render: %v", ver, err)
		}
		if !strings.Contains(string(svg), "<path") || !strings.Contains(string(svg), `stroke="#000000"`) {
			t.Errorf("v%d SVG missing ink: %s", ver, svg)
		}
		if !HasInk(buf) {
			t.Errorf("v%d HasInk false", ver)
		}
	}
}

func float32bits(f float32) uint32 { return math.Float32bits(f) }
