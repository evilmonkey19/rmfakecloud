package fs

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/docexport"
	"github.com/ddvk/rmfakecloud/internal/docview"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

func readExportBlobBytes(ls *LocalBlobStorage, hash string) ([]byte, error) {
	r, err := ls.GetReader(hash)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func findDocFile(doc *models.HashDoc, suffix string) *models.HashEntry {
	for _, f := range doc.Files {
		if strings.HasSuffix(strings.ToLower(f.EntryName), suffix) {
			return f
		}
	}
	return nil
}

func buildExportDocument(docid string, doc *models.HashDoc, ls *LocalBlobStorage) (*docexport.Document, error) {
	out := &docexport.Document{Name: docid, FileType: doc.PayloadType}
	if meta := findDocFile(doc, storage.MetadataFileExt); meta != nil {
		if data, err := readExportBlobBytes(ls, meta.Hash); err == nil {
			var m struct {
				VisibleName string `json:"visibleName"`
			}
			if json.Unmarshal(data, &m) == nil && strings.TrimSpace(m.VisibleName) != "" {
				out.Name = m.VisibleName
			}
		}
	}
	var content *docview.Content
	if ce := findDocFile(doc, storage.ContentFileExt); ce != nil {
		if data, err := readExportBlobBytes(ls, ce.Hash); err == nil {
			content, _ = docview.ParseContent(data)
		}
	}
	if content == nil {
		content = &docview.Content{FileType: doc.PayloadType}
	}
	if content.FileType != "" {
		out.FileType = content.FileType
	}
	if pe := findDocFile(doc, storage.PdfFileExt); pe != nil {
		if data, err := readExportBlobBytes(ls, pe.Hash); err == nil {
			out.PDF = data
		}
	}
	rmByName := map[string]*models.HashEntry{}
	for _, f := range doc.Files {
		if strings.HasSuffix(strings.ToLower(f.EntryName), storage.RmFileExt) {
			rmByName[f.EntryName] = f
		}
	}
	for _, p := range content.Pages {
		idx := p.Index
		entry := rmByName[docid+"/"+p.ID+storage.RmFileExt]
		if entry == nil {
			// old pages stored by numeric index
			entry = rmByName[docid+"/"+itoa(idx)+storage.RmFileExt]
		}
		page := docexport.Page{ID: p.ID, Index: idx, Redir: p.Redir}
		if entry != nil {
			hash := entry.Hash
			page.LoadRM = func() ([]byte, error) {
				return readExportBlobBytes(ls, hash)
			}
		}
		out.Pages = append(out.Pages, page)
	}
	if len(out.Pages) == 0 && out.PDF != nil {
		out.Pages = []docexport.Page{{ID: "page-1", Index: 0}}
	}
	return out, nil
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

func renderExportPDF(doc *docexport.Document) (io.ReadCloser, error) {
	rng := docexport.Range{From: 0, To: len(doc.Pages) - 1}
	var buf bytes.Buffer
	if err := doc.RenderPDF(context.Background(), rng, &buf, nil); err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(buf.Bytes())), nil
}

func buildExportDocumentFromZip(zipPath, fallbackID string) (*docexport.Document, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		files[strings.TrimPrefix(f.Name, "/")] = data
	}
	base := fallbackID
	var metaName string
	var contentBytes, pdfBytes []byte
	rmData := map[string][]byte{}
	for name, data := range files {
		lower := strings.ToLower(name)
		clean := strings.TrimPrefix(name, "./")
		dir, file := "", clean
		if idx := strings.LastIndex(clean, "/"); idx >= 0 {
			dir, file = clean[:idx], clean[idx+1:]
		}
		_ = lower
		switch {
		case strings.HasSuffix(file, storage.MetadataFileExt):
			var m struct {
				VisibleName string `json:"visibleName"`
			}
			if json.Unmarshal(data, &m) == nil && strings.TrimSpace(m.VisibleName) != "" {
				metaName = strings.TrimSpace(m.VisibleName)
			}
		case strings.HasSuffix(file, storage.ContentFileExt):
			contentBytes = data
		case strings.HasSuffix(file, storage.PdfFileExt) && dir == "":
			pdfBytes = data
		case strings.HasSuffix(file, storage.RmFileExt):
			if dir != "" {
				rmData[dir+"/"+strings.TrimSuffix(file, storage.RmFileExt)] = data
			} else {
				rmData[strings.TrimSuffix(file, storage.RmFileExt)] = data
			}
		}
	}
	_ = base
	if metaName != "" {
		base = metaName
	}
	content, err := docview.ParseContent(contentBytes)
	if err != nil {
		return nil, err
	}
	out := &docexport.Document{Name: base, FileType: content.FileType, PDF: pdfBytes}
	for _, p := range content.Pages {
		page := docexport.Page{ID: p.ID, Index: p.Index, Redir: p.Redir}
		if data, ok := rmData[fallbackID+"/"+p.ID]; ok {
			raw := data
			page.LoadRM = func() ([]byte, error) { return raw, nil }
		} else if data, ok := rmData[strings.TrimSuffix(fallbackID, storage.ZipFileExt)+"/"+p.ID]; ok {
			raw := data
			page.LoadRM = func() ([]byte, error) { return raw, nil }
		}
		out.Pages = append(out.Pages, page)
	}
	if len(out.Pages) == 0 && len(pdfBytes) > 0 {
		out.Pages = []docexport.Page{{ID: "page-1", Index: 0}}
	}
	return out, nil
}
