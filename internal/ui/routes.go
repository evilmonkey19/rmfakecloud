package ui

import (
	"net/http"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/rmrender"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

// RegisterRoutes the apps routes
func (app *ReactAppWrapper) RegisterRoutes(router *gin.Engine) {
	router.StaticFS(app.prefix, app)

	router.GET("/fonts/*filepath", app.serveFont)

	router.GET("/favicon.ico", func(c *gin.Context) {
		c.FileFromFS("/favicon.ico", app.fs)
	})
	router.GET("/pdf.worker.min.mjs", func(c *gin.Context) {
		c.FileFromFS("/pdf.worker.min.mjs", app.fs)
	})

	router.GET("/robots.txt", func(c *gin.Context) {
		c.FileFromFS("/robots.txt", app.fs)
	})

	//hack for index.html
	router.NoRoute(func(c *gin.Context) {
		uri := c.Request.RequestURI
		log.Info(uri)
		if strings.HasPrefix(uri, "/api") ||
			strings.HasPrefix(uri, "/ui/api") ||
			c.Request.Method != http.MethodGet {

			c.AbortWithStatus(http.StatusNotFound)
			return
		}

		c.FileFromFS(indexReplacement, app)
	})

	r := router.Group("/ui/api")
	r.GET("info", app.serverInfo)
	r.POST("register", app.register)
	r.POST("login", app.login)
	r.GET("logout", func(c *gin.Context) {
		c.SetCookie(cookieName, "/", -1, "", "", false, true)
		c.Status(http.StatusOK)
	})
	//with authentication
	auth := r.Group("")
	auth.Use(app.authMiddleware())
	auth.HEAD("/", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	auth.GET("sync", func(c *gin.Context) {
		uid := userID(c)
		br := c.GetString(browserIDContextKey)
		log.Info("browser", br)
		app.h.NotifySync(uid, br)
	})

	auth.GET("events", app.events)

	auth.GET("newcode", app.newCode)
	auth.GET("connect/code", app.connectCode)

	// passcode (PIN) reset approval
	auth.GET("passcode/resets", app.listPasscodeResets)
	auth.POST("passcode/resets/:uuid/approve", app.approvePasscodeReset)
	auth.DELETE("passcode/resets/:uuid", app.dismissPasscodeReset)

	// auth.GET("profile", app.newCode)
	auth.POST("profile", app.changePassword)
	// auth.POST("changeEmail", app.changePassword)

	auth.GET("documents", app.listDocuments)
	auth.GET("library", app.getLibrary)
	auth.GET("search", app.searchAll)
	auth.GET("documents/:docid", app.getDocument)
	auth.POST("documents/upload", app.createDocument)

	//move, rename
	auth.DELETE("documents/:docid", app.deleteDocument)
	auth.POST("documents/:docid/trash", app.trashDocument)
	auth.POST("documents/:docid/restore", app.restoreDocument)
	auth.POST("trash/empty", app.emptyTrash)
	auth.PUT("documents", app.updateDocument)
	auth.POST("documents/move", app.moveDocuments)
	auth.POST("documents/favorite", app.favoriteDocuments)
	auth.POST("documents/tags", app.tagDocuments)
	auth.POST("documents/duplicate", app.duplicateDocuments)
	auth.POST("folders", app.createFolder)
	auth.POST("notebooks", app.createNotebook)
	auth.POST("quicksheets", app.createQuickSheet)
	auth.GET("documents/:docid/metadata", app.getDocumentMetadata)
	auth.GET("documents/:docid/pages", app.listDocumentPages)
	auth.POST("documents/:docid/pages", app.addDocumentPages)
	auth.POST("documents/:docid/pages/move", app.moveDocumentPages)
	auth.POST("documents/:docid/pages/duplicate", app.duplicateDocumentPages)
	auth.POST("documents/:docid/pages/delete", app.deleteDocumentPages)
	auth.POST("documents/:docid/pages/tags", app.tagDocumentPages)
	auth.POST("documents/:docid/pages/transfer", app.transferDocumentPages)
	auth.GET("documents/:docid/search", app.searchDocument)
	auth.GET("documents/:docid/pages/:pageid", app.getPageSVG)
	auth.GET("documents/:docid/pages/:pageid/text", app.getPageText)
	auth.PUT("documents/:docid/pages/:pageid/text", app.savePageText)
	auth.GET("documents/:docid/payload", app.getDocumentPayload)
	auth.GET("documents/:docid/thumbnail", app.getDocumentThumbnail)
	auth.PUT("documents/:docid/opened", app.updateDocumentOpened)
	// tags
	auth.PUT("documents/:docid/tags", app.setDocumentTags)
	auth.PUT("documents/:docid/pages/:pageid/tags", app.setPageTags)
	auth.PUT("tags/:name", app.renameTag)
	auth.DELETE("tags/:name", app.deleteTag)
	auth.GET("documents/:docid/export", app.getDocumentExport)
	auth.POST("documents/:docid/export/jobs", app.startExportJob)
	auth.GET("export/jobs/:jobid", app.getExportJob)
	auth.GET("export/jobs/:jobid/file", app.getExportJobFile)
	auth.DELETE("export/jobs/:jobid", app.cancelExportJob)

	// integrations
	auth.GET("integrations", app.listIntegrations)
	auth.POST("integrations", app.createIntegration)
	auth.POST("integrations/test", app.testIntegration)
	auth.GET("integrations/:intid", app.getIntegration)
	auth.PUT("integrations/:intid", app.updateIntegration)
	auth.DELETE("integrations/:intid", app.deleteIntegration)

	auth.GET("integrations/:intid/explore/*path", app.exploreIntegration)
	auth.GET("integrations/:intid/metadata/*path", app.getMetadataIntegration)
	auth.GET("integrations/:intid/download/*path", app.downloadThroughIntegration)

	ss := auth.Group("screenshare")
	ss.GET("active", app.screenshareActive)
	ss.GET("room", app.screenshareJoinActive)
	ss.GET("room/:roomId", app.screenshareGetRoom)
	ss.GET("offer", app.screenshareGetOffer)
	ss.POST("room/:roomId/answer", app.screenshareSendAnswer)
	ss.DELETE("room/:roomId", app.screenshareDeleteRoom)

	//admin
	admin := auth.Group("")
	admin.Use(app.adminMiddleware())
	admin.GET("users/:userid", app.getUser)
	admin.DELETE("users/:userid", app.deleteUser)
	admin.PUT("users", app.updateUser)
	admin.POST("users", app.createUser)
	admin.GET("users", app.getAppUsers)
}

func (app *ReactAppWrapper) serveFont(c *gin.Context) {
	name := strings.TrimPrefix(c.Param("filepath"), "/")
	switch name {
	case "inter.ttf", "inter-italic.ttf", "playfair-display.ttf", "caladea-regular.ttf", "caladea-italic.ttf", "caladea-bold.ttf", "caladea-bolditalic.ttf":
	default:
		c.Status(http.StatusNotFound)
		return
	}
	data, err := rmrender.FontFile(name)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", immutableCache)
	c.Data(http.StatusOK, "font/ttf", data)
}
