package fs

import (
	"bytes"
	"encoding/json"
	"errors"
	"time"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

const (
	TrashParent = "trash"
	// trashOriginField stores where an item was before it was moved to trash.
	// The tablet only writes parent="trash"; this extra field lets the web UI
	// restore an item to its previous folder without breaking tablet sync.
	trashOriginField = "rmfakecloudTrashParent"
)

func rawString(m map[string]json.RawMessage, key string) string {
	var value string
	if raw, ok := m[key]; ok {
		_ = json.Unmarshal(raw, &value)
	}
	return value
}

func setJSONInt(m map[string]json.RawMessage, key string, value int) {
	encoded, _ := json.Marshal(value)
	m[key] = encoded
}

func bumpRawMetadata(m map[string]json.RawMessage) {
	version := 0
	if raw, ok := m["version"]; ok {
		_ = json.Unmarshal(raw, &version)
	}
	setJSONInt(m, "version", version+1)
	setJSONString(m, "lastModified", models.FromTime(time.Now()))
	setJSONBool(m, "metadatamodified", true)
	setJSONBool(m, "synced", true)
}

// mutateBlobMetadata reads the raw .metadata blob, applies mutate and writes a
// new blob. Every field the mutation does not touch is kept verbatim.
func (fs *FileSystemStorage) mutateBlobMetadata(uid, docID string, mutate func(m map[string]json.RawMessage, t *models.HashTree, d *models.HashDoc) error) error {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	blobStorage := fs.BlobStorage(uid)
	return updateTree(tree, blobStorage, func(t *models.HashTree) error {
		hashDoc, err := t.FindDoc(docID)
		if err != nil {
			return err
		}
		var metaEntry *models.HashEntry
		for _, entry := range hashDoc.Files {
			if entry.IsMetadata() {
				metaEntry = entry
				break
			}
		}
		if metaEntry == nil {
			return errors.New("metadata not found")
		}
		raw, err := readBlobBytes(blobStorage, metaEntry.Hash)
		if err != nil {
			return err
		}
		metaMap := map[string]json.RawMessage{}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &metaMap); err != nil {
				return err
			}
		}
		if err := mutate(metaMap, t, hashDoc); err != nil {
			return err
		}
		updated, err := json.Marshal(metaMap)
		if err != nil {
			return err
		}
		newHash, newSize, err := models.Hash(bytes.NewReader(updated))
		if err != nil {
			return err
		}
		if err := blobStorage.Write(newHash, bytes.NewReader(updated)); err != nil {
			return err
		}
		metaEntry.Hash = newHash
		metaEntry.Size = newSize

		var parsed models.MetadataFile
		if err := json.Unmarshal(updated, &parsed); err != nil {
			return err
		}
		hashDoc.MetadataFile = parsed
		totalSize := int64(0)
		for _, entry := range hashDoc.Files {
			totalSize += entry.Size
		}
		hashDoc.Size = totalSize
		if err := hashDoc.Rehash(); err != nil {
			return err
		}
		indexReader, err := hashDoc.IndexReader()
		if err != nil {
			return err
		}
		if err := blobStorage.Write(hashDoc.Hash, indexReader); err != nil {
			return err
		}
		return t.Rehash()
	})
}

func docInTrash(t *models.HashTree, doc *models.HashDoc) bool {
	seen := map[string]bool{}
	current := doc
	for current != nil {
		if current.MetadataFile.Deleted || current.MetadataFile.Parent == TrashParent {
			return true
		}
		parent := current.MetadataFile.Parent
		if parent == "" || seen[parent] {
			return false
		}
		seen[parent] = true
		next, err := t.FindDoc(parent)
		if err != nil {
			return false
		}
		current = next
	}
	return false
}

