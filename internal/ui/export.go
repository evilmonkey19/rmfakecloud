package ui

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ddvk/rmfakecloud/internal/docexport"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	log "github.com/sirupsen/logrus"
)

func sanitizeExportName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', '\r', '\n', 0:
			return '_'
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." {
		return "document"
	}
	return name
}

func exportFilename(name, ext string) string {
	name = sanitizeExportName(name)
	ext = "." + strings.TrimPrefix(ext, ".")
	if strings.HasSuffix(strings.ToLower(name), strings.ToLower(ext)) {
		return name
	}
	return name + ext
}

func exportContentDisposition(filename string) string {
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": filename}); v != "" {
		return v
	}
	return fmt.Sprintf("attachment; filename=\"%s\"", filename)
}

func (app *ReactAppWrapper) loadExportDocument(c *gin.Context, withPDF bool) (*docexport.Document, *pageContext, error) {
	ctx, err := app.loadPageContext(c)
	if err != nil {
		return nil, nil, err
	}
	name := strings.TrimSpace(ctx.doc.MetadataFile.DocumentName)
	if name == "" {
		for _, f := range ctx.doc.Files {
			if f.IsMetadata() {
				if data, err := app.readBlob(ctx.uid, f.Hash); err == nil {
					var meta struct {
						VisibleName string `json:"visibleName"`
					}
					if json.Unmarshal(data, &meta) == nil && strings.TrimSpace(meta.VisibleName) != "" {
						name = strings.TrimSpace(meta.VisibleName)
					}
				}
				break
			}
		}
	}
	if name == "" {
		name = ctx.docid
	}
	doc := &docexport.Document{
		Name:     name,
		FileType: ctx.content.FileType,
	}
	if doc.FileType == "" {
		doc.FileType = ctx.doc.PayloadType
	}
	for _, p := range ctx.content.Pages {
		page := docexport.Page{ID: p.ID, Index: p.Index, Redir: p.Redir}
		entry := app.findRMEntry(ctx.doc, ctx.docid, p.ID, p.Index)
		if entry != nil {
			hash := entry.Hash
			uid := ctx.uid
			appRef := app
			page.LoadRM = func() ([]byte, error) {
				return appRef.readBlob(uid, hash)
			}
		}
		doc.Pages = append(doc.Pages, page)
	}
	if withPDF {
		if entry, kind := app.findPayloadEntry(ctx.doc, ctx.docid); entry != nil && kind == "pdf" {
			data, err := app.readBlob(ctx.uid, entry.Hash)
			if err != nil {
				return nil, nil, err
			}
			doc.PDF = data
		}
	}
	if len(doc.Pages) == 0 && len(doc.PDF) > 0 {
		doc.Pages = []docexport.Page{{ID: "page-1", Index: 0}}
	}
	return doc, ctx, nil
}

func parsePageParam(s string, total int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, errors.New("page must be a number")
	}
	if n < 1 || n > total {
		return 0, fmt.Errorf("page %d is outside the document (1-%d)", n, total)
	}
	return n - 1, nil
}

func parseExportRangeValues(fromStr, toStr, pageStr, pagesStr string, total int) (docexport.Range, error) {
	if total == 0 {
		return docexport.Range{}, errors.New("this document has no pages")
	}
	if strings.TrimSpace(pageStr) != "" {
		n, err := parsePageParam(pageStr, total)
		if err != nil {
			return docexport.Range{}, err
		}
		return docexport.Range{From: n, To: n}, nil
	}
	if strings.TrimSpace(pagesStr) != "" && strings.ToLower(strings.TrimSpace(pagesStr)) != "all" {
		p := strings.TrimSpace(pagesStr)
		if strings.Contains(p, "-") {
			parts := strings.SplitN(p, "-", 2)
			fromStr, toStr = parts[0], parts[1]
		} else if strings.Contains(p, ",") {
			parts := strings.Split(p, ",")
			if len(parts) == 1 {
				fromStr, toStr = parts[0], parts[0]
			} else {
				// validate list and export contiguous span only if consecutive
				nums := make([]int, 0, len(parts))
				for _, part := range parts {
					n, err := parsePageParam(part, total)
					if err != nil {
						return docexport.Range{}, err
					}
					nums = append(nums, n)
				}
				for i := 1; i < len(nums); i++ {
					if nums[i] != nums[i-1]+1 {
						return docexport.Range{}, errors.New("page list must be a consecutive range")
					}
				}
				return docexport.Range{From: nums[0], To: nums[len(nums)-1]}, nil
			}
		} else {
			fromStr, toStr = p, p
		}
	}
	from := 0
	to := total - 1
	if strings.TrimSpace(fromStr) != "" {
		n, err := parsePageParam(fromStr, total)
		if err != nil {
			return docexport.Range{}, err
		}
		from = n
	}
	if strings.TrimSpace(toStr) != "" {
		n, err := parsePageParam(toStr, total)
		if err != nil {
			return docexport.Range{}, err
		}
		to = n
	}
	if from > to {
		return docexport.Range{}, fmt.Errorf("page range %d-%d is not valid", from+1, to+1)
	}
	return docexport.Range{From: from, To: to}, nil
}

