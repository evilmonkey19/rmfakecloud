package ui

import (
	"io"
	"io/fs"
	"net/http"
	"path"
	"time"

	"github.com/ddvk/rmfakecloud/internal/app/hub"
	"github.com/ddvk/rmfakecloud/internal/app/passcodestore"
	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/config"
	"github.com/ddvk/rmfakecloud/internal/messages"
	"github.com/ddvk/rmfakecloud/internal/rm6"
	"github.com/ddvk/rmfakecloud/internal/screenshare"
	"github.com/ddvk/rmfakecloud/internal/search"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
	"github.com/ddvk/rmfakecloud/internal/ui/viewmodel"
	webui "github.com/ddvk/rmfakecloud/ui"
	"github.com/gin-gonic/gin"
)

type backend interface {
	GetDocumentTree(uid string) (tree *viewmodel.DocumentTree, err error)
	Export(uid, doc, exporttype string, opt storage.ExportOption) (stream io.ReadCloser, err error)
	CreateDocument(uid, name, parent string, stream io.Reader) (doc *storage.Document, err error)
	CreateFolder(uid, name, parent string) (doc *storage.Document, err error)
	CreateFolderWithTags(uid, name, parent string, tags []string) (doc *storage.Document, err error)
	CreateNotebook(uid, name, parent string) (doc *storage.Document, err error)
	AppendNotebookPage(uid, docID string) (pageID string, pageNumber int, pageCount int, err error)
	CreateQuickSheet(uid string) (doc *storage.Document, pageNumber int, pageCount int, err error)
	UpdateDocument(uid, docID, name, parent string) (err error)
	MoveDocuments(uid string, ids []string, parent string) (err error)
	SetDocumentsPinned(uid string, ids []string, pinned bool) (err error)
	UpdateDocumentTags(uid string, ids []string, add, remove []string) (err error)
	DuplicateDocuments(uid string, ids []string) (created []string, err error)
	DeleteDocument(uid, docID string) (err error)
	TrashDocument(uid, docID string) (err error)
	RestoreDocument(uid, docID string) (err error)
	EmptyTrash(uid string) (err error)
	SetDocumentTags(uid, docID string, tags []string) error
	SetPageTags(uid, docID, pageID string, tags []string) error
	RenameTag(uid, oldName, newName string) error
	DeleteTag(uid, name string) error
	Sync(uid string)
}
type codeGenerator interface {
	NewCode(string) (string, error)
	CodeValidity() time.Duration
}

type documentHandler interface {
	CreateDocument(uid, name, parent string, stream io.Reader) (doc *storage.Document, err error)
	CreateFolder(uid, name, parent string) (doc *storage.Document, err error)
	CreateFolderWithTags(uid, name, parent string, tags []string) (doc *storage.Document, err error)
	GetAllMetadata(uid string) (documents []*messages.RawMetadata, err error)
	ExportDocument(uid, id, format string, exportOption storage.ExportOption) (stream io.ReadCloser, err error)
	GetMetadata(uid, id string) (*messages.RawMetadata, error)
	UpdateMetadata(uid string, r *messages.RawMetadata) error
	RemoveDocument(uid, docid string) error
}

