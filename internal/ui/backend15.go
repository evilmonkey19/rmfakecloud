package ui

import (
	"io"

	"github.com/ddvk/rmfakecloud/internal/app/hub"
	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/ui/viewmodel"
	"github.com/google/uuid"
)

type backend15 struct {
	blobHandler blobHandler
	h           *hub.Hub
}

func (b *backend15) GetDocumentTree(uid string) (tree *viewmodel.DocumentTree, err error) {
	hashTree, err := b.blobHandler.GetCachedTree(uid)
	if err != nil {
		return nil, err
	}

	return viewmodel.DocTreeFromHashTree(hashTree), nil
}
func (b *backend15) Export(uid, docid, exporttype string, opt storage.ExportOption) (r io.ReadCloser, err error) {
	if exporttype == "rmdoc" {
		return b.blobHandler.ExportRmDoc(uid, docid)
	}
	r, err = b.blobHandler.Export(uid, docid)
	return
}

func (b *backend15) CreateDocument(uid, filename, parent string, stream io.Reader) (doc *storage.Document, err error) {
	doc, err = b.blobHandler.CreateBlobDocument(uid, filename, parent, stream)
	return
}

func (b *backend15) CreateDocumentWithOptions(uid, filename, parent string, stream io.Reader, opts storage.UploadOptions) (doc *storage.Document, err error) {
	return b.blobHandler.CreateBlobDocumentWithOptions(uid, filename, parent, stream, opts)
}

func (b *backend15) UpdateDocument(uid, docID, name, parent string) (err error) {
	if err = b.blobHandler.UpdateBlobDocument(uid, docID, name, parent); err != nil {
		return err
	}
	b.Sync(uid)
	return nil
}

func (b *backend15) MoveDocuments(uid string, ids []string, parent string) (err error) {
	if err = b.blobHandler.MoveBlobDocuments(uid, ids, parent); err != nil {
		return err
	}
	b.Sync(uid)
	return nil
}

func (b *backend15) SetDocumentsPinned(uid string, ids []string, pinned bool) (err error) {
	if err = b.blobHandler.SetBlobDocumentsPinned(uid, ids, pinned); err != nil {
		return err
	}
	b.Sync(uid)
	return nil
}

func (b *backend15) UpdateDocumentTags(uid string, ids []string, add, remove []string) (err error) {
	if err = b.blobHandler.UpdateBlobDocumentTags(uid, ids, add, remove); err != nil {
		return err
	}
	b.Sync(uid)
	return nil
}

func (b *backend15) DuplicateDocuments(uid string, ids []string) (created []string, err error) {
	created, err = b.blobHandler.DuplicateBlobDocuments(uid, ids)
	if err != nil {
		return nil, err
	}
	b.Sync(uid)
	return created, nil
}

func (b *backend15) CreateFolder(uid, name, parent string) (doc *storage.Document, err error) {
	return b.blobHandler.CreateBlobFolder(uid, name, parent)
}

func (b *backend15) CreateFolderWithTags(uid, name, parent string, tags []string) (doc *storage.Document, err error) {
	return b.blobHandler.CreateBlobFolderWithTags(uid, name, parent, tags)
}

func (b *backend15) CreateNotebook(uid, name, parent string) (doc *storage.Document, err error) {
	return b.blobHandler.CreateBlobNotebook(uid, name, parent)
}

func (b *backend15) AppendNotebookPage(uid, docID string) (pageID string, pageNumber int, pageCount int, err error) {
	return b.blobHandler.AppendBlobPage(uid, docID)
}

func (b *backend15) CreateQuickSheet(uid string) (doc *storage.Document, pageNumber int, pageCount int, err error) {
	tree, err := b.blobHandler.GetCachedTree(uid)
	if err != nil {
		return nil, 0, 0, err
	}
	for _, d := range tree.Docs {
		if d.Deleted || d.MetadataFile.CollectionType == common.CollectionType || d.MetadataFile.Parent == "trash" {
			continue
		}
		if d.MetadataFile.DocumentName != "Quick sheets" {
			continue
		}
		if d.PayloadType != "" && d.PayloadType != "notebook" {
			continue
		}
		_, page, count, err := b.blobHandler.AppendBlobPage(uid, d.EntryName)
		if err != nil {
			return nil, 0, 0, err
		}
		return &storage.Document{
			ID:      d.EntryName,
			Type:    common.DocumentType,
			Parent:  d.MetadataFile.Parent,
			Name:    d.MetadataFile.DocumentName,
			Version: d.MetadataFile.Version,
		}, page, count, nil
	}
	doc, err = b.blobHandler.CreateBlobNotebook(uid, "Quick sheets", "")
	if err != nil {
		return nil, 0, 0, err
	}
	return doc, 1, 1, nil
}

func (b *backend15) DeleteDocument(uid, docID string) (err error) {
	if err = b.blobHandler.DeleteBlobDocument(uid, docID); err != nil {
		return err
	}
	b.Sync(uid)
	return nil
}

func (b *backend15) TrashDocument(uid, docID string) (err error) {
	return b.blobHandler.TrashBlobDocument(uid, docID)
}

func (b *backend15) RestoreDocument(uid, docID string) (err error) {
	return b.blobHandler.RestoreBlobDocument(uid, docID)
}

func (b *backend15) EmptyTrash(uid string) (err error) {
	return b.blobHandler.EmptyBlobTrash(uid)
}

func (b *backend15) SetDocumentTags(uid, docID string, tags []string) error {
	return b.blobHandler.SetBlobDocTags(uid, docID, tags)
}

func (b *backend15) SetPageTags(uid, docID, pageID string, tags []string) error {
	return b.blobHandler.SetBlobPageTags(uid, docID, pageID, tags)
}

func (b *backend15) RenameTag(uid, oldName, newName string) error {
	return b.blobHandler.RenameBlobTag(uid, oldName, newName)
}

func (b *backend15) DeleteTag(uid, name string) error {
	return b.blobHandler.DeleteBlobTag(uid, name)
}

func (b *backend15) Sync(uid string) {
	b.h.NotifySync(uid, uuid.NewString())
}