func (app *ReactAppWrapper) exportRange(c *gin.Context, total int) (docexport.Range, bool) {
	rng, err := parseExportRangeValues(c.Query("from"), c.Query("to"), c.Query("page"), c.Query("pages"), total)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return docexport.Range{}, false
	}
	return rng, true
}

func (app *ReactAppWrapper) getDocumentExport(c *gin.Context) {
	format := strings.ToLower(strings.TrimSpace(c.DefaultQuery("format", "")))
	if format == "" {
		format = strings.ToLower(strings.TrimSpace(c.DefaultQuery("type", "pdf")))
	}
	switch format {
	case "rmdoc":
		if rawPages := c.QueryArray("pages"); len(rawPages) > 0 {
			app.exportDocumentPages(c)
			return
		}
		doc, ctx, err := app.loadExportDocument(c, false)
		if err != nil {
			app.pageError(c, err)
			return
		}
		reader, err := app.blobHandler.ExportRmDoc(ctx.uid, ctx.docid)
		if err != nil {
			log.Error("rmdoc export: ", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not create .rmdoc archive"})
			return
		}
		defer reader.Close()
		filename := exportFilename(doc.Name, "rmdoc")
		c.Header("Content-Disposition", exportContentDisposition(filename))
		c.Header("Content-Type", "application/zip")
		c.Header("Cache-Control", "no-store")
		c.Status(http.StatusOK)
		_, _ = io.Copy(c.Writer, reader)
	case "original":
		doc, ctx, err := app.loadExportDocument(c, false)
		if err != nil {
			app.pageError(c, err)
			return
		}
		entry, kind := app.findPayloadEntry(ctx.doc, ctx.docid)
		if entry == nil {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "This document has no original PDF or EPUB file"})
			return
		}
		data, err := app.readBlob(ctx.uid, entry.Hash)
		if err != nil {
			app.pageError(c, err)
			return
		}
		ext := kind
		ct := "application/pdf"
		if kind == "epub" {
			ct = "application/epub+zip"
		}
		c.Header("Content-Disposition", exportContentDisposition(exportFilename(doc.Name, ext)))
		c.Header("Content-Type", ct)
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, ct, data)
	case "pdf":
		app.getDocumentExportPDF(c)
	case "png", "svg":
		app.getDocumentExportImages(c, format)
	default:
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Unsupported export format"})
	}
}

func (app *ReactAppWrapper) getDocumentExportPDF(c *gin.Context) {
	doc, _, err := app.loadExportDocument(c, true)
	if err != nil {
		app.pageError(c, err)
		return
	}
	rng, ok := app.exportRange(c, len(doc.Pages))
	if !ok {
		return
	}
	tmp, err := os.CreateTemp("", "rmfakecloud-export-*.pdf")
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not prepare the export"})
		return
	}
	path := tmp.Name()
	defer os.Remove(path)
	if err := doc.RenderPDF(c.Request.Context(), rng, tmp, nil); err != nil {
		tmp.Close()
		if errors.Is(err, context.Canceled) {
			return
		}
		log.Error("pdf export: ", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": friendlyExportError(err)})
		return
	}
	info, _ := tmp.Stat()
	if err := tmp.Close(); err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not finish the export"})
		return
	}
	filename := exportFilename(doc.Name, "pdf")
	c.Header("Content-Disposition", exportContentDisposition(filename))
	c.Header("Content-Type", "application/pdf")
	c.Header("Cache-Control", "no-store")
	if info != nil {
		c.Header("Content-Length", strconv.FormatInt(info.Size(), 10))
	}
	c.File(path)
}

func friendlyExportError(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "no pages") {
		return "This document has no pages to export"
	}
	if strings.Contains(msg, "original PDF") {
		return "Could not read the original PDF"
	}
	if strings.Contains(msg, "protected") {
		return "The original PDF is protected and cannot be exported"
	}
	if strings.Contains(msg, "page") && strings.Contains(msg, "not in") {
		return "A selected page is not in the original PDF"
	}
	return "Could not create the PDF"
}

func (app *ReactAppWrapper) renderExportPage(c *gin.Context, page docexport.Page, format string, ink bool) ([]byte, string, error) {
	if format == "svg" {
		data, err := docexport.RenderSVG(page, ink, true)
		return data, "image/svg+xml; charset=utf-8", err
	}
	data, err := docexport.RenderPNG(page, ink, 1)
	return data, "image/png", err
}

