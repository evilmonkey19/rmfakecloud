package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/integrations"
	"github.com/ddvk/rmfakecloud/internal/model"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
	"github.com/ddvk/rmfakecloud/internal/ui/viewmodel"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
	"github.com/google/uuid"
	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

const (
	userIDContextKey    = "userID"
	browserIDContextKey = "browserID"
	isSync15Key         = "sync15"
	docIDParam          = "docid"
	intIDParam          = "intid"
	uiLogger            = "[ui] "
	ui10                = " [10] "
	useridParam         = "userid"
	cookieName          = ".Authrmfakecloud"
)

func userID(c *gin.Context) string {
	//TODO: suppress the warning
	//codeql[go/path-injection]
	return c.GetString(userIDContextKey)
}

func (app *ReactAppWrapper) register(c *gin.Context) {

	if !app.cfg.RegistrationOpen {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}

	client := c.ClientIP()
	log.Info(client)

	if client != "localhost" &&
		client != "::1" &&
		client != "127.0.0.1" {
		c.AbortWithStatusJSON(http.StatusForbidden, viewmodel.NewErrorResponse("Registrations are closed"))
		return
	}

	var form viewmodel.LoginForm
	if err := c.ShouldBindJSON(&form); err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}

	// Check this user doesn't already exist
	_, err := app.userStorer.GetUser(form.Email)
	if err == nil {
		badReq(c, "already taken")
		return
	}

	user, err := model.NewUser(form.Email, form.Password)
	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}

	err = app.userStorer.RegisterUser(user)
	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}

	c.JSON(http.StatusOK, user)
}

