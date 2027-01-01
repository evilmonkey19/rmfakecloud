package docexport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/rmrender"
	_ "github.com/ddvk/rmfakecloud/internal/storage/exporter"
	"github.com/sirupsen/logrus"
	"github.com/unidoc/unipdf/v3/contentstream"
	"github.com/unidoc/unipdf/v3/core"
	"github.com/unidoc/unipdf/v3/creator"
	pdf "github.com/unidoc/unipdf/v3/model"
)

const (
	notebookWidth  = 445.0
	notebookHeight = 594.0
	deviceWidth    = 1404.0
	deviceHeight   = 1872.0
)

type pdfBuilder struct {
	creator   *creator.Creator
	reader    *pdf.PdfReader
	hasPDF    bool
	sans      *pdf.PdfFont
	serif     *pdf.PdfFont
	sansObj   *core.PdfObjectStream
	serifObj  *core.PdfObjectStream
	gsCounter int
}

func hexRGB(s string) (float64, float64, float64) {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return 0, 0, 0
	}
	var r, g, b uint8
	if _, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b); err != nil {
		return 0, 0, 0
	}
	return float64(r) / 255, float64(g) / 255, float64(b) / 255
}

func loadPDFFont(name string) (*pdf.PdfFont, *core.PdfObjectStream, error) {
	data, err := rmrender.FontFile(name)
	if err != nil {
		return nil, nil, err
	}
	f, err := pdf.NewPdfFontFromTTF(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}
	obj, _ := f.ToPdfObject().(*core.PdfObjectStream)
	if obj == nil {
		// Keep the font usable even if the PDF representation is direct.
		return f, nil, nil
	}
	return f, obj, nil
}

func (b *pdfBuilder) ensureFonts(page *pdf.PdfPage) {
	if b.sans != nil {
		if b.sansObj != nil {
			page.AddFont("RMFont", b.sansObj)
		} else {
			page.AddFont("RMFont", b.sans.ToPdfObject())
		}
	}
	if b.serif != nil {
		if b.serifObj != nil {
			page.AddFont("RMSeif", b.serifObj)
		} else {
			page.AddFont("RMSeif", b.serif.ToPdfObject())
		}
	}
}

func (b *pdfBuilder) addOpacity(page *pdf.PdfPage, alpha float64) string {
	if alpha >= 0.999 {
		return ""
	}
	b.gsCounter++
	name := fmt.Sprintf("GS%d", b.gsCounter)
	dict := core.MakeDict()
	dict.Set("Type", core.MakeName("ExtGState"))
	dict.Set("ca", core.MakeFloat(alpha))
	dict.Set("CA", core.MakeFloat(alpha))
	_ = page.AddExtGState(core.PdfObjectName(name), dict)
	return name
}

func mapPoint(x, y, pageH, scale float64) (float64, float64) {
	return x * scale, pageH - y*scale
}

func addPath(cc *contentstream.ContentCreator, pts []rmrender.StrokePoint, pageH, scale float64) {
	if len(pts) == 0 {
		return
	}
	x0, y0 := mapPoint(pts[0].X, pts[0].Y, pageH, scale)
	cc.Add_m(x0, y0)
	if len(pts) == 1 {
		return
	}
	if len(pts) == 2 {
		x1, y1 := mapPoint(pts[1].X, pts[1].Y, pageH, scale)
		cc.Add_l(x1, y1)
		return
	}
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
		c1, c2 := rmrender.CurveControls(p0, p1, p2, p3)
		x1, y1 := mapPoint(c1.X, c1.Y, pageH, scale)
		x2, y2 := mapPoint(c2.X, c2.Y, pageH, scale)
		x3, y3 := mapPoint(p2.X, p2.Y, pageH, scale)
		cc.Add_c(x1, y1, x2, y2, x3, y3)
	}
}