func (app *ReactAppWrapper) getDocumentExportImages(c *gin.Context, format string) {
	doc, _, err := app.loadExportDocument(c, false)
	if err != nil {
		app.pageError(c, err)
		return
	}
	rng, ok := app.exportRange(c, len(doc.Pages))
	if !ok {
		return
	}
	ink := c.Query("ink") == "1" || c.Query("ink") == "true"
	count := rng.To - rng.From + 1
	ext := format
	if count == 1 {
		page := doc.Pages[rng.From]
		data, ct, err := app.renderExportPage(c, page, format, ink)
		if err != nil {
			log.Error(format, " export: ", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not render this page"})
			return
		}
		filename := exportFilename(doc.Name, ext)
		c.Header("Content-Disposition", exportContentDisposition(filename))
		c.Header("Content-Type", ct)
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, ct, data)
		return
	}
	tmp, err := os.CreateTemp("", "rmfakecloud-export-*.zip")
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not prepare the export"})
		return
	}
	path := tmp.Name()
	defer os.Remove(path)
	zw := zip.NewWriter(tmp)
	base := sanitizeExportName(doc.Name)
	for i := rng.From; i <= rng.To; i++ {
		select {
		case <-c.Request.Context().Done():
			zw.Close()
			tmp.Close()
			return
		default:
		}
		data, _, err := app.renderExportPage(c, doc.Pages[i], format, ink)
		if err != nil {
			zw.Close()
			tmp.Close()
			log.Error(format, " export page: ", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not render a page"})
			return
		}
		name := fmt.Sprintf("%s - page %d.%s", base, i+1, ext)
		fw, err := zw.Create(name)
		if err != nil {
			zw.Close()
			tmp.Close()
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not create the export archive"})
			return
		}
		if _, err := fw.Write(data); err != nil {
			zw.Close()
			tmp.Close()
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not create the export archive"})
			return
		}
	}
	if err := zw.Close(); err != nil {
		tmp.Close()
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not create the export archive"})
		return
	}
	info, _ := tmp.Stat()
	if err := tmp.Close(); err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not finish the export"})
		return
	}
	filename := exportFilename(doc.Name, "zip")
	c.Header("Content-Disposition", exportContentDisposition(filename))
	c.Header("Content-Type", "application/zip")
	c.Header("Cache-Control", "no-store")
	if info != nil {
		c.Header("Content-Length", strconv.FormatInt(info.Size(), 10))
	}
	c.File(path)
}

// --- asynchronous PDF export jobs ------------------------------------------

type exportJob struct {
	mu       sync.Mutex
	id       string
	uid      string
	state    string // running, done, error, cancelled
	done     int
	total    int
	fileName string
	errMsg   string
	path     string
	size     int64
	cancel   context.CancelFunc
	created  time.Time
}

type exportJobs struct {
	mu   sync.Mutex
	jobs map[string]*exportJob
}

func newExportJobs() *exportJobs {
	return &exportJobs{jobs: make(map[string]*exportJob)}
}

func (j *exportJob) snapshot() gin.H {
	j.mu.Lock()
	defer j.mu.Unlock()
	return gin.H{
		"id":       j.id,
		"state":    j.state,
		"done":     j.done,
		"total":    j.total,
		"fileName": j.fileName,
		"error":    j.errMsg,
		"size":     j.size,
	}
}

func (j *exportJob) removeFile() {
	j.mu.Lock()
	path := j.path
	j.path = ""
	j.mu.Unlock()
	if path != "" {
		_ = os.Remove(path)
	}
}

