// Package docexport converts reMarkable documents into PDF, PNG and SVG.
package docexport

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/ddvk/rmfakecloud/internal/rmrender"
)

// Page is one ordered page of a document.
type Page struct {
	ID     string
	Index  int
	Redir  *int
	RM     []byte
	LoadRM func() ([]byte, error)
}

// Data returns the page's .rm bytes.
func (p Page) Data() ([]byte, error) {
	if p.RM != nil {
		return p.RM, nil
	}
	if p.LoadRM != nil {
		return p.LoadRM()
	}
	return nil, nil
}

// PDFPageNumber returns the 1-based page number in the original PDF payload.
func (p Page) PDFPageNumber() int {
	n := p.Index + 1
	if p.Redir != nil && *p.Redir >= 0 {
		n = *p.Redir + 1
	}
	return n
}

// Document is the source data for one export.
type Document struct {
	Name     string
	FileType string
	Pages    []Page
	PDF      []byte
}

// Range is a 0-based inclusive page selection.
type Range struct {
	From int
	To   int
}

// ResolveRange validates a 0-based inclusive selection against the document.
func (d *Document) ResolveRange(from, to int) (Range, error) {
	if len(d.Pages) == 0 {
		return Range{}, errors.New("this document has no pages")
	}
	if from < 0 || to < 0 || from >= len(d.Pages) || to >= len(d.Pages) || from > to {
		return Range{}, fmt.Errorf("page range %d-%d is outside the document", from+1, to+1)
	}
	return Range{From: from, To: to}, nil
}

// RenderSVG renders one page to SVG.
func RenderSVG(p Page, transparent, embedFonts bool) ([]byte, error) {
	data, err := p.Data()
	if err != nil {
		return nil, err
	}
	opts := rmrender.Options{Transparent: transparent, EmbedFonts: embedFonts}
	if len(data) == 0 {
		return rmrender.RenderBlank(opts), nil
	}
	return rmrender.Render(data, opts)
}

// RenderPNG renders one page to PNG.
func RenderPNG(p Page, transparent bool, scale float64) ([]byte, error) {
	data, err := p.Data()
	if err != nil {
		return nil, err
	}
	opts := rmrender.Options{Transparent: transparent, Scale: scale}
	if len(data) == 0 {
		opts.EmbedFonts = false
	}
	return rmrender.RenderPNG(data, opts)
}

// ProgressFunc reports completed pages.
type ProgressFunc func(done, total int)

// RenderPDF writes the selected pages as a PDF.
func (d *Document) RenderPDF(ctx context.Context, rng Range, w io.Writer, progress ProgressFunc) error {
	return d.renderPDF(ctx, rng, w, progress)
}
