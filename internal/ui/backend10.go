package ui

import (
	"errors"
	"io"
	"time"

	"github.com/ddvk/rmfakecloud/internal/app/hub"
	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/messages"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/ui/viewmodel"
	log "github.com/sirupsen/logrus"
)

const webDevice = "web"

type backend10 struct {
	documentHandler documentHandler
	hub             *hub.Hub
}

func (d *backend10) Sync(uid string) {
	//nop
}

func (d *backend10) CreateFolder(uid, filename, parent string) (doc *storage.Document, err error) {
	return d.CreateFolderWithTags(uid, filename, parent, nil)
}

func (d *backend10) notifyDocAdded(uid string, doc *storage.Document, parent string, entryType common.EntryType) {
	ntf := hub.DocumentNotification{
		ID:      doc.ID,
		Type:    entryType,
		Version: 1,
		Parent:  parent,
		Name:    doc.Name,
	}
	d.hub.Notify(uid, webDevice, ntf, messages.DocAddedEvent)
}

func (d *backend10) CreateFolderWithTags(uid, filename, parent string, tags []string) (doc *storage.Document, err error) {
	doc, err = d.documentHandler.CreateFolderWithTags(uid, filename, parent, tags)
	if err != nil {
		return
	}
	log.Info(uiLogger, "created folder", doc.ID)
	d.notifyDocAdded(uid, doc, parent, common.CollectionType)
	return
}

func (d *backend10) CreateNotebook(uid, name, parent string) (*storage.Document, error) {
	return nil, errors.New("creating notebooks requires sync version 1.5")
}

func (d *backend10) AppendNotebookPage(uid, docID string) (string, int, int, error) {
	return "", 0, 0, errors.New("adding pages requires sync version 1.5")
}

func (d *backend10) CreateQuickSheet(uid string) (*storage.Document, int, int, error) {
	return nil, 0, 0, errors.New("quick sheets require sync version 1.5")
}
func (d *backend10) CreateDocument(uid, filename, parent string, stream io.Reader) (doc *storage.Document, err error) {
	doc, err = d.documentHandler.CreateDocument(uid, filename, parent, stream)
	if err != nil {
		return
	}

	ntf := hub.DocumentNotification{
		ID:      doc.ID,
		Type:    common.DocumentType,
		Version: 1,
		Parent:  parent,
		Name:    doc.Name,
	}
	log.Info(uiLogger, ui10, "Uploaded document id", doc.ID)
	d.hub.Notify(uid, webDevice, ntf, messages.DocAddedEvent)
	return
}

func (d *backend10) GetDocumentTree(uid string) (tree *viewmodel.DocumentTree, err error) {
	documents, err := d.documentHandler.GetAllMetadata(uid)
	if err != nil {
		return nil, err
	}
	docs := make([]*viewmodel.InternalDoc, 0)
	for _, d := range documents {
		lastMod, err := time.Parse(time.RFC3339Nano, d.ModifiedClient)
		if err != nil {
			log.Warn("incorrect time for: ", d.VissibleName, " value: ", lastMod)
		}
		docs = append(docs, &viewmodel.InternalDoc{
			ID:           d.ID,
			Parent:       d.Parent,
			Name:         d.VissibleName,
			Type:         d.Type,
			FileType:     "TODO",
			LastModified: lastMod,
		})

	}
	return viewmodel.DocTreeFromRawMetadata(docs), nil
}
func (d *backend10) Export(uid, docID, exporttype string, opt storage.ExportOption) (stream io.ReadCloser, err error) {
	r, err := d.documentHandler.ExportDocument(uid, docID, exporttype, opt)
	if err != nil {
		return nil, err
	}
	log.Info(uiLogger, ui10, "Exported document id: ", docID)
	return r, nil
}