func (app *ReactAppWrapper) startExportJob(c *gin.Context) {
	doc, _, err := app.loadExportDocument(c, true)
	if err != nil {
		app.pageError(c, err)
		return
	}
	// Accept optional JSON body as well as query parameters.
	if c.Request.ContentLength > 0 {
		var body struct {
			Format string `json:"format"`
			From   *int   `json:"from"`
			To     *int   `json:"to"`
			Page   *int   `json:"page"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			badReq(c, "invalid export request")
			return
		}
		if body.From != nil || body.To != nil || body.Page != nil {
			from, to := 0, len(doc.Pages)-1
			if body.From != nil {
				from = *body.From - 1
			}
			if body.To != nil {
				to = *body.To - 1
			}
			if body.Page != nil {
				from, to = *body.Page-1, *body.Page-1
			}
			if _, err := doc.ResolveRange(from, to); err != nil {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.Set("export-from", from)
			c.Set("export-to", to)
		}
	}
	rng, ok := app.exportRange(c, len(doc.Pages))
	if !ok {
		return
	}
	if v, exists := c.Get("export-from"); exists {
		rng = docexport.Range{From: v.(int), To: c.GetInt("export-to")}
	}
	tmp, err := os.CreateTemp("", "rmfakecloud-export-*.pdf")
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not prepare the export"})
		return
	}
	path := tmp.Name()
	ctx, cancel := context.WithCancel(context.Background())
	job := &exportJob{
		id:       uuid.NewString(),
		uid:      userID(c),
		state:    "running",
		total:    rng.To - rng.From + 1,
		fileName: exportFilename(doc.Name, "pdf"),
		path:     path,
		cancel:   cancel,
		created:  time.Now(),
	}
	app.exportJobs.mu.Lock()
	app.exportJobs.jobs[job.id] = job
	app.exportJobs.mu.Unlock()

	go func() {
		progress := func(done, total int) {
			job.mu.Lock()
			job.done = done
			job.total = total
			job.mu.Unlock()
		}
		err := doc.RenderPDF(ctx, rng, tmp, progress)
		if err != nil {
			tmp.Close()
			_ = os.Remove(path)
			job.mu.Lock()
			job.path = ""
			if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
				job.state = "cancelled"
			} else {
				job.state = "error"
				job.errMsg = friendlyExportError(err)
				log.Error("pdf export job: ", err)
			}
			job.mu.Unlock()
			cancel()
			time.AfterFunc(5*time.Minute, func() {
				app.exportJobs.mu.Lock()
				if app.exportJobs.jobs[job.id] == job {
					delete(app.exportJobs.jobs, job.id)
				}
				app.exportJobs.mu.Unlock()
				job.removeFile()
			})
			return
		}
		info, _ := tmp.Stat()
		if err := tmp.Close(); err != nil {
			_ = os.Remove(path)
			job.mu.Lock()
			job.path = ""
			job.state = "error"
			job.errMsg = "Could not finish the export"
			job.mu.Unlock()
			cancel()
			return
		}
		job.mu.Lock()
		job.state = "done"
		job.done = job.total
		if info != nil {
			job.size = info.Size()
		}
		job.mu.Unlock()
		cancel()
		time.AfterFunc(5*time.Minute, func() {
			app.exportJobs.mu.Lock()
			if app.exportJobs.jobs[job.id] == job {
				delete(app.exportJobs.jobs, job.id)
			}
			app.exportJobs.mu.Unlock()
			job.removeFile()
		})
	}()
	c.JSON(http.StatusAccepted, job.snapshot())
}

func (app *ReactAppWrapper) getExportJob(c *gin.Context) {
	id := c.Param("jobid")
	app.exportJobs.mu.Lock()
	job := app.exportJobs.jobs[id]
	app.exportJobs.mu.Unlock()
	if job == nil || job.uid != userID(c) {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "Export not found"})
		return
	}
	c.JSON(http.StatusOK, job.snapshot())
}

func (app *ReactAppWrapper) getExportJobFile(c *gin.Context) {
	id := c.Param("jobid")
	app.exportJobs.mu.Lock()
	job := app.exportJobs.jobs[id]
	app.exportJobs.mu.Unlock()
	if job == nil || job.uid != userID(c) {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "Export not found"})
		return
	}
	job.mu.Lock()
	state := job.state
	path := job.path
	fileName := job.fileName
	size := job.size
	errMsg := job.errMsg
	job.mu.Unlock()
	if state == "error" {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": errMsg})
		return
	}
	if state == "cancelled" {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "Export was cancelled"})
		return
	}
	if state != "done" || path == "" {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "Export is not ready"})
		return
	}
	defer func() {
		app.exportJobs.mu.Lock()
		delete(app.exportJobs.jobs, id)
		app.exportJobs.mu.Unlock()
		job.removeFile()
	}()
	c.Header("Content-Disposition", exportContentDisposition(fileName))
	c.Header("Content-Type", "application/pdf")
	c.Header("Cache-Control", "no-store")
	if size > 0 {
		c.Header("Content-Length", strconv.FormatInt(size, 10))
	}
	c.File(path)
}

func (app *ReactAppWrapper) cancelExportJob(c *gin.Context) {
	id := c.Param("jobid")
	app.exportJobs.mu.Lock()
	job := app.exportJobs.jobs[id]
	app.exportJobs.mu.Unlock()
	if job == nil || job.uid != userID(c) {
		c.Status(http.StatusNoContent)
		return
	}
	app.exportJobs.mu.Lock()
	delete(app.exportJobs.jobs, id)
	app.exportJobs.mu.Unlock()
	job.mu.Lock()
	if job.cancel != nil {
		job.cancel()
	}
	if job.state == "running" {
		job.state = "cancelled"
	}
	job.mu.Unlock()
	job.removeFile()
	c.Status(http.StatusNoContent)
}
