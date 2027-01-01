package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/docview"
	"github.com/ddvk/rmfakecloud/internal/rmrender"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const immutableCache = "private, max-age=31536000, immutable"

// rendererVersion must change when rendering changes the page output.
const rendererVersion = "2"

func pageVersion(entry *models.HashEntry) string {
	inkHash := "none"
	if entry != nil {
		inkHash = entry.Hash
	}
	return sha256Hex(rendererVersion + "|" + inkHash)
}

type apiPage struct {
	ID           string   `json:"id"`
	Index        int      `json:"index"`
	PageNumber   int      `json:"pageNumber"`
	Template     string   `json:"template"`
	Tags         []string `json:"tags"`
	Redir        *int     `json:"redir,omitempty"`
	PDFPage      *int     `json:"pdfPage,omitempty"`
	HasInk       bool     `json:"hasInk"`
	SVGURL       string   `json:"svgUrl"`
	ThumbnailURL string   `json:"thumbnailUrl"`
}

type apiPagesResponse struct {
	DocID         string    `json:"docId"`
	FileType      string    `json:"fileType"`
	FormatVersion int       `json:"formatVersion"`
	PageCount     int       `json:"pageCount"`
	Tags          []string  `json:"tags"`
	Pages         []apiPage `json:"pages"`
}

type apiThumbPDF struct {
	Kind       string  `json:"kind"`
	FileType   string  `json:"fileType"`
	DocID      string  `json:"docId"`
	Page       apiPage `json:"page"`
	PDFPage    int     `json:"pdfPage"`
	PageWidth  int     `json:"pageWidth"`
	PageHeight int     `json:"pageHeight"`
	PayloadURL string  `json:"payloadUrl"`
	InkURL     string  `json:"inkUrl"`
	HasInk     bool    `json:"hasInk"`
}

type pageContext struct {
	uid         string
	docid       string
	tree        *models.HashTree
	doc         *models.HashDoc
	content     *docview.Content
	contentHash string
}

func (app *ReactAppWrapper) loadPageContext(c *gin.Context) (*pageContext, error) {
	uid := userID(c)
	docid := common.ParamS(docIDParam, c)
	if docid == "" {
		return nil, errors.New("missing document id")
	}
	if app.blobHandler == nil {
		return nil, errors.New("blob storage unavailable")
	}
	tree, err := app.blobHandler.GetCachedTree(uid)
	if err != nil {
		return nil, err
	}
	doc, err := tree.FindDoc(docid)
	if err != nil {
		return nil, err
	}
	if doc.Deleted || string(doc.MetadataFile.CollectionType) == "CollectionType" {
		return nil, errors.New("not a document")
	}
	var contentEntry *models.HashEntry
	for _, f := range doc.Files {
		if f.IsContent() {
			contentEntry = f
			break
		}
	}
	if contentEntry == nil {
		return nil, errors.New("content not found")
	}
	data, err := app.readBlob(uid, contentEntry.Hash)
	if err != nil {
		return nil, err
	}
	content, err := docview.ParseContent(data)
	if err != nil {
		log.Warn("cannot parse content for ", docid, ": ", err)
		content = &docview.Content{FileType: doc.PayloadType, FormatVersion: 1}
	}
	if content.FileType == "" {
		content.FileType = doc.PayloadType
	}
	return &pageContext{uid: uid, docid: docid, tree: tree, doc: doc, content: content, contentHash: contentEntry.Hash}, nil
}

