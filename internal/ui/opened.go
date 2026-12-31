package ui

import (
	"net/http"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

type openedRequest struct {
	Page int `json:"page"`
}

// updateDocumentOpened stores lastOpened/lastOpenedPage like the tablet does.
// The page is zero based, matching the .metadata field and .content page order.
func (app *ReactAppWrapper) updateDocumentOpened(c *gin.Context) {
	var req openedRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Page < 0 {
		badReq(c, "invalid page")
		return
	}
	uid := userID(c)
	docid := common.ParamS(docIDParam, c)
	if docid == "" {
		badReq(c, "missing document id")
		return
	}
	if app.blobHandler == nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "storage unavailable"})
		return
	}
	if err := app.blobHandler.UpdateBlobDocumentProgress(uid, docid, req.Page); err != nil {
		msg := err.Error()
		if strings.Contains(msg, "not found") || strings.Contains(msg, "not a document") {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		log.Error("update opened: ", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "could not save page"})
		return
	}
	app.getBackend(c).Sync(uid)
	c.Status(http.StatusNoContent)
}