func (app *ReactAppWrapper) login(c *gin.Context) {
	var form viewmodel.LoginForm
	if err := c.ShouldBindJSON(&form); err != nil {
		log.Error(uiLogger, err)
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	// not really thread safe
	if app.cfg.CreateFirstUser {
		log.Info("Creating an admin user")
		user, err := model.NewUser(form.Email, form.Password)
		if err != nil {
			log.Error("[login]", err)
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		user.IsAdmin = true
		err = app.userStorer.RegisterUser(user)
		if err != nil {
			log.Error("[login] Register ", err)
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		app.cfg.CreateFirstUser = false
	}

	// Try to find the user
	user, err := app.userStorer.GetUser(form.Email)
	if err != nil {
		log.Error(uiLogger, err, " cannot load user, login failed ip: ", c.ClientIP())
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	if ok, err := user.CheckPassword(form.Password); err != nil || !ok {
		if err != nil {
			log.Error(err)
		} else if !ok {
			log.Warn(uiLogger, "wrong password for: ", form.Email, ", login failed ip: ", c.ClientIP())
		}
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	scopes := ""
	if user.Sync15 {
		scopes = isSync15Key
	}
	expiresAfter := 24 * time.Hour
	expires := time.Now().Add(expiresAfter)
	claims := &WebUserClaims{
		UserID:    user.ID,
		BrowserID: uuid.NewString(),
		Email:     user.Email,
		Scopes:    scopes,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expires),
			Issuer:    "rmFake WEB",
			Audience:  []string{WebUsage},
		},
	}
	if user.IsAdmin {
		claims.Roles = []string{AdminRole}
	} else {
		claims.Roles = []string{"User"}
	}

	tokenString, err := common.SignClaims(claims, app.cfg.JWTSecretKey)

	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	log.Debug("cookie expires after: ", expiresAfter)
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(cookieName, tokenString, int(expiresAfter.Seconds()), "/", "", app.cfg.HTTPSCookie, true)

	c.String(http.StatusOK, tokenString)
}

func (app *ReactAppWrapper) changePassword(c *gin.Context) {
	var req viewmodel.ResetPasswordForm

	if err := c.ShouldBindJSON(&req); err != nil {
		log.Error(err)
		badReq(c, err.Error())
		return
	}

	user, err := app.userStorer.GetUser(req.UserID)

	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}

	uid := userID(c)

	if user.ID != uid {
		log.Error("Trying to change password for a different user.")
		c.AbortWithStatusJSON(http.StatusBadRequest, viewmodel.NewErrorResponse("cant do that"))
		return
	}

	ok, err := user.CheckPassword(req.CurrentPassword)
	if !ok {
		if err != nil {
			log.Error(err)
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, viewmodel.NewErrorResponse("Invalid email or password"))
		return
	}

	if req.NewPassword != "" {
		user.SetPassword(req.NewPassword)
	}

	err = app.userStorer.UpdateUser(user)

	if err != nil {
		log.Error("error updating user", err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}

	c.JSON(http.StatusOK, user)
}

// serverInfo exposes the minimal public instance state needed by the login page.
func (app *ReactAppWrapper) serverInfo(c *gin.Context) {
	users, err := app.userStorer.GetUsers()
	if err != nil {
		log.Error(uiLogger, "unable to list users: ", err)
	}
	hasUsers := err == nil && len(users) > 0
	c.JSON(http.StatusOK, gin.H{
		"hasUsers":         hasUsers,
		"firstUser":        !hasUsers,
		"registrationOpen": app.cfg.RegistrationOpen,
	})
}

// connectCode creates a one-time device code and returns its server-side expiry.
func (app *ReactAppWrapper) connectCode(c *gin.Context) {
	uid := userID(c)

	user, err := app.userStorer.GetUser(uid)
	if err != nil {
		log.Error("Unable to find user: ", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse(err.Error()))
		return
	}

	validity := app.codeConnector.CodeValidity()
	code, err := app.codeConnector.NewCode(user.ID)
	if err != nil {
		log.Error("Unable to generate new device code: ", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse("Unable to generate new code"))
		return
	}

	expires := time.Now().Add(validity).UTC()
	c.JSON(http.StatusOK, gin.H{
		"code":      code,
		"expiresAt": expires.Format(time.RFC3339Nano),
	})
}

func (app *ReactAppWrapper) newCode(c *gin.Context) {
	uid := userID(c)

	user, err := app.userStorer.GetUser(uid)
	if err != nil {
		log.Error("Unable to find user: ", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse(err.Error()))
		return
	}

	code, err := app.codeConnector.NewCode(user.ID)
	if err != nil {
		log.Error("Unable to generate new device code: ", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse("Unable to generate new code"))
		return
	}

	c.JSON(http.StatusOK, code)
}

func (app *ReactAppWrapper) getBackend(c *gin.Context) backend {
	s, ok := c.Get(backendVersionKey)
	if !ok {
		panic("key not set")
	}
	backend, ok := app.backends[s.(common.SyncVersion)]
	if !ok {
		panic("backend not found")
	}
	return backend
}

func (app *ReactAppWrapper) listDocuments(c *gin.Context) {
	uid := userID(c)

	var tree *viewmodel.DocumentTree

	backend := app.getBackend(c)
	tree, err := backend.GetDocumentTree(uid)
	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, tree)
}
func (app *ReactAppWrapper) getDocument(c *gin.Context) {
	uid := userID(c)
	docid := common.ParamS(docIDParam, c)

	exportType := c.DefaultQuery("type", "pdf")
	var exportOption storage.ExportOption = 0

	log.Info("exporting ", docid, " as ", exportType)
	backend := app.getBackend(c)

	reader, err := backend.Export(uid, docid, exportType, exportOption)
	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}

	defer reader.Close()

	name := docid
	if app.blobHandler != nil {
		if tree, treeErr := app.blobHandler.GetCachedTree(uid); treeErr == nil {
			if d, findErr := tree.FindDoc(docid); findErr == nil {
				if n := strings.TrimSpace(d.MetadataFile.DocumentName); n != "" {
					name = n
				}
			}
		}
	}
	ext := "pdf"
	contentType := "application/pdf"
	if exportType == "rmdoc" {
		ext = "rmdoc"
		contentType = "application/zip"
	}
	c.Header("Content-Disposition", exportContentDisposition(exportFilename(name, ext)))
	c.DataFromReader(http.StatusOK, -1, contentType, reader, nil)
}

func (app *ReactAppWrapper) getDocumentMetadata(c *gin.Context) {
	uid := userID(c)
	docid := common.ParamS(docIDParam, c)
	// if err != nil {
	// 	log.Error(err)
	// 	c.AbortWithStatus(http.StatusInternalServerError)
	// 	return
	// }
	log.Info(uid, docid)
	c.JSON(http.StatusOK, "TODO")

}

// move rename
func (app *ReactAppWrapper) updateDocument(c *gin.Context) {
	upd := viewmodel.UpdateDoc{}
	if err := c.ShouldBindJSON(&upd); err != nil {
		log.Error(err)
		badReq(c, err.Error())
		return
	}
	backend := app.getBackend(c)
	uid := userID(c)
	log.Info(uiLogger, ui10, "updatedoc")
	err := backend.UpdateDocument(uid, upd.DocumentID, upd.Name, upd.ParentID)
	if err != nil {
		badReq(c, err.Error())
		return
	}

	c.Status(http.StatusOK)
}
func (app *ReactAppWrapper) deleteDocument(c *gin.Context) {
	uid := userID(c)
	docid := c.Param("docid")
	backend := app.getBackend(c)

	err := backend.DeleteDocument(uid, docid)
	if err != nil {
		badReq(c, err.Error())
		return
	}
	backend.Sync(uid)
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) trashDocument(c *gin.Context) {
	uid := userID(c)
	docid := c.Param("docid")
	backend := app.getBackend(c)

	if err := backend.TrashDocument(uid, docid); err != nil {
		badReq(c, err.Error())
		return
	}
	backend.Sync(uid)
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) restoreDocument(c *gin.Context) {
	uid := userID(c)
	docid := c.Param("docid")
	backend := app.getBackend(c)

	if err := backend.RestoreDocument(uid, docid); err != nil {
		badReq(c, err.Error())
		return
	}
	backend.Sync(uid)
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) emptyTrash(c *gin.Context) {
	uid := userID(c)
	backend := app.getBackend(c)

	if err := backend.EmptyTrash(uid); err != nil {
		badReq(c, err.Error())
		return
	}
	backend.Sync(uid)
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) moveDocuments(c *gin.Context) {
	upd := viewmodel.MoveDocs{}
	if err := c.ShouldBindJSON(&upd); err != nil {
		badReq(c, err.Error())
		return
	}
	if len(upd.DocumentIDs) == 0 {
		badReq(c, "no documents selected")
		return
	}
	backend := app.getBackend(c)
	if err := backend.MoveDocuments(userID(c), upd.DocumentIDs, upd.ParentID); err != nil {
		badReq(c, err.Error())
		return
	}
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) favoriteDocuments(c *gin.Context) {
	upd := viewmodel.FavoriteDocs{}
	if err := c.ShouldBindJSON(&upd); err != nil {
		badReq(c, err.Error())
		return
	}
	if len(upd.DocumentIDs) == 0 {
		badReq(c, "no documents selected")
		return
	}
	backend := app.getBackend(c)
	if err := backend.SetDocumentsPinned(userID(c), upd.DocumentIDs, upd.Pinned); err != nil {
		badReq(c, err.Error())
		return
	}
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) tagDocuments(c *gin.Context) {
	upd := viewmodel.TagDocs{}
	if err := c.ShouldBindJSON(&upd); err != nil {
		badReq(c, err.Error())
		return
	}
	if len(upd.DocumentIDs) == 0 {
		badReq(c, "no documents selected")
		return
	}
	backend := app.getBackend(c)
	if err := backend.UpdateDocumentTags(userID(c), upd.DocumentIDs, upd.Add, upd.Remove); err != nil {
		badReq(c, err.Error())
		return
	}
	c.Status(http.StatusOK)
}

func (app *ReactAppWrapper) duplicateDocuments(c *gin.Context) {
	upd := viewmodel.DuplicateDocs{}
	if err := c.ShouldBindJSON(&upd); err != nil {
		badReq(c, err.Error())
		return
	}
	if len(upd.DocumentIDs) == 0 {
		badReq(c, "no documents selected")
		return
	}
	backend := app.getBackend(c)
	created, err := backend.DuplicateDocuments(userID(c), upd.DocumentIDs)
	if err != nil {
		badReq(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"documentIds": created})
}

func (app *ReactAppWrapper) createFolder(c *gin.Context) {
	upd := viewmodel.NewFolder{}
	if err := c.ShouldBindJSON(&upd); err != nil {
		log.Error(err)
		badReq(c, err.Error())
		return
	}
	uid := userID(c)

	backend := app.getBackend(c)

	doc, err := backend.CreateFolderWithTags(uid, upd.Name, upd.ParentID, upd.Tags)
	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	backend.Sync(uid)
	c.JSON(http.StatusOK, doc)
}

func (app *ReactAppWrapper) createNotebook(c *gin.Context) {
	req := viewmodel.NewNotebook{}
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Error(err)
		badReq(c, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		badReq(c, "name is required")
		return
	}
	backend := app.getBackend(c)
	doc, err := backend.CreateNotebook(userID(c), req.Name, req.ParentID)
	if err != nil {
		log.Error(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse("Could not create notebook"))
		return
	}
	backend.Sync(userID(c))
	c.JSON(http.StatusOK, gin.H{
		"id":        doc.ID,
		"name":      doc.Name,
		"parent":    doc.Parent,
		"type":      "notebook",
		"page":      1,
		"pageCount": 1,
	})
}

func (app *ReactAppWrapper) createQuickSheet(c *gin.Context) {
	backend := app.getBackend(c)
	doc, page, pageCount, err := backend.CreateQuickSheet(userID(c))
	if err != nil {
		log.Error(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse("Could not create quick sheet"))
		return
	}
	backend.Sync(userID(c))
	c.JSON(http.StatusOK, gin.H{
		"id":        doc.ID,
		"name":      doc.Name,
		"parent":    doc.Parent,
		"type":      "notebook",
		"page":      page,
		"pageCount": pageCount,
	})
}

func (app *ReactAppWrapper) createDocument(c *gin.Context) {
	uid := userID(c)
	log.Info("uploading documents from: ", uid)

	backend := app.getBackend(c)
	parent := c.Query("parent")
	if parent == "root" {
		parent = ""
	}
	conflict := c.Query("conflict")
	maxSize := int64(0)
	if app.cfg != nil {
		maxSize = app.cfg.MaxUploadSize
	}
	opts := storage.UploadOptions{Conflict: conflict, MaxSize: maxSize}

	reader, err := c.Request.MultipartReader()
	if err != nil {
		log.Error(err)
		badReq(c, "not multiform")
		return
	}
	docs := []*storage.Document{}
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			log.Error(err)
			badReq(c, "invalid form")
			return
		}
		switch part.FormName() {
		case "parent":
			value, readErr := io.ReadAll(io.LimitReader(part, 1024))
			part.Close()
			if readErr == nil {
				parent = strings.TrimSpace(string(value))
				if parent == "root" {
					parent = ""
				}
			}
		case "conflict":
			value, readErr := io.ReadAll(io.LimitReader(part, 64))
			part.Close()
			if readErr == nil {
				conflict = strings.TrimSpace(string(value))
				opts.Conflict = conflict
			}
		case "file":
			filename := part.FileName()
			if filename == "" {
				part.Close()
				continue
			}
			log.Info(uiLogger, fmt.Sprintf("Importing %s into parent %q", filename, parent))
			var doc *storage.Document
			if b15, ok := backend.(*backend15); ok {
				doc, err = b15.CreateDocumentWithOptions(uid, filename, parent, part, opts)
			} else {
				doc, err = backend.CreateDocument(uid, filename, parent, part)
			}
			part.Close()
			if err != nil {
				writeImportError(c, err)
				return
			}
			docs = append(docs, doc)
		default:
			part.Close()
		}
	}
	if len(docs) == 0 {
		badReq(c, "no file")
		return
	}
	backend.Sync(uid)
	c.JSON(http.StatusOK, docs)
}

