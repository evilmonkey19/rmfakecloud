package search

import (
	"bytes"
	"context"
	"strings"

	"github.com/unidoc/unipdf/v3/extractor"
	pdf "github.com/unidoc/unipdf/v3/model"
)

func buildPDF(ctx context.Context, idx *Index, src Source, limits Limits) error {
	if src.PayloadHash == "" {
		return nil
	}
	data, err := src.Load(src.PayloadHash)
	if err != nil {
		return err
	}
	reader, err := pdf.NewPdfReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	count, err := reader.GetNumPages()
	if err != nil {
		return err
	}
	mapped := map[int]PageSource{}
	for _, p := range src.Pages {
		if p.SourcePage > 0 {
			mapped[p.SourcePage] = p
		}
	}
	maxBytes := limits.maxBytes()
	for n := 1; n <= count; n++ {
		if ctx.Err() != nil {
			return nil
		}
		number := n
		var tags []string
		if len(src.Pages) > 0 {
			p, ok := mapped[n]
			if !ok {
				continue
			}
			number = p.Number
			tags = p.Tags
		}
		page, err := reader.GetPage(n)
		if err != nil {
			continue
		}
		ex, err := extractor.New(page)
		if err != nil {
			continue
		}
		pageText, _, _, err := ex.ExtractPageText()
		if err != nil || pageText == nil {
			continue
		}
		idx.addPage(number, pageText.Text(), tags, maxBytes)
	}
	return nil
}

// PDFPageQueries selects pages of a PDF payload to locate matches on.
type PDFPageQuery struct {
	SourcePage int
	Query      string
}

// PDFPageResult carries marks for one source page.
type PDFPageResult struct {
	SourcePage int
	Rects      []Rect
}

// PDFMarks locates query matches on PDF pages and returns normalized boxes.
func PDFMarks(ctx context.Context, data []byte, queries []PDFPageQuery) ([]PDFPageResult, error) {
	if len(queries) == 0 || len(data) == 0 {
		return nil, nil
	}
	reader, err := pdf.NewPdfReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	results := make([]PDFPageResult, 0, len(queries))
	for _, q := range queries {
		if ctx.Err() != nil {
			break
		}
		if strings.TrimSpace(q.Query) == "" || q.SourcePage <= 0 {
			continue
		}
		page, err := reader.GetPage(q.SourcePage)
		if err != nil {
			continue
		}
		ex, err := extractor.New(page)
		if err != nil {
			continue
		}
		pageText, _, _, err := ex.ExtractPageText()
		if err != nil || pageText == nil {
			continue
		}
		text := pageText.Text()
		spans := FindSpans(text, q.Query)
		if len(spans) == 0 {
			continue
		}
		box, err := page.GetMediaBox()
		if err != nil || box == nil || box.Width() <= 0 || box.Height() <= 0 {
			continue
		}
		w, h := box.Width(), box.Height()
		marks := pageText.Marks().Elements()
		rects := make([]Rect, 0, len(spans))
		for _, span := range spans {
			found := false
			var x0, y0, x1, y1 float64
			for _, m := range marks {
				if m.Meta || strings.TrimSpace(m.Text) == "" {
					continue
				}
				start := m.Offset
				end := start + len(m.Text)
				if end <= span.Start || start >= span.End {
					continue
				}
				b := m.BBox
				if !found {
					x0, y0, x1, y1 = b.Llx, b.Lly, b.Urx, b.Ury
					found = true
				} else {
					if b.Llx < x0 {
						x0 = b.Llx
					}
					if b.Lly < y0 {
						y0 = b.Lly
					}
					if b.Urx > x1 {
						x1 = b.Urx
					}
					if b.Ury > y1 {
						y1 = b.Ury
					}
				}
			}
			if !found || x1 <= x0 || y1 <= y0 {
				continue
			}
			rects = append(rects, Rect{
				X: clamp01((x0 - box.Llx) / w),
				Y: clamp01((box.Ury - y1) / h),
				W: clamp01((x1 - x0) / w),
				H: clamp01((y1 - y0) / h),
			})
		}
		if len(rects) > 0 {
			results = append(results, PDFPageResult{SourcePage: q.SourcePage, Rects: rects})
		}
	}
	return results, nil
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
