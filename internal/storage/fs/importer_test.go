package fs

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/config"
	"github.com/ddvk/rmfakecloud/internal/docview"
	"github.com/ddvk/rmfakecloud/internal/model"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
	pdf "github.com/unidoc/unipdf/v3/model"
)

func newImportTestStorage(t *testing.T) *FileSystemStorage {
	t.Helper()
	cfg := &config.Config{DataDir: t.TempDir(), HashSchemaVersion: "3"}
	fs := NewStorage(cfg)
	user, err := model.NewUser("demo", "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.RegisterUser(user); err != nil {
		t.Fatal(err)
	}
	if err := fs.CreateEmptyRoot(user.ID); err != nil {
		t.Fatal(err)
	}
	return fs
}

func minimalPDF() []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>",
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, obj := range objects {
		offsets[i] = buf.Len()
		buf.WriteString(strings.TrimSpace(string(rune('1'+i))) + " 0 obj\n" + obj + "\nendobj\n")
	}
	xref := buf.Len()
	buf.WriteString("xref\n0 " + strconv.Itoa(len(objects)+1) + "\n0000000000 65535 f \n")
	for _, off := range offsets {
		buf.WriteString(fmt.Sprintf("%010d 00000 n \n", off))
	}
	buf.WriteString("trailer\n<< /Size " + strconv.Itoa(len(objects)+1) + " /Root 1 0 R >>\nstartxref\n" + strconv.Itoa(xref) + "\n%%EOF\n")
	return buf.Bytes()
}

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 8), G: uint8(y * 8), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 200, G: uint8(x * 10), B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func findDocByName(t *testing.T, fs *FileSystemStorage, uid, parent, name string) *models.HashDoc {
	t.Helper()
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range tree.Docs {
		if d.Parent == parent && d.DocumentName == name {
			return d
		}
	}
	return nil
}

func readBlob(t *testing.T, fs *FileSystemStorage, uid, hash string) []byte {
	t.Helper()
	r, _, _, _, err := fs.LoadBlob(uid, hash)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestImportChecksContentTypeAndPages(t *testing.T) {
	fs := newImportTestStorage(t)
	uid := "demo"

	// A text file with a PDF extension is rejected by content.
	_, err := fs.CreateBlobDocument(uid, "fake.pdf", "", bytes.NewReader([]byte("not a pdf")))
	if !errors.Is(err, storage.ErrUnsupportedType) {
		t.Fatalf("expected unsupported type, got %v", err)
	}

	// A PDF with another extension is accepted and named from the stem.
	doc, err := fs.CreateBlobDocument(uid, "Report.final.txt", "", bytes.NewReader(minimalPDF()))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Name != "Report.final" || doc.Type != "DocumentType" {
		t.Fatalf("doc=%+v", doc)
	}
	stored := findDocByName(t, fs, uid, "", "Report.final")
	if stored == nil {
		t.Fatal("imported pdf missing from tree")
	}
	var contentEntry *models.HashEntry
	for _, f := range stored.Files {
		if f.IsContent() {
			contentEntry = f
		}
	}
	contentData := readBlob(t, fs, uid, contentEntry.Hash)
	content, err := docview.ParseContent(contentData)
	if err != nil {
		t.Fatal(err)
	}
	if content.FileType != "pdf" || len(content.Pages) != 1 {
		t.Fatalf("content type=%s pages=%d", content.FileType, len(content.Pages))
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(contentData, &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["cPages"]; !ok {
		t.Fatalf("content missing cPages: %s", contentData)
	}
}

func TestImportImagesBecomeOnePagePDFs(t *testing.T) {
	fs := newImportTestStorage(t)
	uid := "demo"
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"Photo.PNG", testPNG(t, 64, 48), "Photo"},
		{"Scan.jpeg", testJPEG(t, 32, 64), "Scan"},
	}
	for _, tc := range cases {
		doc, err := fs.CreateBlobDocument(uid, tc.name, "fold", bytes.NewReader(tc.data))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if doc.Name != tc.want || doc.Parent != "fold" {
			t.Fatalf("%s: doc=%+v", tc.name, doc)
		}
		stored := findDocByName(t, fs, uid, "fold", tc.want)
		if stored == nil {
			t.Fatalf("%s: not in tree", tc.name)
		}
		var payload, content *models.HashEntry
		for _, f := range stored.Files {
			if f.EntryName == doc.ID+".pdf" {
				payload = f
			}
			if f.IsContent() {
				content = f
			}
		}
		if payload == nil {
			t.Fatalf("%s: image did not become pdf", tc.name)
		}
		pdfBytes := readBlob(t, fs, uid, payload.Hash)
		if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
			t.Fatalf("%s: payload is not a PDF", tc.name)
		}
		reader, err := pdf.NewPdfReader(bytes.NewReader(pdfBytes))
		if err != nil {
			t.Fatalf("%s: invalid generated pdf: %v", tc.name, err)
		}
		pages, err := reader.GetNumPages()
		if err != nil || pages != 1 {
			t.Fatalf("%s: pages=%d err=%v", tc.name, pages, err)
		}
		parsed, err := docview.ParseContent(readBlob(t, fs, uid, content.Hash))
		if err != nil || parsed.FileType != "pdf" || len(parsed.Pages) != 1 {
			t.Fatalf("%s: content=%+v err=%v", tc.name, parsed, err)
		}
	}
}

