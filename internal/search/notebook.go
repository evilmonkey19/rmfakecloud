package search

import (
	"context"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/rm6"
)

// NotebookPageText extracts typed text from a .rm v6 page.
func NotebookPageText(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	doc, err := rm6.Parse(data)
	if err != nil {
		return ""
	}
	scene := doc.Scene()
	var parts []string
	if scene.RootText != nil {
		td := scene.RootText.Value.BuildTextDocument()
		for _, p := range td.Paragraphs {
			if strings.TrimSpace(p.Text) != "" {
				parts = append(parts, p.Text)
			}
		}
	}
	for _, block := range doc.Blocks {
		if g, ok := block.(*rm6.GlyphItemBlock); ok && g.Glyph != nil && strings.TrimSpace(g.Glyph.Text) != "" {
			parts = append(parts, g.Glyph.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func buildNotebook(ctx context.Context, idx *Index, src Source, limits Limits) error {
	maxBytes := limits.maxBytes()
	for _, page := range src.Pages {
		if ctx.Err() != nil {
			return nil
		}
		if page.Number <= 0 {
			continue
		}
		var text string
		if page.Hash != "" {
			data, err := src.Load(page.Hash)
			if err == nil {
				text = NotebookPageText(data)
			}
		}
		idx.addPage(page.Number, text, page.Tags, maxBytes)
	}
	return nil
}