func writeImportError(c *gin.Context, err error) {
	var existsErr *models.ErrDocumentExists
	switch {
	case errors.As(err, &existsErr):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error": "A file with this name already exists",
			"code":  "exists",
			"docId": existsErr.DocID,
			"name":  existsErr.Name,
		})
	case errors.Is(err, storage.ErrUnsupportedType):
		c.AbortWithStatusJSON(http.StatusUnsupportedMediaType, gin.H{
			"error": "Unsupported file type. PDF, EPUB, JPG, PNG and rmdoc files are supported.",
			"code":  "unsupported",
		})
	case errors.Is(err, storage.ErrFileTooLarge):
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": "File is too large",
			"code":  "too_large",
		})
	case strings.HasPrefix(err.Error(), "cannot read "):
		log.Warn("cannot import upload: ", err)
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
			"code":  "invalid",
		})
	default:
		log.Error(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

func (app *ReactAppWrapper) getAppUsers(c *gin.Context) {
	// Try to find the user
	users, err := app.userStorer.GetUsers()

	if err != nil {
		log.Error(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse("Unable to get users."))
		return
	}

	uilist := make([]viewmodel.User, 0)
	for _, u := range users {
		usr := viewmodel.User{
			ID:        u.ID,
			Email:     u.Email,
			Name:      u.Name,
			CreatedAt: u.CreatedAt,
			IsAdmin:   u.IsAdmin,
		}
		uilist = append(uilist, usr)
	}
	c.JSON(http.StatusOK, uilist)
}

func (app *ReactAppWrapper) getUser(c *gin.Context) {
	uid := c.Param(useridParam)
	log.Info("Requested: ", uid)

	// Try to find the user
	user, err := app.userStorer.GetUser(uid)
	if err != nil {
		log.Error(err)
		badReq(c, err.Error())
		return
	}

	if user == nil {
		c.AbortWithStatusJSON(http.StatusNotFound, "Invalid user")
		return
	}
	if uid != user.ID && !IsAdmin(c) {
		log.Warn("Only admins can query other users")
		c.AbortWithStatusJSON(http.StatusUnauthorized, "")
		return
	}

	vmUser := &viewmodel.User{
		ID:        user.ID,
		Email:     user.Email,
		Name:      user.Name,
		CreatedAt: user.CreatedAt,
	}
	for _, i := range user.Integrations {
		vmUser.Integrations = append(vmUser.Integrations, i.Name)
	}

	c.JSON(http.StatusOK, vmUser)
}

func (app *ReactAppWrapper) updateUser(c *gin.Context) {
	var req viewmodel.User
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	user, err := app.userStorer.GetUser(req.ID)
	if err != nil || user == nil {
		log.Error(err)
		badReq(c, "user not found")
		return
	}
	if req.NewPassword != "" {
		user.SetPassword(req.NewPassword)
	}

	if req.Email != "" {
		user.Email = req.Email
	}

	err = app.userStorer.UpdateUser(user)
	if err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.Status(http.StatusAccepted)
}
func (app *ReactAppWrapper) deleteUser(c *gin.Context) {
	uid := c.Param(useridParam)
	if uid == userID(c) {
		log.Error("can't remove current user ")
		badReq(c, "you cannot delete your own account")
		return
	}
	err := app.userStorer.RemoveUser(uid)
	if err != nil {
		log.Error("can't remove ", err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.Status(http.StatusAccepted)
}

func (app *ReactAppWrapper) createUser(c *gin.Context) {
	var req viewmodel.NewUser
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Error(err)
		badReq(c, err.Error())
		return
	}

	req.ID = strings.TrimSpace(req.ID)
	if strings.TrimSpace(req.Email) == "" {
		badReq(c, "email is required")
		return
	}
	if existing, err := app.userStorer.GetUser(req.ID); err == nil && existing != nil {
		badReq(c, "user already exists")
		return
	}

	user, err := model.NewUser(req.ID, req.NewPassword)
	if err != nil {
		log.Error("can't create ", err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	if user.ID == "" || user.ID != req.ID {
		badReq(c, "user ID may only contain letters, numbers, and . @ _ -")
		return
	}
	user.Email = req.Email

	err = app.userStorer.UpdateUser(user)
	if err != nil {
		log.Error("can't create ", err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.Status(http.StatusCreated)
}

type integrationResponse struct {
	model.IntegrationConfig
	HasPassword    bool `json:"HasPassword"`
	HasAccesstoken bool `json:"HasAccesstoken"`
}

func sanitizeIntegration(int model.IntegrationConfig) integrationResponse {
	view := int
	view.Password = ""
	view.Accesstoken = ""
	return integrationResponse{
		IntegrationConfig: view,
		HasPassword:       int.Password != "",
		HasAccesstoken:    int.Accesstoken != "",
	}
}

var supportedIntegrationProviders = map[string]bool{
	integrations.WebdavProvider:  true,
	integrations.FtpProvider:     true,
	integrations.DropboxProvider: true,
	integrations.LocalfsProvider: true,
	integrations.WebhookProvider: true,
	integrations.IcsProvider:     true,
}

func requireIntegrationURL(field, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return field + " is required"
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return field + " must be a valid http(s) URL"
	}
	return ""
}

func validateIntegration(in *model.IntegrationConfig, requireName bool) string {
	in.Name = strings.TrimSpace(in.Name)
	in.Provider = strings.TrimSpace(in.Provider)
	if requireName && in.Name == "" {
		return "name is required"
	}
	if !supportedIntegrationProviders[in.Provider] {
		return "unsupported provider"
	}
	switch in.Provider {
	case integrations.WebdavProvider:
		if msg := requireIntegrationURL("address", in.Address); msg != "" {
			return msg
		}
	case integrations.FtpProvider:
		if strings.TrimSpace(in.Address) == "" {
			return "address is required"
		}
	case integrations.IcsProvider:
		if msg := requireIntegrationURL("ICS URL", in.Address); msg != "" {
			return msg
		}
	case integrations.WebhookProvider:
		if msg := requireIntegrationURL("endpoint", in.Endpoint); msg != "" {
			return msg
		}
	case integrations.DropboxProvider:
		if strings.TrimSpace(in.Accesstoken) == "" {
			return "access token is required"
		}
	case integrations.LocalfsProvider:
		in.Path = strings.TrimSpace(in.Path)
		if in.Path == "" {
			return "path is required"
		}
	}
	return ""
}

func (app *ReactAppWrapper) listIntegrations(c *gin.Context) {
	uid := userID(c)

	user, err := app.userStorer.GetUser(uid)
	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	result := make([]integrationResponse, 0, len(user.Integrations))
	for _, int := range user.Integrations {
		result = append(result, sanitizeIntegration(int))
	}
	c.JSON(http.StatusOK, result)
}

func warnLocalfsEdition(c *gin.Context, int *model.IntegrationConfig) {
	s, err := yaml.Marshal(gin.H{"integrations": []*model.IntegrationConfig{int}})
	if err != nil {
		log.Error("error updating user", err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.AbortWithStatusJSON(http.StatusForbidden,
		viewmodel.NewErrorResponse("To avoid security issues with local directory integration, you have to manually edit your .userprofile file:\n\n"+string(s)))
}

func (app *ReactAppWrapper) createIntegration(c *gin.Context) {
	int := model.IntegrationConfig{}
	if err := c.ShouldBindJSON(&int); err != nil {
		log.Error(err)
		badReq(c, err.Error())
		return
	}

	if msg := validateIntegration(&int, true); msg != "" {
		badReq(c, msg)
		return
	}

	if int.Provider == integrations.LocalfsProvider {
		int.ID = uuid.NewString()
		warnLocalfsEdition(c, &int)
		return
	}

	uid := userID(c)

	user, err := app.userStorer.GetUser(uid)
	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	int.ID = uuid.NewString()
	user.Integrations = append(user.Integrations, int)

	err = app.userStorer.UpdateUser(user)

	if err != nil {
		log.Error("error updating user", err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}

	c.JSON(http.StatusOK, sanitizeIntegration(int))
}

func (app *ReactAppWrapper) getIntegration(c *gin.Context) {
	uid := userID(c)

	intid := common.ParamS(intIDParam, c)

	user, err := app.userStorer.GetUser(uid)
	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	for _, integration := range user.Integrations {
		if integration.ID == intid {
			c.JSON(http.StatusOK, sanitizeIntegration(integration))
			return
		}
	}

	c.AbortWithStatus(http.StatusNotFound)
}

func (app *ReactAppWrapper) updateIntegration(c *gin.Context) {
	int := model.IntegrationConfig{}
	if err := c.ShouldBindJSON(&int); err != nil {
		log.Error(err)
		badReq(c, err.Error())
		return
	}

	uid := userID(c)

	intid := common.ParamS(intIDParam, c)

	user, err := app.userStorer.GetUser(uid)
	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	for idx, existing := range user.Integrations {
		if existing.ID != intid {
			continue
		}
		int.ID = existing.ID
		if int.Provider == integrations.LocalfsProvider {
			warnLocalfsEdition(c, &int)
			return
		}
		if strings.TrimSpace(int.Password) == "" && existing.Provider == int.Provider {
			int.Password = existing.Password
		}
		if strings.TrimSpace(int.Accesstoken) == "" && existing.Provider == int.Provider {
			int.Accesstoken = existing.Accesstoken
		}
		if msg := validateIntegration(&int, true); msg != "" {
			badReq(c, msg)
			return
		}
		user.Integrations[idx] = int

		err = app.userStorer.UpdateUser(user)

		if err != nil {
			log.Error("error updating user", err)
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}

		c.JSON(http.StatusOK, sanitizeIntegration(int))
		return
	}

	c.AbortWithStatus(http.StatusNotFound)
}

func (app *ReactAppWrapper) testIntegration(c *gin.Context) {
	cfg := model.IntegrationConfig{}
	if err := c.ShouldBindJSON(&cfg); err != nil {
		log.Error(err)
		badReq(c, err.Error())
		return
	}

	if cfg.ID != "" {
		if user, err := app.userStorer.GetUser(userID(c)); err == nil {
			for _, existing := range user.Integrations {
				if existing.ID != cfg.ID {
					continue
				}
				if cfg.Provider == "" {
					cfg.Provider = existing.Provider
				}
				if cfg.Name == "" {
					cfg.Name = existing.Name
				}
				if cfg.Username == "" {
					cfg.Username = existing.Username
				}
				if cfg.Password == "" {
					cfg.Password = existing.Password
				}
				if cfg.Address == "" {
					cfg.Address = existing.Address
				}
				if cfg.Accesstoken == "" {
					cfg.Accesstoken = existing.Accesstoken
				}
				if cfg.Path == "" {
					cfg.Path = existing.Path
				}
				if cfg.Endpoint == "" {
					cfg.Endpoint = existing.Endpoint
				}
				break
			}
		}
	}

	if msg := validateIntegration(&cfg, false); msg != "" {
		badReq(c, msg)
		return
	}

	start := time.Now()
	if err := integrations.TestConnection(cfg); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "latencyMs": time.Since(start).Milliseconds()})
}

func (app *ReactAppWrapper) deleteIntegration(c *gin.Context) {
	uid := userID(c)

	intid := common.ParamS(intIDParam, c)

	user, err := app.userStorer.GetUser(uid)
	if err != nil {
		log.Error(err)
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	for idx, integration := range user.Integrations {
		if integration.ID == intid {
			user.Integrations = append(user.Integrations[:idx], user.Integrations[idx+1:]...)

			err = app.userStorer.UpdateUser(user)

			if err != nil {
				log.Error("error updating user", err)
				c.AbortWithStatus(http.StatusInternalServerError)
				return
			}

			c.Status(http.StatusAccepted)
			return
		}
	}

	c.AbortWithStatus(http.StatusNotFound)
}

func (app *ReactAppWrapper) exploreIntegration(c *gin.Context) {
	uid := userID(c)

	integrationID := common.ParamS(intIDParam, c)

	integrationProvider, err := integrations.GetStorageIntegrationProvider(app.userStorer, uid, integrationID)
	if err != nil {
		log.Error(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse(err.Error()))
		return
	}

	folder := common.ParamS("path", c)
	if folder == "" {
		folder = "root"
	}

	response, err := integrationProvider.List(folder, 2)
	if err != nil {
		log.Error(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse(err.Error()))
		return
	}

	c.JSON(http.StatusOK, response)
}

func (app *ReactAppWrapper) getMetadataIntegration(c *gin.Context) {
	uid := userID(c)

	integrationID := common.ParamS(intIDParam, c)

	integrationProvider, err := integrations.GetStorageIntegrationProvider(app.userStorer, uid, integrationID)
	if err != nil {
		log.Error(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse(err.Error()))
		return
	}

	fileid := common.ParamS("path", c)

	response, err := integrationProvider.GetMetadata(fileid)
	if err != nil {
		log.Error(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse(err.Error()))
		return
	}

	c.JSON(http.StatusOK, response)
}

func (app *ReactAppWrapper) downloadThroughIntegration(c *gin.Context) {
	uid := userID(c)

	integrationID := common.ParamS(intIDParam, c)

	integrationProvider, err := integrations.GetStorageIntegrationProvider(app.userStorer, uid, integrationID)
	if err != nil {
		log.Error(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse(err.Error()))
		return
	}

	fileid := common.ParamS("path", c)

	var filename, contentType string
	if meta, metaErr := integrationProvider.GetMetadata(fileid); metaErr == nil && meta != nil {
		filename = meta.Name
		contentType = meta.SourceFileType
	}

	response, size, err := integrationProvider.Download(fileid)
	if err != nil {
		log.Error(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, viewmodel.NewErrorResponse(err.Error()))
		return
	}

	defer response.Close()

	if filename != "" {
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	}
	if contentType != "" {
		c.Header("Content-Type", contentType)
	}
	c.DataFromReader(http.StatusOK, size, contentType, response, nil)
}

// screenshareActive reports whether the user has an active share room without treating
// "no share" as an HTTP error; the web app polls it to offer Accept / Decline everywhere.
func (app *ReactAppWrapper) screenshareActive(c *gin.Context) {
	uid := userID(c)

	roomID := app.roomManager.FindActiveRoom(uid)
	room := app.roomManager.GetRoom(roomID)
	if room == nil {
		c.JSON(http.StatusOK, gin.H{"active": false})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"active":  true,
		"roomId":  room.RoomID,
		"clients": app.roomManager.GetClients(roomID),
	})
}

func (app *ReactAppWrapper) screenshareJoinActive(c *gin.Context) {
	uid := userID(c)

	roomID := app.roomManager.FindActiveRoom(uid)
	if roomID == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "no active room"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"roomId":     roomID,
		"clients":    app.roomManager.GetClients(roomID),
		"iceServers": app.cfg.ICEServers,
	})
}

func (app *ReactAppWrapper) screenshareGetRoom(c *gin.Context) {
	roomID := c.Param("roomId")

	room := app.roomManager.GetRoom(roomID)
	if room == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "room not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"roomId":    room.RoomID,
		"createdAt": room.CreatedAt.Format(time.RFC3339Nano),
		"clients":   app.roomManager.GetClients(roomID),
	})
}

func (app *ReactAppWrapper) screenshareGetOffer(c *gin.Context) {
	uid := userID(c)
	clientID := c.GetString(browserIDContextKey)

	roomID := app.roomManager.FindActiveRoom(uid)
	if roomID == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "no active room"})
		return
	}

	app.roomManager.AddBroadcast(roomID, clientID, json.RawMessage(`{"type":"request-offer","clientId":"`+clientID+`"}`))

	var inner map[string]interface{}
	json.Unmarshal([]byte(`{"type":"request-offer","clientId":"`+clientID+`","sourceDeviceID":"`+clientID+`"}`), &inner)
	app.h.NotifyScreenshare(uid, clientID, inner)

	if app.mqtt != nil && app.mqtt.HasConnectedClient(uid) {
		clients := app.roomManager.GetClients(roomID)
		for _, cl := range clients {
			if cl.IsOwner {
				mqttMsg, _ := json.Marshal(map[string]interface{}{
					"type":     "broadcast",
					"clientId": clientID,
					"payload":  json.RawMessage(`{"type":"request-offer","clientId":"` + clientID + `"}`),
				})
				app.mqtt.PublishSignaling(uid, cl.ClientID, mqttMsg)
				break
			}
		}
	}

	msgs := app.roomManager.WaitForOffer(c.Request.Context(), roomID, 1, 30*time.Second)
	if msgs == nil {
		c.JSON(http.StatusGatewayTimeout, gin.H{"error": "timeout waiting for offer"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"roomId":     roomID,
		"messages":   msgs,
		"iceServers": app.cfg.ICEServers,
	})
}

