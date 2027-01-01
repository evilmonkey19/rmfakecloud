// Package rmrender renders reMarkable pages (.rm v3/v5/v6) to SVG.
package rmrender

import (
	"encoding/base64"
	"fmt"
	"html"
	"math"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/rm6"
	"github.com/juruen/rmapi/encoding/rm"
)

const (
	PageWidth  = 1404
	PageHeight = 1872
)

// Options controls SVG output.
type Options struct {
	// Transparent omits the white page background (used over PDF pages).
	Transparent bool
	// FontBaseURL is where the self-hosted fonts are served. Empty uses
	// "/fonts/".
	FontBaseURL string
	// EmbedFonts writes the font files into the SVG so exported files work
	// without the web UI's /fonts route.
	EmbedFonts bool
	// Scale is used by RenderPNG. Zero means 1.
	Scale float64
}

type svgBuilder struct {
	strings.Builder
	maxY float64
}

func (b *svgBuilder) grow(y float64) {
	if y > b.maxY {
		b.maxY = y
	}
}

func (b *svgBuilder) add(s string) { b.WriteString(s) }

func fnum(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	// 2 decimals is plenty for device coordinates and keeps SVGs small.
	s := fmt.Sprintf("%.2f", v)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "" || s == "-" {
		return "0"
	}
	return s
}

func xmlEsc(s string) string { return html.EscapeString(s) }

func colorFor(id int) string {
	switch id {
	case rm6.ColorBlack:
		return "#000000"
	case rm6.ColorGray:
		return "#808080"
	case rm6.ColorWhite:
		return "#ffffff"
	case rm6.ColorYellow:
		return "#f5d10d"
	case rm6.ColorGreen:
		return "#4ea64e"
	case rm6.ColorPink:
		return "#e84a8a"
	case rm6.ColorBlue:
		return "#2d6ae3"
	case rm6.ColorRed:
		return "#e53935"
	case rm6.ColorGrayOverlap:
		return "#808080"
	case rm6.ColorHighlight:
		return "#ffeb3b"
	case rm6.ColorGreen2:
		return "#7ec850"
	case rm6.ColorCyan:
		return "#4dd0e1"
	case rm6.ColorMagenta:
		return "#c84b9e"
	case rm6.ColorYellow2:
		return "#ffd54f"
	default:
		return "#000000"
	}
}

func rgbaColor(c *rm6.RGBA, fallback int) (string, float64) {
	if c == nil {
		return colorFor(fallback), 1
	}
	a := float64(c.A) / 255
	if c.A == 255 {
		a = 1
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B), a
}

func isEraserTool(tool int) bool {
	return tool == rm6.ToolEraser || tool == rm6.ToolEraserArea
}

func isHighlighterTool(tool int) bool {
	return tool == rm6.ToolHighlighter1 || tool == rm6.ToolHighlighter2 || tool == rm6.ToolShader
}

func defaultWidth(tool int) float64 {
	switch tool {
	case rm6.ToolHighlighter1, rm6.ToolHighlighter2:
		return 28
	case rm6.ToolMarker1, rm6.ToolMarker2:
		return 10
	case rm6.ToolPaintbrush1, rm6.ToolPaintbrush2:
		return 8
	case rm6.ToolShader:
		return 20
	case rm6.ToolCalligraphy:
		return 4
	default:
		return 2
	}
}

func lineWidth(points []rm6.Point, tool int) float64 {
	total, count := 0.0, 0
	for _, p := range points {
		if p.Width > 0 {
			total += float64(p.Width)
			count++
		}
	}
	if count == 0 {
		return defaultWidth(tool)
	}
	// v6 stores widths in quarter units (v1 floats are scaled by four when
	// parsed), so convert back to page units before drawing.
	w := total / float64(count) / 4
	if w < 0.5 {
		w = 0.5
	}
	return w
}

