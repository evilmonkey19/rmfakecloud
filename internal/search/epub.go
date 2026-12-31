package search

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"path"
	"strings"

	xhtml "golang.org/x/net/html"
)

const maxEPUBEntry = 4 << 20

func readZipFile(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	if limit <= 0 {
		limit = maxEPUBEntry
	}
	return io.ReadAll(io.LimitReader(rc, limit))
}

func stripHTML(data []byte) string {
	z := xhtml.NewTokenizer(bytes.NewReader(data))
	var b strings.Builder
	skip := 0
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		tok := z.Token()
		switch tt {
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			switch strings.ToLower(tok.Data) {
			case "script", "style", "head":
				if tt == xhtml.StartTagToken {
					skip++
				}
			case "br", "p", "div", "li", "tr", "h1", "h2", "h3", "h4", "h5", "h6", "section", "article", "blockquote":
				b.WriteByte('\n')
			}
		case xhtml.EndTagToken:
			switch strings.ToLower(tok.Data) {
			case "script", "style", "head":
				if skip > 0 {
					skip--
				}
			case "p", "div", "li", "tr", "h1", "h2", "h3", "h4", "h5", "h6", "section", "article", "blockquote":
				b.WriteByte('\n')
			}
		case xhtml.TextToken:
			if skip == 0 {
				b.WriteString(tok.Data)
				b.WriteByte(' ')
			}
		}
	}
	return b.String()
}

func buildEPUB(ctx context.Context, idx *Index, src Source, limits Limits) error {
	if src.PayloadHash == "" {
		return nil
	}
	data, err := src.Load(src.PayloadHash)
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	find := func(name string) *zip.File {
		name = strings.TrimPrefix(name, "/")
		for _, f := range zr.File {
			if strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "/") == name {
				return f
			}
		}
		return nil
	}
	opfPath := ""
	if cf := find("META-INF/container.xml"); cf != nil {
		if raw, err := readZipFile(cf, 1<<20); err == nil {
			var container struct {
				Rootfiles []struct {
					FullPath string `xml:"full-path,attr"`
				} `xml:"rootfiles>rootfile"`
			}
			if xml.Unmarshal(raw, &container) == nil && len(container.Rootfiles) > 0 {
				opfPath = strings.TrimPrefix(container.Rootfiles[0].FullPath, "/")
			}
		}
	}
	if opfPath == "" {
		for _, f := range zr.File {
			if strings.HasSuffix(strings.ToLower(f.Name), ".opf") {
				opfPath = strings.TrimPrefix(f.Name, "/")
				break
			}
		}
	}
	if opfPath == "" {
		return errors.New("epub has no package document")
	}
	opfFile := find(opfPath)
	if opfFile == nil {
		return errors.New("epub package document missing")
	}
	raw, err := readZipFile(opfFile, 4<<20)
	if err != nil {
		return err
	}
	var pkg struct {
		Manifest struct {
			Items []struct {
				ID   string `xml:"id,attr"`
				Href string `xml:"href,attr"`
			} `xml:"item"`
		} `xml:"manifest"`
		Spine struct {
			Itemrefs []struct {
				IDRef  string `xml:"idref,attr"`
				Linear string `xml:"linear,attr"`
			} `xml:"itemref"`
		} `xml:"spine"`
	}
	if err := xml.Unmarshal(raw, &pkg); err != nil {
		return err
	}
	hrefByID := make(map[string]string, len(pkg.Manifest.Items))
	for _, item := range pkg.Manifest.Items {
		hrefByID[item.ID] = item.Href
	}
	baseDir := path.Dir(opfPath)
	pageNo := 0
	mapped := map[int]PageSource{}
	for _, p := range src.Pages {
		if p.SourcePage > 0 {
			mapped[p.SourcePage] = p
		}
	}
	maxBytes := limits.maxBytes()
	for _, ref := range pkg.Spine.Itemrefs {
		if strings.EqualFold(ref.Linear, "no") {
			continue
		}
		pageNo++
		if ctx.Err() != nil {
			return nil
		}
		if len(src.Pages) > 0 {
			if _, ok := mapped[pageNo]; !ok {
				continue
			}
		}
		href := hrefByID[ref.IDRef]
		if href == "" {
			continue
		}
		if decoded, err := url.PathUnescape(href); err == nil {
			href = decoded
		}
		entryPath := path.Clean(path.Join(baseDir, href))
		entryPath = strings.TrimPrefix(entryPath, "/")
		entryFile := find(entryPath)
		text := ""
		if entryFile != nil {
			if pageData, err := readZipFile(entryFile, maxEPUBEntry); err == nil {
				text = stripHTML(pageData)
			}
		}
		number := pageNo
		var tags []string
		if p, ok := mapped[pageNo]; ok {
			number = p.Number
			tags = p.Tags
		}
		idx.addPage(number, text, tags, maxBytes)
	}
	return nil
}
