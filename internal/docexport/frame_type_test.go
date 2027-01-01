package docexport

import "testing"

// Old notebooks may have no file type.
func TestNotebookWithoutTypeGetsTheFrame(t *testing.T) {
	pages := exportPages(t, &Document{Pages: []Page{
		{ID: "side", RM: inkPage(t, [2]float32{-95, 300}, [2]float32{600, 300})},
	}})
	if w, _ := pageSize(t, pages[0]); w <= 446 {
		t.Errorf("width %v, want more than 445", w)
	}
}
