package docexport

import (
	"bytes"
	"context"
	"math"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/rm6"
	"github.com/unidoc/unipdf/v3/contentstream"
	"github.com/unidoc/unipdf/v3/core"
	pdf "github.com/unidoc/unipdf/v3/model"
)

// inkPage is a v6 page with one stroke 10 page units wide, in page pixels from the top left corner.
func inkPage(t *testing.T, points ...[2]float32) []byte {
	t.Helper()
	line := &rm6.Line{Tool: rm6.ToolFineliner2, Color: rm6.ColorBlack}
	for _, p := range points {
		line.Points = append(line.Points, rm6.Point{X: p[0] - 702, Y: p[1], Width: 40})
	}
	doc := &rm6.Document{Blocks: []rm6.Block{&rm6.LineItemBlock{
		Header: rm6.BlockHeader{BlockType: 5, MinVersion: 2, CurrentVersion: 2},
		Item: rm6.SceneItemBase{ParentID: rm6.CrdtId{Part2: 1}, ItemID: rm6.CrdtId{Part1: 1, Part2: 10},
			HasValue: true, ItemType: 3},
		Line: line,
	}}}
	data, err := doc.Write()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func exportPages(t *testing.T, doc *Document) []*pdf.PdfPage {
	t.Helper()
	var out bytes.Buffer
	if err := doc.RenderPDF(context.Background(), Range{From: 0, To: len(doc.Pages) - 1}, &out, nil); err != nil {
		t.Fatal(err)
	}
	reader, err := pdf.NewPdfReader(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return reader.PageList
}

// pageSize and inkBox are in points; the ink box is what the page draws, after all transformations.
func pageSize(t *testing.T, page *pdf.PdfPage) (w, h float64) {
	t.Helper()
	box, err := page.GetMediaBox()
	if err != nil {
		t.Fatal(err)
	}
	return box.Urx - box.Llx, box.Ury - box.Lly
}

func inkBox(t *testing.T, page *pdf.PdfPage) (left, bottom, right, top float64) {
	t.Helper()
	content, err := page.GetAllContentStreams()
	if err != nil {
		t.Fatal(err)
	}
	ops, err := contentstream.NewContentStreamParser(content).Parse()
	if err != nil {
		t.Fatal(err)
	}
	left, bottom, right, top = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	processor := contentstream.NewContentStreamProcessor(*ops)
	processor.AddHandler(contentstream.HandlerConditionEnumAllOperands, "",
		func(op *contentstream.ContentStreamOperation, gs contentstream.GraphicsState, _ *pdf.PdfPageResources) error {
			if op.Operand != "m" && op.Operand != "l" && op.Operand != "c" {
				return nil
			}
			values, err := core.GetNumbersAsFloat(op.Params)
			if err != nil {
				return err
			}
			for i := 0; i+1 < len(values); i += 2 {
				x, y := gs.CTM.Transform(values[i], values[i+1])
				left, right = math.Min(left, x), math.Max(right, x)
				bottom, top = math.Min(bottom, y), math.Max(top, y)
			}
			return nil
		})
	if err := processor.Process(page.Resources); err != nil {
		t.Fatal(err)
	}
	return left, bottom, right, top
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.6 }

const pointsPerPixel = 594.0 / 1872

func TestPDFPageGrowsWithTheFrame(t *testing.T) {
	pages := exportPages(t, &Document{FileType: "notebook", Pages: []Page{
		{ID: "a", RM: inkPage(t, [2]float32{100, 100}, [2]float32{1300, 1800})},
		{ID: "b", Index: 1, RM: inkPage(t, [2]float32{-95, -45}, [2]float32{1499, 1967})},
	}})
	if w, h := pageSize(t, pages[0]); w != 445 || h != 594 {
		t.Errorf("normal page is %vx%v, want 445x594", w, h)
	}
	w, h := pageSize(t, pages[1])
	if !near(w, 1604*pointsPerPixel) || !near(h, 2022*pointsPerPixel) {
		t.Errorf("large page is %vx%v, want %vx%v", w, h, 1604*pointsPerPixel, 2022*pointsPerPixel)
	}
	left, bottom, right, top := inkBox(t, pages[1])
	if !near(left, 5*pointsPerPixel) || !near(top, h-5*pointsPerPixel) ||
		!near(right-left, 1594*pointsPerPixel) || !near(top-bottom, 2012*pointsPerPixel) {
		t.Errorf("ink box %v,%v %v,%v on a %vx%v page", left, bottom, right, top, w, h)
	}
}
