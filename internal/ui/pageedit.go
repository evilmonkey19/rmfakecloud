package ui

import (
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

type pagePlacementBody struct {
	BeforePageID string `json:"beforePageId"`
	AfterPageID  string `json:"afterPageId"`
	Index        *int   `json:"index"`
}

func (b pagePlacementBody) placement() storage.PagePlacement {
	return storage.PagePlacement{
		BeforePageID: strings.TrimSpace(b.BeforePageID),
		AfterPageID:  strings.TrimSpace(b.AfterPageID),
		Index:        b.Index,
	}
}

type addPagesBody struct {
	pagePlacementBody
	Mode         string `json:"mode"`
	SourcePageID string `json:"sourcePageId"`
	Template     string `json:"template"`
}

type movePagesBody struct {
	PageIDs []string `json:"pageIds"`
	pagePlacementBody
}

type pageIDsBody struct {
	PageIDs []string `json:"pageIds"`
}

type pageTagsBody struct {
	PageIDs []string `json:"pageIds"`
	Add     []string `json:"add"`
	Remove  []string `json:"remove"`
}

type transferPagesBody struct {
	PageIDs     []string `json:"pageIds"`
	TargetDocID string   `json:"targetDocId"`
	Mode        string   `json:"mode"`
	pagePlacementBody
}

func writePageOpError(c *gin.Context, err error) {
	msg := err.Error()
	if strings.Contains(msg, "not found") || strings.Contains(msg, "not a document") || strings.Contains(msg, "missing document") {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": msg})
}

func (app *ReactAppWrapper) requireBlobHandler(c *gin.Context) bool {
	if app.blobHandler == nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "storage unavailable"})
		return false
	}
	return true
}

func (app *ReactAppWrapper) addDocumentPages(c *gin.Context) {
	if !app.requireBlobHandler(c) {
		return
	}
	var body addPagesBody
	if err := c.ShouldBindJSON(&body); err != nil {
		badReq(c, "invalid request")
		return
	}
	uid := userID(c)
	docid := common.ParamS(docIDParam, c)
	created, err := app.blobHandler.AddBlobPages(uid, docid, storage.AddPagesOptions{
		Placement:    body.placement(),
		Mode:         body.Mode,
		SourcePageID: strings.TrimSpace(body.SourcePageID),
		Template:     body.Template,
	})
	if err != nil {
		writePageOpError(c, err)
		return
	}
	app.getBackend(c).Sync(uid)
	c.JSON(http.StatusOK, gin.H{"pageIds": created})
}

func (app *ReactAppWrapper) moveDocumentPages(c *gin.Context) {
	if !app.requireBlobHandler(c) {
		return
	}
	var body movePagesBody
	if err := c.ShouldBindJSON(&body); err != nil {
		badReq(c, "invalid request")
		return
	}
	uid := userID(c)
	docid := common.ParamS(docIDParam, c)
	if err := app.blobHandler.MoveBlobPages(uid, docid, body.PageIDs, body.placement()); err != nil {
		writePageOpError(c, err)
		return
	}
	app.getBackend(c).Sync(uid)
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) duplicateDocumentPages(c *gin.Context) {
	if !app.requireBlobHandler(c) {
		return
	}
	var body pageIDsBody
	if err := c.ShouldBindJSON(&body); err != nil {
		badReq(c, "invalid request")
		return
	}
	uid := userID(c)
	docid := common.ParamS(docIDParam, c)
	created, err := app.blobHandler.DuplicateBlobPages(uid, docid, body.PageIDs)
	if err != nil {
		writePageOpError(c, err)
		return
	}
	app.getBackend(c).Sync(uid)
	c.JSON(http.StatusOK, gin.H{"pageIds": created})
}

func (app *ReactAppWrapper) deleteDocumentPages(c *gin.Context) {
	if !app.requireBlobHandler(c) {
		return
	}
	var body pageIDsBody
	if err := c.ShouldBindJSON(&body); err != nil {
		badReq(c, "invalid request")
		return
	}
	uid := userID(c)
	docid := common.ParamS(docIDParam, c)
	if err := app.blobHandler.DeleteBlobPages(uid, docid, body.PageIDs); err != nil {
		writePageOpError(c, err)
		return
	}
	app.getBackend(c).Sync(uid)
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) tagDocumentPages(c *gin.Context) {
	if !app.requireBlobHandler(c) {
		return
	}
	var body pageTagsBody
	if err := c.ShouldBindJSON(&body); err != nil {
		badReq(c, "invalid request")
		return
	}
	uid := userID(c)
	docid := common.ParamS(docIDParam, c)
	if err := app.blobHandler.UpdateBlobPageTags(uid, docid, body.PageIDs, body.Add, body.Remove); err != nil {
		writePageOpError(c, err)
		return
	}
	app.getBackend(c).Sync(uid)
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) transferDocumentPages(c *gin.Context) {
	if !app.requireBlobHandler(c) {
		return
	}
	var body transferPagesBody
	if err := c.ShouldBindJSON(&body); err != nil {
		badReq(c, "invalid request")
		return
	}
	if strings.TrimSpace(body.TargetDocID) == "" {
		badReq(c, "target document is required")
		return
	}
	uid := userID(c)
	docid := common.ParamS(docIDParam, c)
	created, err := app.blobHandler.TransferBlobPages(uid, docid, strings.TrimSpace(body.TargetDocID), body.PageIDs, storage.TransferPagesOptions{
		Placement: body.placement(),
		Mode:      body.Mode,
	})
	if err != nil {
		writePageOpError(c, err)
		return
	}
	app.getBackend(c).Sync(uid)
	c.JSON(http.StatusOK, gin.H{"pageIds": created})
}

func (app *ReactAppWrapper) exportDocumentPages(c *gin.Context) {
	if !app.requireBlobHandler(c) {
		return
	}
	format := strings.ToLower(strings.TrimSpace(c.DefaultQuery("type", "rmdoc")))
	if format != "rmdoc" {
		badReq(c, "unsupported export format")
		return
	}
	uid := userID(c)
	docid := common.ParamS(docIDParam, c)
	pageIDs := make([]string, 0)
	if raw := c.QueryArray("pages"); len(raw) > 0 {
		for _, value := range raw {
			for _, id := range strings.Split(value, ",") {
				id = strings.TrimSpace(id)
				if id != "" {
					pageIDs = append(pageIDs, id)
				}
			}
		}
	}
	reader, err := app.blobHandler.ExportBlobPagesRmDoc(uid, docid, pageIDs)
	if err != nil {
		log.Error("export pages: ", err)
		writePageOpError(c, err)
		return
	}
	defer reader.Close()
	name := docid
	if tree, treeErr := app.blobHandler.GetCachedTree(uid); treeErr == nil {
		if doc, docErr := tree.FindDoc(docid); docErr == nil && doc.DocumentName != "" {
			name = doc.DocumentName
		}
	}
	filename := name + storage.RmDocFileExt
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	c.Status(http.StatusOK)
	if _, err := io.Copy(c.Writer, reader); err != nil {
		log.Error("write export pages: ", err)
	}
}