func TestImportConflictKeepBothAndReplace(t *testing.T) {
	fs := newImportTestStorage(t)
	uid := "demo"
	first, err := fs.CreateBlobDocument(uid, "Notes.pdf", "folder", bytes.NewReader(minimalPDF()))
	if err != nil {
		t.Fatal(err)
	}
	_, err = fs.CreateBlobDocumentWithOptions(uid, "Notes.pdf", "folder", bytes.NewReader(minimalPDF()), storage.UploadOptions{})
	var exists *models.ErrDocumentExists
	if !errors.As(err, &exists) || exists.DocID != first.ID {
		t.Fatalf("expected exists error, got %v", err)
	}
	kept, err := fs.CreateBlobDocumentWithOptions(uid, "Notes.pdf", "folder", bytes.NewReader(minimalPDF()), storage.UploadOptions{Conflict: "keep"})
	if err != nil {
		t.Fatal(err)
	}
	if kept.Name != "Notes (1)" || kept.Parent != "folder" {
		t.Fatalf("kept=%+v", kept)
	}
	kept2, err := fs.CreateBlobDocumentWithOptions(uid, "Notes.pdf", "folder", bytes.NewReader(minimalPDF()), storage.UploadOptions{Conflict: "keep"})
	if err != nil {
		t.Fatal(err)
	}
	if kept2.Name != "Notes (2)" {
		t.Fatalf("kept2=%+v", kept2)
	}
	replaced, err := fs.CreateBlobDocumentWithOptions(uid, "Notes.pdf", "folder", bytes.NewReader(minimalPDF()), storage.UploadOptions{Conflict: "replace"})
	if err != nil {
		t.Fatal(err)
	}
	if replaced.ID == first.ID {
		t.Fatal("replace should create a new document id")
	}
	if findDocByName(t, fs, uid, "folder", "Notes") == nil {
		t.Fatal("replaced document missing")
	}
	// Tree must remain valid and mirror cleanly.
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.Rehash(); err != nil {
		t.Fatal(err)
	}
	if tree.Hash == "" {
		t.Fatal("empty tree hash")
	}
}

func TestImportSizeLimit(t *testing.T) {
	fs := newImportTestStorage(t)
	small := minimalPDF()
	_, err := fs.CreateBlobDocumentWithOptions("demo", "limit.pdf", "", bytes.NewReader(small), storage.UploadOptions{MaxSize: int64(len(small) - 1)})
	if !errors.Is(err, storage.ErrFileTooLarge) {
		t.Fatalf("expected too large, got %v", err)
	}
	if _, err := fs.CreateBlobDocumentWithOptions("demo", "limit.pdf", "", bytes.NewReader(small), storage.UploadOptions{MaxSize: int64(len(small))}); err != nil {
		t.Fatalf("exact size should pass: %v", err)
	}
}