func addStroke(cc *contentstream.ContentCreator, page *pdf.PdfPage, b *pdfBuilder, st rmrender.Stroke, pageH, scale float64) {
	if len(st.Points) == 0 {
		return
	}
	r, g, bl := hexRGB(st.Color)
	cc.Add_rg(r, g, bl)
	cc.Add_RG(r, g, bl)
	width := st.Width * scale
	if width < 0.2 {
		width = 0.2
	}
	cc.Add_w(width)
	cc.Add_J("1")
	cc.Add_j("1")
	if gs := b.addOpacity(page, st.Opacity); gs != "" {
		cc.Add_gs(core.PdfObjectName(gs))
	}
	if len(st.Points) == 1 {
		cx, cy := mapPoint(st.Points[0].X, st.Points[0].Y, pageH, scale)
		rad := width / 2
		if rad < 0.5 {
			rad = 0.5
		}
		k := 0.5522847498 * rad
		cc.Add_m(cx+rad, cy)
		cc.Add_c(cx+rad, cy+k, cx+k, cy+rad, cx, cy+rad)
		cc.Add_c(cx-k, cy+rad, cx-rad, cy+k, cx-rad, cy)
		cc.Add_c(cx-rad, cy-k, cx-k, cy-rad, cx, cy-rad)
		cc.Add_c(cx+k, cy-rad, cx+rad, cy-k, cx+rad, cy)
		cc.Add_f()
		return
	}
	addPath(cc, st.Points, pageH, scale)
	cc.Add_S()
}

func measureApprox(font *pdf.PdfFont, text string, size float64) float64 {
	if font == nil {
		return float64(len([]rune(text))) * size * 0.55
	}
	total := 0.0
	for _, r := range text {
		if m, ok := font.GetRuneMetrics(r); ok {
			total += m.Wx * size / 1000.0
		} else {
			total += size * 0.55
		}
	}
	return total
}

func addText(cc *contentstream.ContentCreator, font *pdf.PdfFont, fontName string, text string, x, baseline, size float64) {
	if text == "" || font == nil {
		return
	}
	data, _ := font.StringToCharcodeBytes(text)
	if len(data) == 0 {
		data = []byte(text)
	}
	cc.Add_BT()
	cc.Add_Tf(core.PdfObjectName(fontName), size)
	cc.Add_Tm(1, 0, 0, 1, x, baseline)
	cc.Add_Tj(*core.MakeStringFromBytes(data))
	cc.Add_ET()
}

func pageScale(pageW, pageH float64) float64 {
	if pageH/pageW < 1.33 {
		return pageW / deviceWidth
	}
	return pageH / deviceHeight
}

func (b *pdfBuilder) appendPageOps(page *pdf.PdfPage, g *rmrender.Graphics, pageW, pageH, scale, originX, originY float64, original string) error {
	if len(g.HighlightRects) > 0 || len(g.Highlights) > 0 || len(g.Texts) > 0 || len(g.Inks) > 0 {
		b.ensureFonts(page)
	}
	cc := contentstream.NewContentCreator()
	cc.Add_q()
	if originX != 0 || originY != 0 {
		cc.Add_cm(1, 0, 0, 1, -originX*scale, originY*scale)
	}
	for _, rc := range g.HighlightRects {
		r, gr, bl := hexRGB(rc.Color)
		cc.Add_rg(r, gr, bl)
		if gs := b.addOpacity(page, rc.Opacity); gs != "" {
			cc.Add_gs(core.PdfObjectName(gs))
		}
		x := rc.X * scale
		y := pageH - (rc.Y+rc.H)*scale
		cc.Add_re(x, y, rc.W*scale, rc.H*scale)
		cc.Add_f()
	}
	for _, st := range g.Highlights {
		addStroke(cc, page, b, st, pageH, scale)
	}
	for _, line := range g.Texts {
		if line.Marker != "" {
			addText(cc, b.sans, "RMFont", line.Marker, line.MarkerX*scale, pageH-line.Baseline*scale, rmrender.BodyFontSize*scale)
		}
		if line.Checkbox != nil {
			cb := line.Checkbox
			cc.Add_rg(0, 0, 0)
			cc.Add_RG(0, 0, 0)
			cc.Add_w(2 * scale)
			x := cb.X * scale
			y := pageH - (cb.Y+cb.H)*scale
			cc.Add_re(x, y, cb.W*scale, cb.H*scale)
			cc.Add_S()
			if cb.Checked {
				pts := []rmrender.StrokePoint{{X: cb.X + 4, Y: cb.Y + 10}, {X: cb.X + 8, Y: cb.Y + 14}, {X: cb.X + 16, Y: cb.Y + 5}}
				addPath(cc, pts, pageH, scale)
				cc.Add_w(2.4 * scale)
				cc.Add_S()
			}
		}
		var text strings.Builder
		for _, sp := range line.Spans {
			text.WriteString(sp.Text)
		}
		font := b.sans
		fontName := "RMFont"
		if line.Serif {
			font = b.serif
			fontName = "RMSeif"
		}
		addText(cc, font, fontName, text.String(), line.X*scale, pageH-line.Baseline*scale, line.FontSize*scale)
	}
	for _, st := range g.Inks {
		addStroke(cc, page, b, st, pageH, scale)
	}
	cc.Add_Q()
	ops := cc.Operations().String()
	if original != "" {
		_ = page.SetContentStreams([]string{"q", original, "Q", ops}, core.NewFlateEncoder())
	} else {
		_ = page.SetContentStreams([]string{ops}, core.NewFlateEncoder())
	}
	return nil
}

