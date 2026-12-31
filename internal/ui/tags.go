package ui

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type tagsPayload struct {
	Tags []string `json:"tags"`
}

type renameTagPayload struct {
	Name string `json:"name"`
}

func (app *ReactAppWrapper) setDocumentTags(c *gin.Context) {
	var payload tagsPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		badReq(c, err.Error())
		return
	}
	uid := userID(c)
	docID := c.Param(docIDParam)
	backend := app.getBackend(c)
	if err := backend.SetDocumentTags(uid, docID, payload.Tags); err != nil {
		badReq(c, err.Error())
		return
	}
	backend.Sync(uid)
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) setPageTags(c *gin.Context) {
	var payload tagsPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		badReq(c, err.Error())
		return
	}
	uid := userID(c)
	docID := c.Param(docIDParam)
	pageID := c.Param("pageid")
	backend := app.getBackend(c)
	if err := backend.SetPageTags(uid, docID, pageID, payload.Tags); err != nil {
		badReq(c, err.Error())
		return
	}
	backend.Sync(uid)
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) renameTag(c *gin.Context) {
	var payload renameTagPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		badReq(c, err.Error())
		return
	}
	oldName := strings.TrimSpace(c.Param("name"))
	newName := strings.TrimSpace(payload.Name)
	if oldName == "" || newName == "" {
		badReq(c, "tag name is required")
		return
	}
	uid := userID(c)
	backend := app.getBackend(c)
	if err := backend.RenameTag(uid, oldName, newName); err != nil {
		badReq(c, err.Error())
		return
	}
	backend.Sync(uid)
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) deleteTag(c *gin.Context) {
	name := strings.TrimSpace(c.Param("name"))
	if name == "" {
		badReq(c, "tag name is required")
		return
	}
	uid := userID(c)
	backend := app.getBackend(c)
	if err := backend.DeleteTag(uid, name); err != nil {
		badReq(c, err.Error())
		return
	}
	backend.Sync(uid)
	c.Status(http.StatusOK)
}
