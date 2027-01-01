package rmrender

import (
	"math"
	"testing"
)

// curveLeft is the smallest x that a stroke drawn through the points reaches, without its width.
func curveLeft(points [][2]float32) float64 {
	at := func(i int) float64 { return float64(points[max(0, min(i, len(points)-1))][0]) }
	left := math.Inf(1)
	for i := 0; i+1 < len(points); i++ {
		a, b := at(i), at(i+1)
		c, d := a+(b-at(i-1))/6, b-(at(i+2)-a)/6
		for s := 0.0; s <= 1; s += 0.001 {
			r := 1 - s
			left = min(left, r*r*r*a+3*r*r*s*c+3*r*s*s*d+s*s*s*b)
		}
	}
	return left
}

func TestFrameContainsTheWholeCurve(t *testing.T) {
	for _, points := range [][][2]float32{
		{{700, 500}, {5, 500}, {5, 1000}},                // the curve goes past its points
		{{700, 500}, {25, 500}, {25, 1000}, {700, 1000}}, // to both sides
	} {
		for _, data := range [][]byte{makeLineDoc(penLine(points...)), legacyPage(5, points...)} {
			g, err := Extract(data, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if want := math.Floor(curveLeft(points) - 5); math.Abs(float64(g.X)-want) > 1 {
				t.Errorf("frame starts at %d, want %v", g.X, want)
			}
		}
	}
}