type blobHandler interface {
	GetCachedTree(uid string) (tree *models.HashTree, err error)
	LoadBlob(uid, blobID string) (reader io.ReadCloser, gen int64, size int64, crc32c string, err error)
	CreateBlobDocument(uid, name, parent string, reader io.Reader) (doc *storage.Document, err error)
	CreateBlobDocumentWithOptions(uid, name, parent string, reader io.Reader, opts storage.UploadOptions) (doc *storage.Document, err error)
	UpdateBlobDocument(uid, docID, name, parent string) (err error)
	MoveBlobDocuments(uid string, ids []string, parent string) (err error)
	SetBlobDocumentsPinned(uid string, ids []string, pinned bool) (err error)
	UpdateBlobDocumentTags(uid string, ids []string, add, remove []string) (err error)
	DuplicateBlobDocuments(uid string, ids []string) (created []string, err error)
	UpdateBlobDocumentProgress(uid, docID string, page int) error
	DeleteBlobDocument(uid, docID string) (err error)
	TrashBlobDocument(uid, docID string) (err error)
	RestoreBlobDocument(uid, docID string) (err error)
	EmptyBlobTrash(uid string) (err error)
	CreateBlobFolder(uid, name, parent string) (doc *storage.Document, err error)
	CreateBlobFolderWithTags(uid, name, parent string, tags []string) (doc *storage.Document, err error)
	CreateBlobNotebook(uid, name, parent string) (doc *storage.Document, err error)
	AppendBlobPage(uid, docID string) (pageID string, pageNumber int, pageCount int, err error)
	SetBlobDocTags(uid, docID string, tags []string) error
	SetBlobPageTags(uid, docID, pageID string, tags []string) error
	RenameBlobTag(uid, oldName, newName string) error
	DeleteBlobTag(uid, name string) error
	AddBlobPages(uid, docID string, opts storage.AddPagesOptions) ([]string, error)
	MoveBlobPages(uid, docID string, pageIDs []string, placement storage.PagePlacement) error
	DuplicateBlobPages(uid, docID string, pageIDs []string) ([]string, error)
	DeleteBlobPages(uid, docID string, pageIDs []string) error
	UpdateBlobPageTags(uid, docID string, pageIDs, add, remove []string) error
	TransferBlobPages(uid, sourceID, targetID string, pageIDs []string, opts storage.TransferPagesOptions) ([]string, error)
	ExportBlobPagesRmDoc(uid, docID string, pageIDs []string) (io.ReadCloser, error)
	Export(uid, docid string) (io.ReadCloser, error)
	ExportRmDoc(uid, docid string) (io.ReadCloser, error)
	SaveBlobPageText(uid, docID, pageID, expectedHash string, paragraphs []rm6.EditParagraph) (string, error)
}

type notificationHub interface {
	Deleted(uid, docID string) error
	Added(uid, docID string) error
	Updated(uid, docID string) error
	Sync(uid string) error
}

type mqttBridge interface {
	PublishSignaling(userID, clientID string, payload []byte)
	HasConnectedClient(userID string) bool
}

// ReactAppWrapper encapsulates an app
type ReactAppWrapper struct {
	fs            http.FileSystem
	prefix        string
	cfg           *config.Config
	userStorer    storage.UserStorer
	codeConnector codeGenerator
	h             *hub.Hub
	passcodeStore passcodestore.Store
	backends      map[common.SyncVersion]backend
	blobHandler   blobHandler
	roomManager   *screenshare.RoomManager
	mqtt          mqttBridge
	library       *libraryBuilder
	search        *search.Manager
	exportJobs    *exportJobs
}

// hack for serving index.html on /
const indexReplacement = "/default"
const jsBuildFolder = "dist"

// New Create a React app
func New(cfg *config.Config,
	userStorer storage.UserStorer,
	codeConnector codeGenerator,
	h *hub.Hub,
	pcStore passcodestore.Store,
	docHandler documentHandler,
	blobHandler blobHandler,
	roomManager *screenshare.RoomManager,
	mqttBroker mqttBridge) *ReactAppWrapper {

	sub, err := fs.Sub(webui.Assets, jsBuildFolder)
	if err != nil {
		panic("not embedded?")
	}
	backend15 := &backend15{
		blobHandler: blobHandler,
		h:           h,
	}
	backend10 := &backend10{
		documentHandler: docHandler,
		hub:             h,
	}
	staticWrapper := ReactAppWrapper{
		fs:            common.NewLastModifiedFS(http.FS(sub), time.Now()),
		prefix:        "/assets",
		cfg:           cfg,
		userStorer:    userStorer,
		codeConnector: codeConnector,
		h:             h,
		passcodeStore: pcStore,
		backends: map[common.SyncVersion]backend{
			common.Sync10: backend10,
			common.Sync15: backend15,
		},
		blobHandler: blobHandler,
		roomManager: roomManager,
		mqtt:        mqttBroker,
	}
	staticWrapper.library = newLibraryBuilder(staticWrapper.readBlob)
	staticWrapper.search = search.NewManager(3, 64, 16<<20, search.DefaultTimeLimit)
	staticWrapper.exportJobs = newExportJobs()
	return &staticWrapper
}

// Open opens a file from the fs (virtual)
func (w ReactAppWrapper) Open(filepath string) (http.File, error) {
	fullpath := filepath
	//index.html hack
	if filepath != indexReplacement {
		fullpath = path.Join(w.prefix, filepath)
	} else {
		fullpath = "/index.html"
	}
	f, err := w.fs.Open(fullpath)
	return f, err
}
func badReq(c *gin.Context, message string) {
	c.AbortWithStatusJSON(http.StatusBadRequest, viewmodel.NewErrorResponse(message))
}
