package ui

import (
	"errors"
	"net/http"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/rm6"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

type apiTextRun struct {
	Text   string `json:"text"`
	Bold   bool   `json:"bold,omitempty"`
	Italic bool   `json:"italic,omitempty"`
}

type apiTextParagraph struct {
	Style rm6.ParagraphStyle `json:"style"`
	Runs  []apiTextRun       `json:"runs"`
}

type apiPageText struct {
	Hash       string             `json:"hash"`
	Editable   bool               `json:"editable"`
	PosX       float64            `json:"posX"`
	PosY       float64            `json:"posY"`
	Width      float32            `json:"width"`
	Paragraphs []apiTextParagraph `json:"paragraphs"`
}

func toAPIParagraphs(paras []rm6.EditParagraph) []apiTextParagraph {
	out := make([]apiTextParagraph, 0, len(paras))
	for _, p := range paras {
		ap := apiTextParagraph{Style: p.Style, Runs: make([]apiTextRun, 0, len(p.Runs))}
		for _, r := range p.Runs {
			ap.Runs = append(ap.Runs, apiTextRun{Text: r.Text, Bold: r.Bold, Italic: r.Italic})
		}
		out = append(out, ap)
	}
	return out
}

func (app *ReactAppWrapper) getPageText(c *gin.Context) {
	ctx, err := app.loadPageContext(c)
	if err != nil {
		app.pageError(c, err)
		return
	}
	pageID := strings.TrimSuffix(c.Param("pageid"), ".svg")
	page, ok := ctx.content.PageByID(pageID)
	if !ok {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "page not found"})
		return
	}
	resp := apiPageText{
		Editable:   !isPDFLike(ctx.content.FileType),
		PosX:       -468,
		PosY:       234,
		Width:      936,
		Paragraphs: toAPIParagraphs([]rm6.EditParagraph{{Style: rm6.ParagraphPlain}}),
	}
	entry := app.findRMEntry(ctx.doc, ctx.docid, page.ID, page.Index)
	if entry != nil && entry.Size > 0 {
		resp.Hash = entry.Hash
		data, err := app.readBlob(ctx.uid, entry.Hash)
		if err != nil {
			app.pageError(c, err)
			return
		}
		if len(data) > 0 {
			ver, err := rm6.ParseHeaderVersion(data)
			if err != nil {
				log.Warn("page text: bad header ", ctx.docid, "/", pageID, ": ", err)
				resp.Editable = false
			} else if ver != 6 {
				resp.Editable = false
			} else {
				doc, err := rm6.Parse(data)
				if err != nil {
					app.pageError(c, err)
					return
				}
				scene := doc.Scene()
				if scene.RootText != nil {
					resp.PosX = scene.RootText.Value.PosX
					resp.PosY = scene.RootText.Value.PosY
					if scene.RootText.Value.Width > 0 {
						resp.Width = scene.RootText.Value.Width
					}
					resp.Paragraphs = toAPIParagraphs(scene.RootText.Value.EditParagraphs())
				}
			}
		}
	} else if isPDFLike(ctx.content.FileType) {
		resp.Editable = false
	}
	c.Header("Cache-Control", "private, no-cache")
	c.JSON(http.StatusOK, resp)
}

type savePageTextRequest struct {
	ExpectedHash string              `json:"expectedHash"`
	Paragraphs   []rm6.EditParagraph `json:"paragraphs"`
}

func (app *ReactAppWrapper) savePageText(c *gin.Context) {
	ctx, err := app.loadPageContext(c)
	if err != nil {
		app.pageError(c, err)
		return
	}
	pageID := c.Param("pageid")
	if _, ok := ctx.content.PageByID(pageID); !ok {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "page not found"})
		return
	}
	if app.blobHandler == nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "blob storage unavailable"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
	var req savePageTextRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Invalid text data"})
		return
	}
	hash, err := app.blobHandler.SaveBlobPageText(ctx.uid, ctx.docid, pageID, req.ExpectedHash, req.Paragraphs)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrPageConflict):
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{
				"error":    "This page has changed on the server. Reload to see the latest version.",
				"conflict": true,
				"hash":     hash,
			})
		case errors.Is(err, storage.ErrPageNotV6):
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Typed text is only available on v6 pages."})
		default:
			log.Error("save page text: ", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not save text."})
		}
		return
	}
	app.getBackend(c).Sync(ctx.uid)
	c.JSON(http.StatusOK, gin.H{"hash": hash})
}