func pathForPoints(points []rm6.Point, mapX func(float64) float64) string {
	var sb strings.Builder
	n := len(points)
	if n == 0 {
		return ""
	}
	x0 := mapX(float64(points[0].X))
	y0 := float64(points[0].Y)
	sb.WriteString("M")
	sb.WriteString(fnum(x0))
	sb.WriteString(" ")
	sb.WriteString(fnum(y0))
	if n == 1 {
		return sb.String()
	}
	if n == 2 {
		sb.WriteString("L")
		sb.WriteString(fnum(mapX(float64(points[1].X))))
		sb.WriteString(" ")
		sb.WriteString(fnum(float64(points[1].Y)))
		return sb.String()
	}
	// Catmull-Rom to cubic Bezier for smooth ink.
	for i := 0; i < n-1; i++ {
		p0 := points[i]
		if i > 0 {
			p0 = points[i-1]
		}
		p1 := points[i]
		p2 := points[i+1]
		p3 := points[i+1]
		if i+2 < n {
			p3 = points[i+2]
		}
		c1x := float64(p1.X) + (float64(p2.X)-float64(p0.X))/6
		c1y := float64(p1.Y) + (float64(p2.Y)-float64(p0.Y))/6
		c2x := float64(p2.X) - (float64(p3.X)-float64(p1.X))/6
		c2y := float64(p2.Y) - (float64(p3.Y)-float64(p1.Y))/6
		sb.WriteString("C")
		sb.WriteString(fnum(mapX(c1x)))
		sb.WriteString(" ")
		sb.WriteString(fnum(c1y))
		sb.WriteString(" ")
		sb.WriteString(fnum(mapX(c2x)))
		sb.WriteString(" ")
		sb.WriteString(fnum(c2y))
		sb.WriteString(" ")
		sb.WriteString(fnum(mapX(float64(p2.X))))
		sb.WriteString(" ")
		sb.WriteString(fnum(float64(p2.Y)))
	}
	return sb.String()
}

func maxYPoints(points []rm6.Point, maxY float64) float64 {
	for _, p := range points {
		w := float64(p.Width) / 8
		if w < 1 {
			w = 1
		}
		if y := float64(p.Y) + w; y > maxY {
			maxY = y
		}
	}
	return maxY
}

func renderStroke(b *svgBuilder, d string, width float64, color string, opacity float64, tool int, mapX func(float64) float64, points []rm6.Point) {
	if d == "" {
		return
	}
	if len(points) == 1 {
		x := mapX(float64(points[0].X))
		y := float64(points[0].Y)
		r := width / 2
		fmt.Fprintf(&b.Builder, `<circle cx="%s" cy="%s" r="%s" fill="%s"`, fnum(x), fnum(y), fnum(r), color)
		if opacity < 0.999 {
			fmt.Fprintf(&b.Builder, ` fill-opacity="%s"`, fnum(opacity))
		}
		b.add("/>")
		return
	}
	linecap := "round"
	linejoin := "round"
	if tool == rm6.ToolHighlighter1 || tool == rm6.ToolHighlighter2 {
		linecap = "round"
		linejoin = "round"
	}
	fmt.Fprintf(&b.Builder, `<path d="%s" fill="none" stroke="%s" stroke-width="%s" stroke-linecap="%s" stroke-linejoin="%s"`, d, color, fnum(width), linecap, linejoin)
	if opacity < 0.999 {
		fmt.Fprintf(&b.Builder, ` stroke-opacity="%s"`, fnum(opacity))
	}
	b.add("/>")
}

type v6Ink struct {
	line  *rm6.LineItemBlock
	glyph *rm6.GlyphItemBlock
	order int
}

func renderV6(data []byte, opts Options, g *Graphics) ([]byte, error) {
	doc, err := rm6.Parse(data)
	if err != nil {
		return nil, err
	}
	scene := doc.Scene()
	b := &svgBuilder{maxY: PageHeight}
	mapX := func(x float64) float64 { return x + PageWidth/2 }
	var highlights []v6Ink
	var inks []v6Ink
	idx := 0
	scene.WalkVisible(func(child *rm6.SceneChild) bool {
		if child.Line != nil && child.Line.Line != nil {
			l := child.Line.Line
			if len(l.Points) > 0 && !isEraserTool(l.Tool) {
				item := v6Ink{line: child.Line, order: idx}
				if isHighlighterTool(l.Tool) {
					highlights = append(highlights, item)
				} else {
					inks = append(inks, item)
				}
				b.grow(maxYPoints(l.Points, b.maxY))
				idx++
			}
		} else if child.Glyph != nil && child.Glyph.Glyph != nil {
			highlights = append(highlights, v6Ink{glyph: child.Glyph, order: idx})
			for _, r := range child.Glyph.Glyph.Rectangles {
				b.grow(r.Y + r.H)
			}
			idx++
		}
		return true
	})
	// Build text layout first so the page height accounts for it.
	var textSVG strings.Builder
	if scene.RootText != nil {
		textHeight := layoutTextV6(&textSVG, &scene.RootText.Value, b)
		_ = textHeight
	}

	// Highlights go first, multiplied under the ink.
	if len(highlights) > 0 {
		b.add(`<g class="highlights" style="mix-blend-mode:multiply">`)
		for _, item := range highlights {
			if item.glyph != nil && item.glyph.Glyph != nil {
				g := item.glyph.Glyph
				color, alpha := rgbaColor(g.ColorRGBA, g.Color)
				if alpha >= 0.999 {
					alpha = 0.45
				} else {
					alpha = math.Min(1, alpha*1.25)
				}
				for _, r := range g.Rectangles {
					x := mapX(r.X)
					fmt.Fprintf(&b.Builder, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s" fill-opacity="%s"/>`,
						fnum(x), fnum(r.Y), fnum(r.W), fnum(r.H), color, fnum(alpha))
				}
			}
			if item.line != nil && item.line.Line != nil {
				l := item.line.Line
				color, alpha := rgbaColor(l.ColorRGBA, l.Color)
				if l.ColorRGBA == nil || l.ColorRGBA.A == 255 {
					alpha = 0.45
				}
				width := lineWidth(l.Points, l.Tool)
				d := pathForPoints(l.Points, mapX)
				renderStroke(b, d, width, color, alpha, l.Tool, mapX, l.Points)
			}
		}
		b.add("</g>")
	}

	b.add(textSVG.String())

	if len(inks) > 0 {
		b.add(`<g class="ink">`)
		for _, item := range inks {
			l := item.line.Line
			color, alpha := rgbaColor(l.ColorRGBA, l.Color)
			width := lineWidth(l.Points, l.Tool)
			d := pathForPoints(l.Points, mapX)
			renderStroke(b, d, width, color, alpha, l.Tool, mapX, l.Points)
		}
		b.add("</g>")
	}

	return finishSVG(b, g, opts)
}