func (app *ReactAppWrapper) screenshareSendAnswer(c *gin.Context) {
	roomID := c.Param("roomId")
	clientID := c.GetString(browserIDContextKey)
	uid := userID(c)

	if !app.roomManager.RoomExists(roomID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "room not found"})
		return
	}

	var msg struct {
		Payload        json.RawMessage `json:"payload"`
		TargetClientID string          `json:"targetClientId"`
	}
	if err := c.ShouldBindJSON(&msg); err != nil {
		badReq(c, "invalid body")
		return
	}

	inner := map[string]interface{}{}
	if err := json.Unmarshal(msg.Payload, &inner); err != nil || inner == nil {
		badReq(c, "invalid payload")
		return
	}
	app.roomManager.AddDirect(roomID, clientID, msg.TargetClientID, msg.Payload)
	inner["sourceDeviceID"] = clientID
	app.h.NotifyScreenshare(uid, clientID, inner)

	if app.mqtt != nil && app.mqtt.HasConnectedClient(uid) {
		mqttMsg, _ := json.Marshal(map[string]interface{}{
			"type":     "direct",
			"clientId": clientID,
			"payload":  json.RawMessage(msg.Payload),
		})
		app.mqtt.PublishSignaling(uid, msg.TargetClientID, mqttMsg)
	}

	c.Status(http.StatusAccepted)
}

func (app *ReactAppWrapper) screenshareDeleteRoom(c *gin.Context) {
	uid := userID(c)
	app.roomManager.DeleteAllForUser(uid)
	c.Status(http.StatusNoContent)
}