func (d *backend10) UpdateDocument(uid, docID, name, parent string) (err error) {
	metadata, err := d.documentHandler.GetMetadata(uid, docID)
	if err != nil {
		return err
	}
	if name != "" {
		metadata.VissibleName = name
	}
	metadata.Parent = parent
	metadata.Version++

	err = d.documentHandler.UpdateMetadata(uid, metadata)
	if err != nil {
		return err
	}
	ntf := hub.DocumentNotification{
		ID:      docID,
		Type:    common.DocumentType,
		Version: metadata.Version,
		Parent:  parent,
		Name:    metadata.VissibleName,
	}

	log.Info(uiLogger, "Updated document id: ", docID)
	d.hub.Notify(uid, webDevice, ntf, messages.DocAddedEvent)
	return nil

}
func (d *backend10) MoveDocuments(uid string, ids []string, parent string) (err error) {
	for _, id := range ids {
		if err = d.UpdateDocument(uid, id, "", parent); err != nil && err.Error() == "empty name" {
			err = nil
		}
	}
	return err
}

func (d *backend10) SetDocumentsPinned(uid string, ids []string, pinned bool) (err error) {
	for _, id := range ids {
		metadata, err := d.documentHandler.GetMetadata(uid, id)
		if err != nil {
			return err
		}
		metadata.Bookmarked = pinned
		metadata.Version++
		metadata.ModifiedClient = time.Now().UTC().Format(time.RFC3339Nano)
		if err = d.documentHandler.UpdateMetadata(uid, metadata); err != nil {
			return err
		}
	}
	return nil
}

func (d *backend10) UpdateDocumentTags(uid string, ids []string, add, remove []string) (err error) {
	return errors.New("tags are not supported for this sync version")
}

func (d *backend10) DuplicateDocuments(uid string, ids []string) ([]string, error) {
	return nil, errors.New("duplicate is not supported for this sync version")
}

func (d *backend10) SetDocumentTags(uid, docID string, tags []string) error {
	return errors.New("tagging requires sync version 1.5")
}

func (d *backend10) SetPageTags(uid, docID, pageID string, tags []string) error {
	return errors.New("tagging requires sync version 1.5")
}

func (d *backend10) RenameTag(uid, oldName, newName string) error {
	return errors.New("tagging requires sync version 1.5")
}

func (d *backend10) DeleteTag(uid, name string) error {
	return errors.New("tagging requires sync version 1.5")
}

func (d *backend10) DeleteDocument(uid, docID string) (err error) {
	err = d.documentHandler.RemoveDocument(uid, docID)
	if err != nil {
		return err
	}

	ntf := hub.DocumentNotification{
		ID: docID,
		//TODO: test if ok with missing fields
	}
	log.Info(uiLogger, "Deleted document id: ", docID)
	d.hub.Notify(uid, webDevice, ntf, messages.DocDeletedEvent)
	return nil
}

func (d *backend10) updateParent(uid, docID, parent string) error {
	metadata, err := d.documentHandler.GetMetadata(uid, docID)
	if err != nil {
		return err
	}
	metadata.Parent = parent
	metadata.Version++
	if err = d.documentHandler.UpdateMetadata(uid, metadata); err != nil {
		return err
	}
	ntf := hub.DocumentNotification{
		ID:      docID,
		Type:    metadata.Type,
		Version: metadata.Version,
		Parent:  parent,
		Name:    metadata.VissibleName,
	}
	d.hub.Notify(uid, webDevice, ntf, messages.DocAddedEvent)
	return nil
}

func (d *backend10) TrashDocument(uid, docID string) (err error) {
	return d.updateParent(uid, docID, "trash")
}

func (d *backend10) RestoreDocument(uid, docID string) (err error) {
	return d.updateParent(uid, docID, "")
}

func (d *backend10) EmptyTrash(uid string) (err error) {
	docs, err := d.documentHandler.GetAllMetadata(uid)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if doc.Parent == "trash" {
			if err := d.DeleteDocument(uid, doc.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