func finishSVG(b *svgBuilder, g *Graphics, opts Options) ([]byte, error) {
	height := int(math.Ceil(b.maxY))
	if height < PageHeight {
		height = PageHeight
	}
	x, y, width := 0, 0, PageWidth
	if !opts.Transparent {
		x, y, width, height = g.X, g.Y, g.Width, g.Height
	}
	base := opts.FontBaseURL
	if base == "" {
		base = "/fonts/"
	}
	fontURL := func(name string) string {
		url := base + name
		if opts.EmbedFonts {
			if b, err := FontFile(name); err == nil {
				url = "data:font/ttf;base64," + base64.StdEncoding.EncodeToString(b)
			}
		}
		return url
	}
	sansURL := fontURL("inter.ttf")
	italicURL := fontURL("inter-italic.ttf")
	serifURL := fontURL("caladea-regular.ttf")
	serifItalicURL := fontURL("caladea-italic.ttf")
	serifBoldURL := fontURL("caladea-bold.ttf")
	serifBoldItalicURL := fontURL("caladea-bolditalic.ttf")
	var out strings.Builder
	fmt.Fprintf(&out, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="%d %d %d %d" role="img" aria-label="Page" style="text-rendering:geometricPrecision">`, width, height, x, y, width, height)
	out.WriteString(`<style>`)
	fmt.Fprintf(&out, `@font-face{font-family:'RM Sans';src:url('%s') format('truetype');font-weight:100 900;font-style:normal}`+"\n", sansURL)
	fmt.Fprintf(&out, `@font-face{font-family:'RM Sans';src:url('%s') format('truetype');font-weight:100 900;font-style:italic}`+"\n", italicURL)
	fmt.Fprintf(&out, `@font-face{font-family:'RM Serif';src:url('%s') format('truetype');font-weight:400;font-style:normal}`+"\n", serifURL)
	fmt.Fprintf(&out, `@font-face{font-family:'RM Serif';src:url('%s') format('truetype');font-weight:400;font-style:italic}`+"\n", serifItalicURL)
	fmt.Fprintf(&out, `@font-face{font-family:'RM Serif';src:url('%s') format('truetype');font-weight:700;font-style:normal}`+"\n", serifBoldURL)
	fmt.Fprintf(&out, `@font-face{font-family:'RM Serif';src:url('%s') format('truetype');font-weight:700;font-style:italic}`+"\n", serifBoldItalicURL)
	out.WriteString(`</style>`)
	if !opts.Transparent {
		fmt.Fprintf(&out, `<rect x="%d" y="%d" width="%d" height="%d" fill="#ffffff"/>`, x, y, width, height)
	}
	out.WriteString(b.String())
	out.WriteString(`</svg>`)
	return []byte(out.String()), nil
}

func renderLegacy(data []byte, opts Options, g *Graphics) ([]byte, error) {
	page := rm.New()
	if err := page.UnmarshalBinary(data); err != nil {
		return nil, err
	}
	b := &svgBuilder{maxY: PageHeight}
	mapX := func(x float64) float64 { return x }
	var highlights []rm.Line
	var inks []rm.Line
	for _, layer := range page.Layers {
		for _, line := range layer.Lines {
			if len(line.Points) == 0 {
				continue
			}
			if line.BrushType == rm.Eraser || line.BrushType == rm.EraseArea {
				continue
			}
			if line.BrushType == rm.Highlighter || line.BrushType == rm.HighlighterV5 {
				highlights = append(highlights, line)
			} else {
				inks = append(inks, line)
			}
			for _, p := range line.Points {
				w := float64(p.Width)
				if w <= 0 {
					w = 2
				}
				if y := float64(p.Y) + w/2; y > b.maxY {
					b.maxY = y
				}
			}
		}
	}
	convert := func(line rm.Line) ([]rm6.Point, float64) {
		pts := make([]rm6.Point, 0, len(line.Points))
		total, count := 0.0, 0
		for _, p := range line.Points {
			w := int(math.Round(float64(p.Width)))
			if w > 0 {
				total += float64(w)
				count++
			}
			pts = append(pts, rm6.Point{X: p.X, Y: p.Y, Width: w})
		}
		width := defaultWidth(int(line.BrushType))
		if count > 0 {
			width = total / float64(count)
		}
		if width < 1 {
			width = 1
		}
		return pts, width
	}
	legacyColor := func(c rm.BrushColor) string {
		switch c {
		case rm.Grey:
			return "#808080"
		case rm.White:
			return "#ffffff"
		default:
			return "#000000"
		}
	}
	if len(highlights) > 0 {
		b.add(`<g class="highlights" style="mix-blend-mode:multiply">`)
		for _, line := range highlights {
			pts, width := convert(line)
			if width < 10 {
				width = 20
			}
			d := pathForPoints(pts, mapX)
			color := "#ffeb3b"
			if line.BrushColor != rm.Black {
				color = legacyColor(line.BrushColor)
			}
			renderStroke(b, d, width, color, 0.45, int(line.BrushType), mapX, pts)
		}
		b.add("</g>")
	}
	if len(inks) > 0 {
		b.add(`<g class="ink">`)
		for _, line := range inks {
			pts, width := convert(line)
			d := pathForPoints(pts, mapX)
			renderStroke(b, d, width, legacyColor(line.BrushColor), 1, int(line.BrushType), mapX, pts)
		}
		b.add("</g>")
	}
	return finishSVG(b, g, opts)
}

// RenderBlank renders an empty page (white or transparent).
func RenderBlank(opts Options) []byte {
	b := &svgBuilder{maxY: PageHeight}
	g := &Graphics{Width: PageWidth, Height: PageHeight}
	out, _ := finishSVG(b, g, opts)
	return out
}

// Render renders a .rm page (v3, v5 or v6) to an SVG document.
func Render(data []byte, opts Options) ([]byte, error) {
	g, err := Extract(data, opts)
	if err != nil {
		return nil, err
	}
	version, err := rm6.ParseHeaderVersion(data)
	if err != nil {
		return nil, err
	}
	if version == 6 {
		return renderV6(data, opts, g)
	}
	return renderLegacy(data, opts, g)
}

// HasInk reports whether the page has visible content worth rendering.
func HasInk(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	version, err := rm6.ParseHeaderVersion(data)
	if err != nil {
		return false
	}
	if version == 6 {
		doc, err := rm6.Parse(data)
		if err != nil {
			return false
		}
		scene := doc.Scene()
		found := false
		scene.WalkVisible(func(child *rm6.SceneChild) bool {
			if child.Line != nil && child.Line.Line != nil {
				l := child.Line.Line
				if len(l.Points) > 0 && !isEraserTool(l.Tool) {
					found = true
					return false
				}
			}
			if child.Glyph != nil && child.Glyph.Glyph != nil && len(child.Glyph.Glyph.Rectangles) > 0 {
				found = true
				return false
			}
			return true
		})
		if found {
			return true
		}
		if scene.RootText != nil {
			td := scene.RootText.Value.BuildTextDocument()
			for _, p := range td.Paragraphs {
				if strings.TrimSpace(p.Text) != "" {
					return true
				}
			}
		}
		return false
	}
	page := rm.New()
	if err := page.UnmarshalBinary(data); err != nil {
		return false
	}
	for _, layer := range page.Layers {
		for _, line := range layer.Lines {
			if len(line.Points) == 0 {
				continue
			}
			if line.BrushType == rm.Eraser || line.BrushType == rm.EraseArea {
				continue
			}
			return true
		}
	}
	return false
}