// TrashBlobDocument marks a document or folder as trashed by setting its
// metadata parent to "trash". Children of a trashed folder keep their parent
// pointing at the folder, so they travel with it.
func (fs *FileSystemStorage) TrashBlobDocument(uid, docID string) error {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	if doc, err := tree.FindDoc(docID); err == nil && doc.MetadataFile.Parent == TrashParent {
		return nil
	}
	return fs.mutateBlobMetadata(uid, docID, func(m map[string]json.RawMessage, t *models.HashTree, d *models.HashDoc) error {
		parent := rawString(m, "parent")
		if parent == TrashParent {
			return nil
		}
		if _, ok := m[trashOriginField]; !ok {
			setJSONString(m, trashOriginField, parent)
		}
		setJSONString(m, "parent", TrashParent)
		setJSONBool(m, "deleted", false)
		bumpRawMetadata(m)
		return nil
	})
}

// RestoreBlobDocument restores a trashed item to its previous folder when that
// folder still exists and is not itself in trash, otherwise to My files.
func (fs *FileSystemStorage) RestoreBlobDocument(uid, docID string) error {
	return fs.mutateBlobMetadata(uid, docID, func(m map[string]json.RawMessage, t *models.HashTree, d *models.HashDoc) error {
		if rawString(m, "parent") != TrashParent {
			return errors.New("document is not in trash")
		}
		previous := rawString(m, trashOriginField)
		target := ""
		if previous != "" && previous != TrashParent {
			if parent, err := t.FindDoc(previous); err == nil &&
				parent.MetadataFile.CollectionType == common.CollectionType &&
				!docInTrash(t, parent) {
				target = previous
			}
		}
		setJSONString(m, "parent", target)
		delete(m, trashOriginField)
		setJSONBool(m, "deleted", false)
		bumpRawMetadata(m)
		return nil
	})
}

func collectDescendants(t *models.HashTree, roots []string) map[string]bool {
	children := map[string][]string{}
	for _, doc := range t.Docs {
		children[doc.MetadataFile.Parent] = append(children[doc.MetadataFile.Parent], doc.EntryName)
	}
	remove := map[string]bool{}
	queue := append([]string(nil), roots...)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if remove[id] {
			continue
		}
		remove[id] = true
		queue = append(queue, children[id]...)
	}
	return remove
}

func removeDocsFromTree(t *models.HashTree, remove map[string]bool) error {
	kept := make([]*models.HashDoc, 0, len(t.Docs))
	for _, doc := range t.Docs {
		if !remove[doc.EntryName] {
			kept = append(kept, doc)
		}
	}
	t.Docs = kept
	return t.Rehash()
}

// DeleteBlobDocument permanently deletes a document and, for a folder, all of
// its content.
func (fs *FileSystemStorage) DeleteBlobDocument(uid, docID string) error {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	if _, err := tree.FindDoc(docID); err != nil {
		return err
	}
	blobStorage := fs.BlobStorage(uid)
	return updateTree(tree, blobStorage, func(t *models.HashTree) error {
		if _, err := t.FindDoc(docID); err != nil {
			return err
		}
		remove := collectDescendants(t, []string{docID})
		return removeDocsFromTree(t, remove)
	})
}

// EmptyBlobTrash permanently deletes every top-level item in trash and its
// content.
func (fs *FileSystemStorage) EmptyBlobTrash(uid string) error {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	hasTrash := false
	for _, doc := range tree.Docs {
		if doc.MetadataFile.Parent == TrashParent {
			hasTrash = true
			break
		}
	}
	if !hasTrash {
		return nil
	}
	blobStorage := fs.BlobStorage(uid)
	return updateTree(tree, blobStorage, func(t *models.HashTree) error {
		roots := make([]string, 0)
		for _, doc := range t.Docs {
			if doc.MetadataFile.Parent == TrashParent {
				roots = append(roots, doc.EntryName)
			}
		}
		if len(roots) == 0 {
			return nil
		}
		return removeDocsFromTree(t, collectDescendants(t, roots))
	})
}