func (app *ReactAppWrapper) readBlob(uid, hash string) ([]byte, error) {
	r, _, _, _, err := app.blobHandler.LoadBlob(uid, hash)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func (app *ReactAppWrapper) findRMEntry(doc *models.HashDoc, docid, pageID string, index int) *models.HashEntry {
	wanted := docid + "/" + pageID + ".rm"
	for _, f := range doc.Files {
		if f.EntryName == wanted {
			return f
		}
	}
	if pageID != "" {
		// Some old documents store pages by numeric index instead of id.
		alt := docid + "/" + strconv.Itoa(index) + ".rm"
		for _, f := range doc.Files {
			if f.EntryName == alt {
				return f
			}
		}
	}
	return nil
}

func (app *ReactAppWrapper) findPayloadEntry(doc *models.HashDoc, docid string) (*models.HashEntry, string) {
	pdfName := docid + ".pdf"
	epubName := docid + ".epub"
	var pdfEntry, epubEntry *models.HashEntry
	for _, f := range doc.Files {
		if f.EntryName == pdfName {
			pdfEntry = f
		}
		if f.EntryName == epubName {
			epubEntry = f
		}
	}
	if pdfEntry != nil {
		return pdfEntry, "pdf"
	}
	if epubEntry != nil {
		return epubEntry, "epub"
	}
	// Fallback: any payload entry with a matching extension.
	for _, f := range doc.Files {
		lower := strings.ToLower(f.EntryName)
		if strings.HasSuffix(lower, ".pdf") {
			return f, "pdf"
		}
		if strings.HasSuffix(lower, ".epub") {
			return f, "epub"
		}
	}
	return nil, ""
}

func (app *ReactAppWrapper) pageHasInk(ctx *pageContext, page docview.Page) bool {
	entry := app.findRMEntry(ctx.doc, ctx.docid, page.ID, page.Index)
	if entry == nil || entry.Size == 0 {
		return false
	}
	data, err := app.readBlob(ctx.uid, entry.Hash)
	if err != nil || len(data) == 0 {
		return false
	}
	return rmrender.HasInk(data)
}

func isPDFLike(fileType string) bool {
	return fileType == "pdf" || fileType == "epub"
}

func (app *ReactAppWrapper) buildAPIPage(ctx *pageContext, p docview.Page) apiPage {
	tags := p.Tags
	if tags == nil {
		tags = []string{}
	}
	escapedDoc := url.PathEscape(ctx.docid)
	escapedPage := url.PathEscape(p.ID)
	version := pageVersion(app.findRMEntry(ctx.doc, ctx.docid, p.ID, p.Index))
	ap := apiPage{
		ID:           p.ID,
		Index:        p.Index,
		PageNumber:   p.Index + 1,
		Template:     p.Template,
		Tags:         tags,
		Redir:        p.Redir,
		HasInk:       app.pageHasInk(ctx, p),
		SVGURL:       "/ui/api/documents/" + escapedDoc + "/pages/" + escapedPage + ".svg?v=" + version,
		ThumbnailURL: "/ui/api/documents/" + escapedDoc + "/thumbnail?page=" + strconv.Itoa(p.Index+1) + "&v=" + version,
	}
	if isPDFLike(ctx.content.FileType) {
		if pdfPage, ok := pagePDFNumber(ctx.content, p); ok {
			ap.PDFPage = &pdfPage
		}
	}
	return ap
}

// pagePDFNumber returns the one-based PDF page for a PDF-backed page. Pages
// added to a PDF or ebook are note pages without a redir entry.
func pagePDFNumber(content *docview.Content, p docview.Page) (int, bool) {
	if p.Redir != nil && *p.Redir >= 0 {
		return *p.Redir + 1, true
	}
	if content.FormatVersion < 2 {
		return p.Index + 1, true
	}
	return 0, false
}

func (app *ReactAppWrapper) listDocumentPages(c *gin.Context) {
	ctx, err := app.loadPageContext(c)
	if err != nil {
		app.pageError(c, err)
		return
	}
	resp := apiPagesResponse{
		DocID:         ctx.docid,
		FileType:      ctx.content.FileType,
		FormatVersion: ctx.content.FormatVersion,
		PageCount:     len(ctx.content.Pages),
		Tags:          ctx.content.DocTags,
		Pages:         make([]apiPage, 0, len(ctx.content.Pages)),
	}
	if resp.Tags == nil {
		resp.Tags = []string{}
	}
	for _, p := range ctx.content.Pages {
		resp.Pages = append(resp.Pages, app.buildAPIPage(ctx, p))
	}
	body := mustJSON(resp)
	etag := sha256Hex(string(body))
	c.Header("Cache-Control", "private, no-cache")
	if writeETagBody(c, etag, "application/json; charset=utf-8", body) {
		return
	}
}

func (app *ReactAppWrapper) pageError(c *gin.Context, err error) {
	msg := err.Error()
	if strings.Contains(msg, "not found") || strings.Contains(msg, "not a document") || strings.Contains(msg, "missing document") || strings.Contains(msg, "content not found") {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	log.Error("page api: ", err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "cannot load document"})
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}

func etagMatches(header, etag string) bool {
	if header == "" {
		return false
	}
	quoted := `"` + etag + `"`
	for _, part := range strings.Split(header, ",") {
		p := strings.TrimSpace(part)
		if p == "*" || p == quoted || p == etag || strings.TrimPrefix(p, "W/") == quoted {
			return true
		}
	}
	return false
}

// writeETagBody writes the response unless If-None-Match matched; returns true
// when a 304 was sent.
func writeETagBody(c *gin.Context, etag, contentType string, body []byte) bool {
	c.Header("ETag", `"`+etag+`"`)
	if etagMatches(c.GetHeader("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		return true
	}
	c.Data(http.StatusOK, contentType, body)
	return true
}

func (app *ReactAppWrapper) getPageSVG(c *gin.Context) {
	ctx, err := app.loadPageContext(c)
	if err != nil {
		app.pageError(c, err)
		return
	}
	param := c.Param("pageid")
	if !strings.HasSuffix(param, ".svg") {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	pageID := strings.TrimSuffix(param, ".svg")
	page, ok := ctx.content.PageByID(pageID)
	if !ok {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "page not found"})
		return
	}
	transparent := isPDFLike(ctx.content.FileType)
	opts := rmrender.Options{Transparent: transparent}
	entry := app.findRMEntry(ctx.doc, ctx.docid, page.ID, page.Index)
	var svg []byte
	etag := ""
	version := pageVersion(entry)
	if entry != nil {
		data, err := app.readBlob(ctx.uid, entry.Hash)
		if err != nil {
			app.pageError(c, err)
			return
		}
		if len(data) == 0 {
			svg = rmrender.RenderBlank(opts)
		} else {
			svg, err = rmrender.Render(data, opts)
			if err != nil {
				log.Error("render page ", ctx.docid, "/", page.ID, ": ", err)
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "cannot render page"})
				return
			}
		}
		mode := "bg"
		if transparent {
			mode = "tr"
		}
		etag = version + "-" + mode
	} else {
		svg = rmrender.RenderBlank(opts)
		mode := "bg"
		if transparent {
			mode = "tr"
		}
		etag = version + "-blank-" + mode
	}
	cacheControl := "private, no-cache"
	if c.Query("v") == version {
		cacheControl = immutableCache
	}
	c.Header("Cache-Control", cacheControl)
	writeETagBody(c, etag, "image/svg+xml; charset=utf-8", svg)
}

