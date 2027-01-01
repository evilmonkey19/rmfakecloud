package rmrender

import (
	"bytes"
	"encoding/hex"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sync"

	"github.com/ddvk/rmfakecloud/internal/rm6"
	"github.com/juruen/rmapi/encoding/rm"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// StrokePoint is a point in SVG/page coordinates (origin top-left).
type StrokePoint struct {
	X, Y float64
}

// Stroke is one pen stroke of a page.
type Stroke struct {
	Points  []StrokePoint
	Width   float64
	Color   string
	Opacity float64
	Tool    int
}

// Rect is a filled rectangle (highlighter glyph block).
type Rect struct {
	X, Y, W, H float64
	Color      string
	Opacity    float64
}

// Graphics is a renderer-neutral description of a rendered page.
type Graphics struct {
	X, Y           int
	Width          int
	Height         int
	HighlightRects []Rect
	Highlights     []Stroke
	Inks           []Stroke
	Texts          []TextLine
}

type frame struct {
	left, top, right, bottom float64
}

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func (f *frame) growX(x float64) {
	if !finite(x) {
		return
	}
	if x < -PageWidth {
		x = -PageWidth
	}
	if x > 2*PageWidth {
		x = 2 * PageWidth
	}
	if x < f.left {
		f.left = x
	}
	if x > f.right {
		f.right = x
	}
}

func (f *frame) growY(y float64) {
	if !finite(y) {
		return
	}
	if y < -PageHeight {
		y = -PageHeight
	}
	if y < f.top {
		f.top = y
	}
	if y > f.bottom {
		f.bottom = y
	}
}

func (f *frame) growPoint(x, y, radius float64) {
	if !finite(x) || !finite(y) {
		return
	}
	if !finite(radius) || radius <= 0 {
		radius = 0
	}
	f.growX(x - radius)
	f.growX(x + radius)
	f.growY(y - radius)
	f.growY(y + radius)
}

func (f *frame) growRect(x, y, w, h float64) {
	if !finite(x) || !finite(y) || !finite(w) || !finite(h) {
		return
	}
	f.growX(x)
	f.growX(x + w)
	f.growY(y)
	f.growY(y + h)
}

func (f *frame) growStroke(points []StrokePoint, width float64) {
	radius := width / 2
	for _, p := range points {
		f.growPoint(p.X, p.Y, radius)
	}
	if len(points) < 3 {
		return
	}
	for i := 0; i+1 < len(points); i++ {
		p0 := points[i]
		if i > 0 {
			p0 = points[i-1]
		}
		p3 := points[i+1]
		if i+2 < len(points) {
			p3 = points[i+2]
		}
		f.growCurve(p0, points[i], points[i+1], p3, radius)
	}
}

// CurveControls returns the cubic Bezier control points for the Catmull-Rom segment from p1 to p2.
func CurveControls(p0, p1, p2, p3 StrokePoint) (c1, c2 StrokePoint) {
	c1 = StrokePoint{X: p1.X + (p2.X-p0.X)/6, Y: p1.Y + (p2.Y-p0.Y)/6}
	c2 = StrokePoint{X: p2.X - (p3.X-p1.X)/6, Y: p2.Y - (p3.Y-p1.Y)/6}
	return c1, c2
}

func (f *frame) growCurve(p0, p1, p2, p3 StrokePoint, radius float64) {
	c1, c2 := CurveControls(p0, p1, p2, p3)
	if !finite(c1.X) || !finite(c1.Y) || !finite(c2.X) || !finite(c2.Y) {
		return
	}
	minX, maxX := cubicExtrema(p1.X, c1.X, c2.X, p2.X)
	minY, maxY := cubicExtrema(p1.Y, c1.Y, c2.Y, p2.Y)
	f.growPoint(minX, minY, radius)
	f.growPoint(maxX, maxY, radius)
}

func cubicExtrema(p0, p1, p2, p3 float64) (float64, float64) {
	minValue, maxValue := p0, p3
	if minValue > maxValue {
		minValue, maxValue = maxValue, minValue
	}
	include := func(t float64) {
		if !(t > 0 && t < 1) {
			return
		}
		r := 1 - t
		v := r*r*r*p0 + 3*r*r*t*p1 + 3*r*t*t*p2 + t*t*t*p3
		if v < minValue {
			minValue = v
		}
		if v > maxValue {
			maxValue = v
		}
	}
	a := 3 * (-p0 + 3*p1 - 3*p2 + p3)
	b := 6 * (p0 - 2*p1 + p2)
	c := 3 * (p1 - p0)
	if !finite(a) || !finite(b) || !finite(c) {
		return minValue, maxValue
	}
	if math.Abs(a) < 1e-12 {
		if math.Abs(b) >= 1e-12 {
			include(-c / b)
		}
		return minValue, maxValue
	}
	discriminant := b*b - 4*a*c
	if discriminant < 0 || !finite(discriminant) {
		return minValue, maxValue
	}
	root := math.Sqrt(discriminant)
	include((-b + root) / (2 * a))
	include((-b - root) / (2 * a))
	return minValue, maxValue
}

func (f *frame) growText(lines []TextLine) {
	for _, line := range lines {
		textX := line.X
		if line.Serif {
			textX += headingOffsetX
		}
		width := 0.0
		for _, span := range line.Spans {
			width += measureString(line.Serif, line.FontSize, span.Text)
		}
		f.growRect(textX, line.Baseline-line.FontSize, width, line.FontSize+8)
		if line.Marker != "" {
			markerWidth := measureString(false, bodyFontSize, line.Marker)
			f.growRect(line.MarkerX, line.Baseline-bodyFontSize, markerWidth, bodyFontSize+8)
		}
		if line.Checkbox != nil {
			cb := line.Checkbox
			f.growRect(cb.X-1, cb.Y-1, cb.W+2, cb.H+2)
		}
	}
}

func (f *frame) result() (x, y, width, height int) {
	x = int(math.Floor(f.left))
	y = int(math.Floor(f.top))
	right := int(math.Ceil(f.right))
	bottom := int(math.Ceil(f.bottom))
	return x, y, right - x, bottom - y
}

func finishGraphics(g *Graphics, maxY float64, transparent bool) {
	height := int(math.Ceil(maxY))
	if height < PageHeight {
		height = PageHeight
	}
	if transparent {
		g.X, g.Y = 0, 0
		g.Width, g.Height = PageWidth, height
		return
	}
	f := frame{right: PageWidth, bottom: PageHeight}
	for _, rc := range g.HighlightRects {
		f.growRect(rc.X, rc.Y, rc.W, rc.H)
	}
	for _, st := range g.Highlights {
		f.growStroke(st.Points, st.Width)
	}
	for _, st := range g.Inks {
		f.growStroke(st.Points, st.Width)
	}
	f.growText(g.Texts)
	f.growY(maxY)
	g.X, g.Y, g.Width, g.Height = f.result()
}

func parseHexRGB(s string) (uint8, uint8, uint8) {
	s = stringsTrimPrefix(s, "#")
	if len(s) != 6 {
		return 0, 0, 0
	}
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 3 {
		return 0, 0, 0
	}
	return b[0], b[1], b[2]
}

func stringsTrimPrefix(s, p string) string {
	if len(s) >= len(p) && s[:len(p)] == p {
		return s[len(p):]
	}
	return s
}

func strokeFromLine(points []rm6.Point, width float64, color string, opacity float64, tool int, mapX func(float64) float64) Stroke {
	pts := make([]StrokePoint, 0, len(points))
	for _, p := range points {
		pts = append(pts, StrokePoint{X: mapX(float64(p.X)), Y: float64(p.Y)})
	}
	return Stroke{Points: pts, Width: width, Color: color, Opacity: opacity, Tool: tool}
}

func extractV6(data []byte, opts Options) (*Graphics, error) {
	doc, err := rm6.Parse(data)
	if err != nil {
		return nil, err
	}
	scene := doc.Scene()
	g := &Graphics{Width: PageWidth, Height: PageHeight}
	maxY := float64(PageHeight)
	type item struct {
		line  *rm6.LineItemBlock
		glyph *rm6.GlyphItemBlock
	}
	var highlights, inks []item
	scene.WalkVisible(func(child *rm6.SceneChild) bool {
		if child.Line != nil && child.Line.Line != nil {
			l := child.Line.Line
			if len(l.Points) > 0 && !isEraserTool(l.Tool) {
				if maxYPoints(l.Points, maxY) > maxY {
					maxY = maxYPoints(l.Points, maxY)
				}
				if isHighlighterTool(l.Tool) {
					highlights = append(highlights, item{line: child.Line})
				} else {
					inks = append(inks, item{line: child.Line})
				}
			}
		} else if child.Glyph != nil && child.Glyph.Glyph != nil {
			highlights = append(highlights, item{glyph: child.Glyph})
			for _, r := range child.Glyph.Glyph.Rectangles {
				if y := r.Y + r.H; y > maxY {
					maxY = y
				}
			}
		}
		return true
	})
	mapX := func(x float64) float64 { return x + PageWidth/2 }
	for _, it := range highlights {
		if it.glyph != nil && it.glyph.Glyph != nil {
			gl := it.glyph.Glyph
			cl, alpha := rgbaColor(gl.ColorRGBA, gl.Color)
			if alpha >= 0.999 {
				alpha = 0.45
			} else {
				alpha = math.Min(1, alpha*1.25)
			}
			for _, r := range gl.Rectangles {
				g.HighlightRects = append(g.HighlightRects, Rect{
					X: mapX(r.X), Y: r.Y, W: r.W, H: r.H, Color: cl, Opacity: alpha,
				})
			}
		}
		if it.line != nil && it.line.Line != nil {
			l := it.line.Line
			cl, alpha := rgbaColor(l.ColorRGBA, l.Color)
			if l.ColorRGBA == nil || l.ColorRGBA.A == 255 {
				alpha = 0.45
			}
			g.Highlights = append(g.Highlights, strokeFromLine(l.Points, lineWidth(l.Points, l.Tool), cl, alpha, l.Tool, mapX))
		}
	}
	if scene.RootText != nil {
		built := buildTextLines(&scene.RootText.Value)
		g.Texts = built.lines
		if built.bottom > maxY {
			maxY = built.bottom
		}
	}
	for _, it := range inks {
		l := it.line.Line
		cl, alpha := rgbaColor(l.ColorRGBA, l.Color)
		g.Inks = append(g.Inks, strokeFromLine(l.Points, lineWidth(l.Points, l.Tool), cl, alpha, l.Tool, mapX))
	}
	finishGraphics(g, maxY, opts.Transparent)
	return g, nil
}

func extractLegacy(data []byte, opts Options) (*Graphics, error) {
	page := rm.New()
	if err := page.UnmarshalBinary(data); err != nil {
		return nil, err
	}
	g := &Graphics{Width: PageWidth, Height: PageHeight}
	maxY := float64(PageHeight)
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
	for _, layer := range page.Layers {
		for _, line := range layer.Lines {
			if len(line.Points) == 0 {
				continue
			}
			if line.BrushType == rm.Eraser || line.BrushType == rm.EraseArea {
				continue
			}
			for _, p := range line.Points {
				w := float64(p.Width)
				if w <= 0 {
					w = 2
				}
				if y := float64(p.Y) + w/2; y > maxY {
					maxY = y
				}
			}
			pts, width := convert(line)
			if line.BrushType == rm.Highlighter || line.BrushType == rm.HighlighterV5 {
				if width < 10 {
					width = 20
				}
				cl := "#ffeb3b"
				if line.BrushColor != rm.Black {
					cl = legacyColor(line.BrushColor)
				}
				g.Highlights = append(g.Highlights, strokeFromLine(pts, width, cl, 0.45, int(line.BrushType), func(x float64) float64 { return x }))
			} else {
				g.Inks = append(g.Inks, strokeFromLine(pts, width, legacyColor(line.BrushColor), 1, int(line.BrushType), func(x float64) float64 { return x }))
			}
		}
	}
	finishGraphics(g, maxY, opts.Transparent)
	return g, nil
}

// Extract returns the renderer-neutral graphics of a .rm page.
func Extract(data []byte, opts Options) (*Graphics, error) {
	if len(data) == 0 {
		return &Graphics{Width: PageWidth, Height: PageHeight}, nil
	}
	version, err := rm6.ParseHeaderVersion(data)
	if err != nil {
		return nil, err
	}
	if version == 6 {
		return extractV6(data, opts)
	}
	return extractLegacy(data, opts)
}

// --- PNG rasterization ------------------------------------------------------

type pathScan struct {
	width, height int
	subpaths      [][]fixed.Point26_6
	current       []fixed.Point26_6
	curClosed     bool
	col           color.NRGBA
	extent        fixed.Rectangle26_6
	hasExtent     bool
}

func newPathScan(w, h int) *pathScan {
	return &pathScan{width: w, height: h}
}

func (s *pathScan) Start(a fixed.Point26_6) {
	if len(s.current) > 0 {
		s.subpaths = append(s.subpaths, s.current)
	}
	s.current = []fixed.Point26_6{a}
	s.track(a)
}

func (s *pathScan) Line(b fixed.Point26_6) {
	if len(s.current) == 0 {
		s.current = []fixed.Point26_6{b}
	} else {
		s.current = append(s.current, b)
	}
	s.track(b)
}

func (s *pathScan) track(p fixed.Point26_6) {
	if !s.hasExtent {
		s.extent = fixed.Rectangle26_6{Min: p, Max: p}
		s.hasExtent = true
		return
	}
	if p.X < s.extent.Min.X {
		s.extent.Min.X = p.X
	}
	if p.Y < s.extent.Min.Y {
		s.extent.Min.Y = p.Y
	}
	if p.X > s.extent.Max.X {
		s.extent.Max.X = p.X
	}
	if p.Y > s.extent.Max.Y {
		s.extent.Max.Y = p.Y
	}
}

func (s *pathScan) GetPathExtent() fixed.Rectangle26_6 {
	if !s.hasExtent {
		return fixed.Rectangle26_6{}
	}
	return s.extent
}

func (s *pathScan) SetBounds(w, h int) { s.width, s.height = w, h }
func (s *pathScan) SetColor(c interface{}) {
	if cc, ok := c.(color.Color); ok {
		r, g, b, a := cc.RGBA()
		s.col = color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
	}
}
func (s *pathScan) SetWinding(bool)         {}
func (s *pathScan) SetClip(image.Rectangle) {}
func (s *pathScan) Clear() {
	s.subpaths = nil
	s.current = nil
	s.hasExtent = false
}

func (s *pathScan) Draw() {
	if len(s.current) > 0 {
		s.subpaths = append(s.subpaths, s.current)
		s.current = nil
	}
	if len(s.subpaths) == 0 {
		return
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, sp := range s.subpaths {
		for _, p := range sp {
			x, y := float64(p.X)/64, float64(p.Y)/64
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	bx := int(math.Floor(minX)) - 1
	by := int(math.Floor(minY)) - 1
	bw := int(math.Ceil(maxX)) + 2 - bx
	bh := int(math.Ceil(maxY)) + 2 - by
	if bw <= 0 || bh <= 0 {
		return
	}
	// Clip the rasterizer to the destination bounds for speed.
	if bx < 0 {
		bw += bx
		bx = 0
	}
	if by < 0 {
		bh += by
		by = 0
	}
	if bx+bw > s.width {
		bw = s.width - bx
	}
	if by+bh > s.height {
		bh = s.height - by
	}
	if bw <= 0 || bh <= 0 {
		return
	}
	var r vector.Rasterizer
	r.Reset(bw, bh)
	for _, sp := range s.subpaths {
		if len(sp) == 0 {
			continue
		}
		r.MoveTo(float32(float64(sp[0].X)/64-float64(bx)), float32(float64(sp[0].Y)/64-float64(by)))
		for _, p := range sp[1:] {
			r.LineTo(float32(float64(p.X)/64-float64(bx)), float32(float64(p.Y)/64-float64(by)))
		}
		r.ClosePath()
	}
	// The scanner has no destination image; the caller displays via drawPath.
	// This method is unused directly and kept so Scanner is satisfied.
}

func drawStroke(img *image.RGBA, st Stroke, scale float64) {
	if len(st.Points) == 0 {
		return
	}
	r, g, b := parseHexRGB(st.Color)
	alpha := st.Opacity
	if alpha <= 0 {
		alpha = 1
	}
	if alpha > 1 {
		alpha = 1
	}
	col := color.NRGBA{R: r, G: g, B: b, A: uint8(math.Round(alpha * 255))}
	w := st.Width * scale
	if w < 1 {
		w = 1
	}
	if len(st.Points) == 1 {
		drawDisc(img, st.Points[0].X*scale, st.Points[0].Y*scale, w/2, col)
		return
	}
	sc := &pathScan{width: img.Bounds().Dx(), height: img.Bounds().Dy(), col: col}
	stroker := rasterx.NewStroker(img.Bounds().Dx(), img.Bounds().Dy(), sc)
	stroker.SetStroke(fixed.Int26_6(math.Round(w*64)), fixed.Int26_6(4*64), rasterx.RoundCap, rasterx.RoundCap, rasterx.RoundGap, rasterx.Round)
	pt := func(p StrokePoint) fixed.Point26_6 {
		return fixed.Point26_6{X: fixed.Int26_6(math.Round(p.X * scale * 64)), Y: fixed.Int26_6(math.Round(p.Y * scale * 64))}
	}
	pts := st.Points
	stroker.Start(pt(pts[0]))
	if len(pts) == 2 {
		stroker.Line(pt(pts[1]))
	} else {
		for i := 0; i < len(pts)-1; i++ {
			p0 := pts[i]
			if i > 0 {
				p0 = pts[i-1]
			}
			p1 := pts[i]
			p2 := pts[i+1]
			p3 := pts[i+1]
			if i+2 < len(pts) {
				p3 = pts[i+2]
			}
			c1 := StrokePoint{X: p1.X + (p2.X-p0.X)/6, Y: p1.Y + (p2.Y-p0.Y)/6}
			c2 := StrokePoint{X: p2.X - (p3.X-p1.X)/6, Y: p2.Y - (p3.Y-p1.Y)/6}
			stroker.CubeBezier(pt(c1), pt(c2), pt(p2))
		}
	}
	stroker.Stop(false)
	stroker.Draw()
	fillSubpaths(img, sc.subpaths, col)
}

func fillSubpaths(img *image.RGBA, subpaths [][]fixed.Point26_6, col color.NRGBA) {
	if len(subpaths) == 0 {
		return
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, sp := range subpaths {
		for _, p := range sp {
			x, y := float64(p.X)/64, float64(p.Y)/64
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	bx := int(math.Floor(minX)) - 1
	by := int(math.Floor(minY)) - 1
	bw := int(math.Ceil(maxX)) + 2 - bx
	bh := int(math.Ceil(maxY)) + 2 - by
	bounds := img.Bounds()
	if bx < bounds.Min.X {
		bw -= bounds.Min.X - bx
		bx = bounds.Min.X
	}
	if by < bounds.Min.Y {
		bh -= bounds.Min.Y - by
		by = bounds.Min.Y
	}
	if bx+bw > bounds.Max.X {
		bw = bounds.Max.X - bx
	}
	if by+bh > bounds.Max.Y {
		bh = bounds.Max.Y - by
	}
	if bw <= 0 || bh <= 0 {
		return
	}
	rect := image.Rect(bx, by, bx+bw, by+bh)
	var r vector.Rasterizer
	r.Reset(bw, bh)
	for _, sp := range subpaths {
		if len(sp) == 0 {
			continue
		}
		r.MoveTo(float32(float64(sp[0].X)/64-float64(bx)), float32(float64(sp[0].Y)/64-float64(by)))
		for _, p := range sp[1:] {
			r.LineTo(float32(float64(p.X)/64-float64(bx)), float32(float64(p.Y)/64-float64(by)))
		}
		r.ClosePath()
	}
	r.Draw(img, rect, image.NewUniform(col), image.Point{})
}

func drawDisc(img *image.RGBA, cx, cy, radius float64, col color.NRGBA) {
	const steps = 24
	var r vector.Rasterizer
	bx := int(math.Floor(cx - radius - 1))
	by := int(math.Floor(cy - radius - 1))
	bw := int(math.Ceil(cx+radius+1)) - bx
	bh := int(math.Ceil(cy+radius+1)) - by
	bounds := img.Bounds()
	if bx < bounds.Min.X {
		bw -= bounds.Min.X - bx
		bx = bounds.Min.X
	}
	if by < bounds.Min.Y {
		bh -= bounds.Min.Y - by
		by = bounds.Min.Y
	}
	if bx+bw > bounds.Max.X {
		bw = bounds.Max.X - bx
	}
	if by+bh > bounds.Max.Y {
		bh = bounds.Max.Y - by
	}
	if bw <= 0 || bh <= 0 {
		return
	}
	rect := image.Rect(bx, by, bx+bw, by+bh)
	r.Reset(bw, bh)
	for i := 0; i <= steps; i++ {
		a := float64(i) * 2 * math.Pi / steps
		x := float32(cx + radius*math.Cos(a) - float64(bx))
		y := float32(cy + radius*math.Sin(a) - float64(by))
		if i == 0 {
			r.MoveTo(x, y)
		} else {
			r.LineTo(x, y)
		}
	}
	r.ClosePath()
	r.Draw(img, rect, image.NewUniform(col), image.Point{})
}

func fillRect(img *image.RGBA, rc Rect, scale float64) {
	r, g, b := parseHexRGB(rc.Color)
	alpha := rc.Opacity
	if alpha <= 0 {
		alpha = 1
	}
	if alpha > 1 {
		alpha = 1
	}
	var col color.NRGBA = color.NRGBA{R: r, G: g, B: b, A: uint8(math.Round(alpha * 255))}
	x0 := rc.X * scale
	y0 := rc.Y * scale
	w := rc.W * scale
	h := rc.H * scale
	if w <= 0 || h <= 0 {
		return
	}
	// Fill via draw.Over with alpha.
	rect := image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x0+w)), int(math.Ceil(y0+h))).Intersect(img.Bounds())
	if rect.Empty() {
		return
	}
	draw.Draw(img, rect, &image.Uniform{col}, image.Point{}, draw.Over)
}

type rasterFonts struct {
	once  sync.Once
	sans  *opentype.Font
	serif *opentype.Font
}

var glyphFonts rasterFonts

func (f *rasterFonts) load() {
	f.once.Do(func() {
		if b, err := FontFile("inter.ttf"); err == nil {
			f.sans, _ = opentype.Parse(b)
		}
		if b, err := FontFile("playfair-display.ttf"); err == nil {
			f.serif, _ = opentype.Parse(b)
		}
	})
}

func faceFor(serif bool, size float64) font.Face {
	glyphFonts.load()
	ft := glyphFonts.sans
	if serif {
		ft = glyphFonts.serif
	}
	if ft == nil {
		return nil
	}
	face, err := opentype.NewFace(ft, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil
	}
	return face
}

func drawTexts(img *image.RGBA, texts []TextLine, scale float64) {
	black := image.NewUniform(color.Black)
	for _, line := range texts {
		size := line.FontSize * scale
		face := faceFor(line.Serif, size)
		if line.Marker != "" && glyphFonts.sans != nil {
			mface := faceFor(false, bodyFontSize*scale)
			if mface != nil {
				d := font.Drawer{Dst: img, Src: black, Face: mface, Dot: fixed.Point26_6{X: fixed.Int26_6(line.MarkerX * scale * 64), Y: fixed.Int26_6(line.Baseline * scale * 64)}}
				d.DrawString(line.Marker)
				mface.Close()
			}
		}
		if line.Checkbox != nil {
			cb := line.Checkbox
			x0, y0 := cb.X*scale, cb.Y*scale
			drawBox(img, x0, y0, cb.W*scale, cb.H*scale, 2*scale)
			if cb.Checked {
				drawStroke(img, Stroke{Points: []StrokePoint{{X: cb.X + 4, Y: cb.Y + 10}, {X: cb.X + 8, Y: cb.Y + 14}, {X: cb.X + 16, Y: cb.Y + 5}}, Width: 2.4, Color: "#000000", Opacity: 1}, scale)
			}
		}
		if face == nil {
			continue
		}
		x := line.X * scale
		for _, span := range line.Spans {
			d := font.Drawer{Dst: img, Src: black, Face: face, Dot: fixed.Point26_6{X: fixed.Int26_6(x * 64), Y: fixed.Int26_6(line.Baseline * scale * 64)}}
			if line.Serif {
				// Small negative tracking for headings, matching the SVG.
				for _, r := range span.Text {
					d.DrawString(string(r))
					adv := d.MeasureString(string(r))
					x += (float64(adv)/64 + headingTrack*scale)
				}
			} else {
				d.DrawString(span.Text)
				x += float64(d.MeasureString(span.Text)) / 64
			}
		}
		face.Close()
	}
}

func drawBox(img *image.RGBA, x, y, w, h, strokeWidth float64) {
	drawStroke(img, Stroke{Points: []StrokePoint{{X: x, Y: y}, {X: x + w, Y: y}}, Width: strokeWidth, Color: "#000000", Opacity: 1}, 1)
	drawStroke(img, Stroke{Points: []StrokePoint{{X: x + w, Y: y}, {X: x + w, Y: y + h}}, Width: strokeWidth, Color: "#000000", Opacity: 1}, 1)
	drawStroke(img, Stroke{Points: []StrokePoint{{X: x + w, Y: y + h}, {X: x, Y: y + h}}, Width: strokeWidth, Color: "#000000", Opacity: 1}, 1)
	drawStroke(img, Stroke{Points: []StrokePoint{{X: x, Y: y + h}, {X: x, Y: y}}, Width: strokeWidth, Color: "#000000", Opacity: 1}, 1)
}

// RenderPNG rasterizes a .rm page (v3, v5 or v6) into a PNG image. If
// opts.Scale is zero, the natural 1404x1872 device resolution is used.
func RenderPNG(data []byte, opts Options) ([]byte, error) {
	g, err := Extract(data, opts)
	if err != nil {
		return nil, err
	}
	scale := opts.Scale
	if scale <= 0 {
		scale = 1
	}
	w := int(math.Round(float64(g.Width) * scale))
	h := int(math.Round(float64(g.Height) * scale))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if !opts.Transparent {
		draw.Draw(img, img.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)
	}
	for _, rc := range g.HighlightRects {
		fillRect(img, rc, scale)
	}
	for _, st := range g.Highlights {
		drawStroke(img, st, scale)
	}
	drawTexts(img, g.Texts, scale)
	for _, st := range g.Inks {
		drawStroke(img, st, scale)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