func (d *Document) renderPDF(ctx context.Context, rng Range, out io.Writer, progress ProgressFunc) error {
	if len(d.Pages) == 0 {
		return errors.New("this document has no pages")
	}
	if rng.From < 0 || rng.To >= len(d.Pages) || rng.From > rng.To {
		return errors.New("invalid page range")
	}
	b := &pdfBuilder{creator: creator.New()}
	if len(d.PDF) > 0 {
		reader, err := pdf.NewPdfReader(bytes.NewReader(d.PDF))
		if err != nil {
			return fmt.Errorf("could not read the original PDF: %w", err)
		}
		encrypted, err := reader.IsEncrypted()
		if err != nil {
			return fmt.Errorf("could not read the original PDF: %w", err)
		}
		if encrypted {
			valid, err := reader.Decrypt([]byte(""))
			if err != nil || !valid {
				return errors.New("could not open the protected PDF")
			}
		}
		b.reader = reader
		b.hasPDF = true
	}
	var sansErr, serifErr error
	b.sans, b.sansObj, sansErr = loadPDFFont("inter.ttf")
	b.serif, b.serifObj, serifErr = loadPDFFont("playfair-display.ttf")
	if sansErr != nil || serifErr != nil {
		return errors.New("could not load export fonts")
	}
	total := rng.To - rng.From + 1
	allPages := rng.From == 0 && rng.To == len(d.Pages)-1
	if b.hasPDF && allPages {
		if tree := b.reader.GetOutlineTree(); tree != nil {
			b.creator.SetOutlineTree(tree)
		}
	}
	for i := rng.From; i <= rng.To; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		page := d.Pages[i]
		raw, err := page.Data()
		if err != nil {
			return fmt.Errorf("could not read page %d: %w", page.Index+1, err)
		}
		g, err := rmrender.Extract(raw, rmrender.Options{})
		if err != nil {
			return fmt.Errorf("could not render page %d: %w", page.Index+1, err)
		}
		if b.hasPDF {
			pdfNum := page.PDFPageNumber()
			srcPage, err := b.reader.GetPage(pdfNum)
			if err != nil {
				return fmt.Errorf("page %d is not in the original PDF", page.Index+1)
			}
			mbox, err := srcPage.GetMediaBox()
			if err != nil {
				return fmt.Errorf("could not read PDF page size: %w", err)
			}
			pageW := mbox.Urx - mbox.Llx
			pageH := mbox.Ury - mbox.Lly
			if pageW <= 0 || pageH <= 0 {
				return errors.New("the original PDF has an invalid page size")
			}
			original, err := srcPage.GetAllContentStreams()
			if err != nil {
				return fmt.Errorf("could not read PDF page: %w", err)
			}
			if err := b.appendPageOps(srcPage, g, pageW, pageH, pageScale(pageW, pageH), 0, 0, original); err != nil {
				return err
			}
			if err := b.creator.AddPage(srcPage); err != nil {
				return fmt.Errorf("could not copy PDF page: %w", err)
			}
		} else {
			// Blank notebook/epub page at the device aspect ratio.
			scale := notebookHeight / deviceHeight
			pageW, pageH := notebookWidth, notebookHeight
			originX, originY := 0.0, 0.0
			if d.FileType != "epub" && d.FileType != "pdf" && (g.X != 0 || g.Y != 0 || g.Width != rmrender.PageWidth || g.Height != rmrender.PageHeight) {
				pageW = float64(g.Width) * scale
				pageH = float64(g.Height) * scale
				originX, originY = float64(g.X), float64(g.Y)
			}
			b.creator.SetPageSize(creator.PageSize{pageW, pageH})
			newPage := b.creator.NewPage()
			mbox, _ := newPage.GetMediaBox()
			pageW = mbox.Urx - mbox.Llx
			pageH = mbox.Ury - mbox.Lly
			if err := b.appendPageOps(newPage, g, pageW, pageH, scale, originX, originY, ""); err != nil {
				return err
			}
		}
		if progress != nil {
			progress(i-rng.From+1, total)
		}
	}
	if err := b.creator.Write(out); err != nil {
		logrus.Error("pdf export write: ", err)
		return fmt.Errorf("could not create PDF: %w", err)
	}
	return nil
}