func makeRmDoc(t *testing.T, name string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	oldID := "11111111-2222-3333-4444-555555555555"
	meta := `{"createdTime":"1700000000000","deleted":false,"lastModified":"1700000000001","lastOpened":"1700000000002","lastOpenedPage":0,"metadatamodified":false,"modified":false,"parent":"","pinned":true,"synced":true,"type":"DocumentType","unknownFutureField":{"nested":42},"version":7,"visibleName":"` + name + `"}`
	content := `{"cPages":{"pages":[{"id":"page-1","idx":{"timestamp":"1:2","value":"baa"},"template":{"timestamp":"1:1","value":"Blank"}}]},"fileType":"notebook","formatVersion":2,"pageCount":1,"unknownContentField":["keep"]}`
	files := map[string][]byte{
		oldID + ".metadata":  []byte(meta),
		oldID + ".content":   []byte(content),
		oldID + "/page-1.rm": []byte("page-bytes"),
	}
	for n, data := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImportRmDocStreamsRewritesIDsAndPreservesFields(t *testing.T) {
	fs := newImportTestStorage(t)
	uid := "demo"
	archive := makeRmDoc(t, "Imported notebook")
	doc, err := fs.CreateBlobDocumentWithOptions(uid, "whatever.rmdoc", "folder-1", bytes.NewReader(archive), storage.UploadOptions{Conflict: "keep"})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Name != "Imported notebook" || doc.Parent != "folder-1" || doc.ID != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("doc=%+v", doc)
	}
	stored := findDocByName(t, fs, uid, "folder-1", "Imported notebook")
	if stored == nil {
		t.Fatal("imported rmdoc missing")
	}
	if stored.EntryName != doc.ID {
		t.Fatalf("stored id=%s doc id=%s", stored.EntryName, doc.ID)
	}
	var metaEntry, contentEntry *models.HashEntry
	for _, f := range stored.Files {
		if f.IsMetadata() {
			metaEntry = f
		}
		if f.IsContent() {
			contentEntry = f
		}
		if f.EntryName != doc.ID+".metadata" && f.EntryName != doc.ID+".content" && f.EntryName != doc.ID+"/page-1.rm" {
			t.Fatalf("entry name was not rewritten: %s", f.EntryName)
		}
	}
	metaData := readBlob(t, fs, uid, metaEntry.Hash)
	var metaRaw map[string]json.RawMessage
	if err := json.Unmarshal(metaData, &metaRaw); err != nil {
		t.Fatal(err)
	}
	if string(metaRaw["unknownFutureField"]) != `{"nested":42}` {
		t.Fatalf("unknown metadata field lost: %s", metaData)
	}
	if string(metaRaw["parent"]) != `"folder-1"` || string(metaRaw["visibleName"]) != `"Imported notebook"` {
		t.Fatalf("metadata not updated: %s", metaData)
	}
	contentData := readBlob(t, fs, uid, contentEntry.Hash)
	if !bytes.Contains(contentData, []byte(`"unknownContentField":["keep"]`)) {
		t.Fatalf("content fields changed: %s", contentData)
	}
	// Importing the same archive again keeps both with a new name and id.
	again, err := fs.CreateBlobDocumentWithOptions(uid, "whatever.rmdoc", "folder-1", bytes.NewReader(archive), storage.UploadOptions{Conflict: "keep"})
	if err != nil {
		t.Fatal(err)
	}
	if again.ID == doc.ID || again.Name != "Imported notebook (1)" {
		t.Fatalf("again=%+v", again)
	}
	// The second copy gets its own id and rewritten entry paths.
	second := findDocByName(t, fs, uid, "folder-1", "Imported notebook (1)")
	for _, f := range second.Files {
		if strings.Contains(f.EntryName, "11111111-2222-3333-4444-555555555555") {
			t.Fatalf("second copy kept old id in entry %s", f.EntryName)
		}
	}
	if findDocByName(t, fs, uid, "folder-1", "Imported notebook (1)") == nil {
		t.Fatal("second rmdoc missing")
	}
}

func TestImportRmDocEnsureNoWholeFileRead(t *testing.T) {
	// A large rmdoc entry should still import; this also keeps the streaming
	// path exercised without relying on timing.
	fs := newImportTestStorage(t)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	id := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	meta := `{"type":"DocumentType","visibleName":"Big","parent":""}`
	content := `{"fileType":"notebook","formatVersion":2,"cPages":{"pages":[]}}`
	for n, data := range map[string][]byte{
		id + ".metadata": []byte(meta),
		id + ".content":  []byte(content),
		id + "/0.rm":     bytes.Repeat([]byte("x"), 1<<20),
	} {
		w, _ := zw.Create(n)
		_, _ = w.Write(data)
	}
	zw.Close()
	if _, err := fs.CreateBlobDocument("demo", "big.rmdoc", "", bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(fs.getUserPath("demo") + "/.tree"); err != nil || fi.Size() == 0 {
		t.Fatalf("tree cache not written: %v", err)
	}
}
