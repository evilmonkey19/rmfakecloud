package docexport

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	extractor "github.com/unidoc/unipdf/v3/extractor"
	pdf "github.com/unidoc/unipdf/v3/model"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	p := filepath.Join(os.Getenv("HOME"), "codes", "rmfakecloud-ref", "fixtures", "rmscene", name)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Skipf("fixture unavailable: %v", err)
	}
	return b
}

func TestRenderPDFV6TypedTextAndRange(t *testing.T) {
	data := fixture(t, "Normal_AB.rm")
	doc := &Document{
		Name:     "Typed notebook",
		FileType: "notebook",
		Pages: []Page{
			{ID: "p1", Index: 0, RM: nil},
			{ID: "p2", Index: 1, RM: data},
			{ID: "p3", Index: 2, RM: data},
		},
	}
	var buf bytes.Buffer
	err := doc.RenderPDF(context.Background(), Range{From: 1, To: 2}, &buf, func(done, total int) {
		if total != 2 || done < 1 || done > 2 {
			t.Errorf("bad progress %d/%d", done, total)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) {
		t.Fatal("missing PDF header")
	}
	r, err := pdf.NewPdfReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.GetNumPages()
	if err != nil || n != 2 {
		t.Fatalf("page count %d err %v", n, err)
	}
	p1, _ := r.GetPage(1)
	ex, err := extractor.New(p1)
	if err != nil {
		t.Fatal(err)
	}
	text, err := ex.ExtractText()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "AB") {
		t.Fatalf("typed text not selectable: %q", text)
	}
	// Ensure the two copied pages did not duplicate the embedded font stream
	// wildly (a page with no text must not bloat the file).
	if buf.Len() > 2_500_000 {
		t.Fatalf("unexpectedly large PDF: %d bytes", buf.Len())
	}
}

func TestRenderPDFPreservesOriginalPDF(t *testing.T) {
	// Build a small original PDF with selectable text.
	var src bytes.Buffer
	if err := buildTinyPDF(&src); err != nil {
		t.Fatal(err)
	}
	data := fixture(t, "Normal_AB.rm")
	doc := &Document{
		Name:     "Annotated PDF",
		FileType: "pdf",
		PDF:      src.Bytes(),
		Pages: []Page{
			{ID: "p1", Index: 0, RM: data},
		},
	}
	var out bytes.Buffer
	if err := doc.RenderPDF(context.Background(), Range{From: 0, To: 0}, &out, nil); err != nil {
		t.Fatal(err)
	}
	r, err := pdf.NewPdfReader(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	page, _ := r.GetPage(1)
	mbox, _ := page.GetMediaBox()
	if mbox.Urx-mbox.Llx != 300 || mbox.Ury-mbox.Lly != 400 {
		t.Fatalf("size changed: %+v", mbox)
	}
	ex, _ := extractor.New(page)
	text, _ := ex.ExtractText()
	if !strings.Contains(text, "Original PDF text") || !strings.Contains(text, "AB") {
		t.Fatalf("text missing: %q", text)
	}
}

func TestRenderPNGPage(t *testing.T) {
	data := fixture(t, "Normal_AB.rm")
	b, err := RenderPNG(Page{RM: data}, false, 0.25)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 351 || cfg.Height < 468 {
		t.Fatalf("size %dx%d", cfg.Width, cfg.Height)
	}
	svg, err := RenderSVG(Page{RM: data}, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svg), "data:font/ttf;base64,") {
		t.Fatal("exported SVG should embed fonts")
	}
}

func buildTinyPDF(w *bytes.Buffer) error {
	// Minimal hand-written one page PDF with Helvetica text.
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	stream := "BT /F1 18 Tf 1 0 0 1 30 340 Tm (Original PDF text) Tj ET"
	objects = append(objects, "<< /Length "+itoa(len(stream))+" >>\nstream\n"+stream+"\nendstream")
	w.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, obj := range objects {
		offsets[i] = w.Len()
		w.WriteString(itoa(i+1) + " 0 obj\n" + obj + "\nendobj\n")
	}
	xref := w.Len()
	w.WriteString("xref\n0 " + itoa(len(objects)+1) + "\n0000000000 65535 f \n")
	for _, off := range offsets {
		pad := itoa(off)
		for len(pad) < 10 {
			pad = "0" + pad
		}
		w.WriteString(pad + " 00000 n \n")
	}
	w.WriteString("trailer\n<< /Size " + itoa(len(objects)+1) + " /Root 1 0 R >>\nstartxref\n" + itoa(xref) + "\n%%EOF\n")
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