func (app *ReactAppWrapper) getDocumentPayload(c *gin.Context) {
	ctx, err := app.loadPageContext(c)
	if err != nil {
		app.pageError(c, err)
		return
	}
	entry, kind := app.findPayloadEntry(ctx.doc, ctx.docid)
	if entry == nil {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "no payload"})
		return
	}
	data, err := app.readBlob(ctx.uid, entry.Hash)
	if err != nil {
		app.pageError(c, err)
		return
	}
	ct := "application/octet-stream"
	if kind == "pdf" {
		ct = "application/pdf"
	} else if kind == "epub" {
		ct = "application/epub+zip"
	}
	c.Header("Cache-Control", immutableCache)
	writeETagBody(c, entry.Hash, ct, data)
}

func (app *ReactAppWrapper) getDocumentThumbnail(c *gin.Context) {
	ctx, err := app.loadPageContext(c)
	if err != nil {
		app.pageError(c, err)
		return
	}
	if len(ctx.content.Pages) == 0 {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "no pages"})
		return
	}
	page, err := selectPage(ctx.content, c.Query("page"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	ap := app.buildAPIPage(ctx, page)
	if !isPDFLike(ctx.content.FileType) {
		opts := rmrender.Options{Transparent: false}
		entry := app.findRMEntry(ctx.doc, ctx.docid, page.ID, page.Index)
		var svg []byte
		etag := ""
		version := pageVersion(entry)
		if entry != nil {
			data, err := app.readBlob(ctx.uid, entry.Hash)
			if err != nil {
				app.pageError(c, err)
				return
			}
			if len(data) == 0 {
				svg = rmrender.RenderBlank(opts)
			} else {
				svg, err = rmrender.Render(data, opts)
				if err != nil {
					log.Error("render thumbnail ", ctx.docid, "/", page.ID, ": ", err)
					c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "cannot render page"})
					return
				}
			}
			etag = version + "-thumb"
		} else {
			svg = rmrender.RenderBlank(opts)
			etag = version + "-blank-thumb"
		}
		cacheControl := "private, no-cache"
		if c.Query("v") == version {
			cacheControl = immutableCache
		}
		c.Header("Cache-Control", cacheControl)
		writeETagBody(c, etag, "image/svg+xml; charset=utf-8", svg)
		return
	}
	rmEntry := app.findRMEntry(ctx.doc, ctx.docid, page.ID, page.Index)
	rmHash := "none"
	if rmEntry != nil {
		rmHash = rmEntry.Hash
	}
	payload, payloadKind := app.findPayloadEntry(ctx.doc, ctx.docid)
	payloadHash := "none"
	if payload != nil {
		payloadHash = payload.Hash
	}
	pdfPage := 0
	hasPDF := false
	if num, ok := pagePDFNumber(ctx.content, page); ok {
		pdfPage, hasPDF = num, true
	}
	escapedDoc := url.PathEscape(ctx.docid)
	kind := "pdf"
	if payloadKind == "epub" {
		kind = "epub"
	}
	if !hasPDF {
		kind = "note"
	}
	resp := apiThumbPDF{
		Kind:       kind,
		FileType:   ctx.content.FileType,
		DocID:      ctx.docid,
		Page:       ap,
		PDFPage:    pdfPage,
		PageWidth:  rmrender.PageWidth,
		PageHeight: rmrender.PageHeight,
		PayloadURL: "/ui/api/documents/" + escapedDoc + "/payload",
		InkURL:     ap.SVGURL,
		HasInk:     ap.HasInk,
	}
	etag := sha256Hex(ctx.contentHash + "|" + payloadHash + "|" + rmHash + "|" + strconv.Itoa(pdfPage) + "|" + kind + "|" + pageVersion(rmEntry))
	c.Header("Cache-Control", "private, no-cache")
	writeETagBody(c, etag, "application/json; charset=utf-8", mustJSON(resp))
}

func selectPage(content *docview.Content, query string) (docview.Page, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return content.Pages[0], nil
	}
	if p, ok := content.PageByID(q); ok {
		return p, nil
	}
	n, err := strconv.Atoi(q)
	if err != nil {
		return docview.Page{}, errors.New("invalid page")
	}
	if n <= 0 {
		return content.Pages[0], nil
	}
	idx := n - 1
	if idx < 0 || idx >= len(content.Pages) {
		return docview.Page{}, errors.New("page out of range")
	}
	return content.Pages[idx], nil
}

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}
