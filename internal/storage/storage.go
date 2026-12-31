package storage

import (
	"errors"
	"io"
	"time"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/messages"
	"github.com/ddvk/rmfakecloud/internal/model"
)

// Upload errors reported to the web UI so it can explain why an import failed.
var (
	ErrUnsupportedType = errors.New("unsupported file type")
	ErrFileTooLarge    = errors.New("file is too large")
	ErrPageConflict    = errors.New("page changed on the server")
	ErrPageNotV6       = errors.New("only v6 pages support typed text")
)

// UploadOptions controls conflict handling and an optional size limit for
// imports through the web UI. The zero value keeps existing documents and
// imposes no size limit.
type UploadOptions struct {
	Conflict string // "", "ask", "keep" or "replace"
	MaxSize  int64  // bytes, 0 means unlimited
}

// ExportOption type of export
type ExportOption int

const (
	ExportWithAnnotations ExportOption = iota
	ExportOnlyAnnotations
	ExportPayload
)

// DocumentStorer stores documents
type DocumentStorer interface {
	StoreDocument(uid, docid string, s io.ReadCloser) error
	RemoveDocument(uid, docid string) error
	GetDocument(uid, docid string) (io.ReadCloser, error)
	ExportDocument(uid, docid, outputType string, exportOption ExportOption) (io.ReadCloser, error)

	GetStorageURL(uid, docid string) (string, time.Time, error)
	CreateDocument(uid, name, parent string, stream io.Reader) (doc *Document, err error)
}

// BlobStorage stuff for sync15
type BlobStorage interface {
	GetBlobURL(uid, docid string, write bool) (string, time.Time, error)

	StoreBlob(uid, blobID string, s io.Reader, matchGeneration int64) (int64, error)
	LoadBlob(uid, blobID string) (reader io.ReadCloser, gen int64, size int64, crc32c string, err error)
	CreateBlobDocument(uid, name, parent string, stream io.Reader) (doc *Document, err error)
	CreateBlobDocumentWithOptions(uid, name, parent string, stream io.Reader, opts UploadOptions) (doc *Document, err error)
	CreateEmptyRoot(uid string) error
}

// MetadataStorer manages document metadata
type MetadataStorer interface {
	UpdateMetadata(uid string, r *messages.RawMetadata) error
	GetAllMetadata(uid string) ([]*messages.RawMetadata, error)
	GetMetadata(uid, docid string) (*messages.RawMetadata, error)
}

// UserStorer holds informations about users
type UserStorer interface {
	GetUsers() ([]*model.User, error)
	GetUser(string) (*model.User, error)
	RegisterUser(u *model.User) error
	UpdateUser(u *model.User) error
	RemoveUser(uid string) error
}

// Document represents a document in storage
type Document struct {
	ID      string
	Type    common.EntryType
	Parent  string
	Name    string
	Version int
}
