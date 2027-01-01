package docexport

import "testing"

func TestEPUBPagesKeepTheirSize(t *testing.T) {
	pages := exportPages(t, &Document{FileType: "epub", Pages: []Page{
		{ID: "side", RM: inkPage(t, [2]float32{-95, 300}, [2]float32{600, 300})},
		{ID: "long", Index: 1, RM: inkPage(t, [2]float32{300, 100}, [2]float32{300, 2500})},
	}})
	for i, page := range pages {
		if w, h := pageSize(t, page); w != 445 || h != 594 {
			t.Errorf("page %d is %vx%v, want 445x594", i, w, h)
		}
		if _, _, _, top := inkBox(t, page); !near(top, 594-[]float64{300, 100}[i]*pointsPerPixel) {
			t.Errorf("page %d: the ink moved to %v", i, top)
		}
	}
}
