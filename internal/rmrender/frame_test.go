package rmrender

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/rm6"
)

// penLine is a fineliner stroke 10 page units wide, in page pixels from the top left corner.
func penLine(points ...[2]float32) *rm6.Line {
	line := &rm6.Line{Tool: rm6.ToolFineliner2, Color: rm6.ColorBlack}
	for _, p := range points {
		line.Points = append(line.Points, rm6.Point{X: p[0] - PageWidth/2, Y: p[1], Width: 40})
	}
	return line
}

// legacyPage is a v3 or v5 page with one fineliner stroke 10 page units wide.
func legacyPage(version int, points ...[2]float32) []byte {
	page := []byte(fmt.Sprintf("reMarkable .lines file, version=%d          ", version))
	u32 := func(v uint32) { page = binary.LittleEndian.AppendUint32(page, v) }
	f32 := func(v float32) { u32(math.Float32bits(v)) }
	for _, v := range []uint32{1, 1, 4, 0, 0} { // layers, lines, fineliner, black, padding
		u32(v)
	}
	f32(2)
	if version == 5 {
		f32(0)
	}
	u32(uint32(len(points)))
	for _, p := range points {
		for _, v := range []float32{p[0], p[1], 0, 0, 10, 0.5} {
			f32(v)
		}
	}
	return page
}

func checkFrame(t *testing.T, name string, data []byte, x, y, w, h int) {
	t.Helper()
	g, err := Extract(data, Options{})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if g.X != x || g.Y != y || g.Width != w || g.Height != h {
		t.Errorf("%s: frame %d,%d %dx%d, want %d,%d %dx%d", name, g.X, g.Y, g.Width, g.Height, x, y, w, h)
	}
	svg, err := Render(data, Options{})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	start := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="%d %d %d %d"`, w, h, x, y, w, h)
	if !strings.HasPrefix(string(svg), start) {
		t.Errorf("%s: SVG starts with %.120s, want %s", name, svg, start)
	}
	if paper := fmt.Sprintf(`<rect x="%d" y="%d" width="%d" height="%d" fill="#ffffff"/>`, x, y, w, h); !strings.Contains(string(svg), paper) {
		t.Errorf("%s: the paper does not fill the frame, want %s", name, paper)
	}
}

func TestFrameContainsStrokesBeyondTheEdges(t *testing.T) {
	for _, c := range []struct {
		name       string
		from, to   [2]float32
		x, y, w, h int
	}{
		{"inside", [2]float32{100, 100}, [2]float32{1300, 1800}, 0, 0, 1404, 1872},
		{"left", [2]float32{-95, 500}, [2]float32{300, 500}, -100, 0, 1504, 1872},
		{"right", [2]float32{300, 500}, [2]float32{1499, 500}, 0, 0, 1504, 1872},
		{"top", [2]float32{300, -45}, [2]float32{300, 500}, 0, -50, 1404, 1922},
		{"bottom", [2]float32{300, 500}, [2]float32{300, 1967}, 0, 0, 1404, 1972},
		{"all sides", [2]float32{-95, -45}, [2]float32{1499, 1967}, -100, -50, 1604, 2022},
	} {
		checkFrame(t, "v6 "+c.name, makeLineDoc(penLine(c.from, c.to)), c.x, c.y, c.w, c.h)
		for _, version := range []int{3, 5} {
			checkFrame(t, fmt.Sprintf("v%d %s", version, c.name), legacyPage(version, c.from, c.to), c.x, c.y, c.w, c.h)
		}
	}
}
