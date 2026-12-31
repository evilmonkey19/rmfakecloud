package fs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
	"github.com/google/uuid"
)

func writeBlobBytes(ls *LocalBlobStorage, data []byte) (string, int64, error) {
	hash, size, err := models.Hash(bytes.NewReader(data))
	if err != nil {
		return "", 0, err
	}
	if err := ls.Write(hash, bytes.NewReader(data)); err != nil {
		return "", 0, err
	}
	return hash, size, nil
}

func decodeJSONObject(data []byte) (map[string]json.RawMessage, error) {
	obj := map[string]json.RawMessage{}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return obj, nil
	}
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func setJSONField(obj map[string]json.RawMessage, key string, value interface{}) {
	data, _ := json.Marshal(value)
	obj[key] = data
}

func rawJSONString(obj map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := obj[key]
	if !ok {
		return "", false
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return "", false
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		return str, true
	}
	var num json.Number
	if json.Unmarshal(raw, &num) == nil {
		return num.String(), true
	}
	return "", false
}

func rawJSONInt(obj map[string]json.RawMessage, key string) (int, bool) {
	s, ok := rawJSONString(obj, key)
	if !ok {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	return 0, false
}

func rawJSONBool(obj map[string]json.RawMessage, key string) (bool, bool) {
	raw, ok := obj[key]
	if !ok {
		return false, false
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b, true
	}
	return false, false
}

func metadataEntry(doc *models.HashDoc) *models.HashEntry {
	for _, f := range doc.Files {
		if f.IsMetadata() {
			return f
		}
	}
	return nil
}

func contentEntry(doc *models.HashDoc) *models.HashEntry {
	for _, f := range doc.Files {
		if f.IsContent() {
			return f
		}
	}
	return nil
}

func syncKnownMetadata(doc *models.HashDoc, obj map[string]json.RawMessage) {
	if value, ok := rawJSONString(obj, "visibleName"); ok {
		doc.MetadataFile.DocumentName = value
	}
	if value, ok := rawJSONString(obj, "parent"); ok {
		doc.MetadataFile.Parent = value
	}
	if value, ok := rawJSONString(obj, "type"); ok {
		doc.MetadataFile.CollectionType = common.EntryType(value)
	}
	if value, ok := rawJSONString(obj, "createdTime"); ok {
		doc.MetadataFile.CreatedTime = value
	}
	if value, ok := rawJSONString(obj, "lastModified"); ok {
		doc.MetadataFile.LastModified = value
	}
	if value, ok := rawJSONString(obj, "lastOpened"); ok {
		doc.MetadataFile.LastOpened = value
	}
	if value, ok := rawJSONInt(obj, "lastOpenedPage"); ok {
		doc.MetadataFile.LastOpenedPage = value
	}
	if value, ok := rawJSONInt(obj, "version"); ok {
		doc.MetadataFile.Version = value
	}
	if value, ok := rawJSONBool(obj, "pinned"); ok {
		doc.MetadataFile.Pinned = value
	}
	if value, ok := rawJSONBool(obj, "deleted"); ok {
		doc.MetadataFile.Deleted = value
	}
	if value, ok := rawJSONBool(obj, "synced"); ok {
		doc.MetadataFile.Synced = value
	}
}

func writeDocIndex(ls *LocalBlobStorage, doc *models.HashDoc) error {
	if err := doc.Rehash(); err != nil {
		return err
	}
	indexReader, err := doc.IndexReader()
	if err != nil {
		return err
	}
	return ls.Write(doc.Hash, indexReader)
}

// mutateMetadata updates the raw .metadata JSON so unknown fields are kept.
func mutateMetadata(ls *LocalBlobStorage, doc *models.HashDoc, mutate func(obj map[string]json.RawMessage)) error {
	entry := metadataEntry(doc)
	if entry == nil {
		return fmt.Errorf("metadata missing for %s", doc.EntryName)
	}
	data, err := readBlobBytes(ls, entry.Hash)
	if err != nil {
		return err
	}
	obj, err := decodeJSONObject(data)
	if err != nil {
		return err
	}
	mutate(obj)
	version, ok := rawJSONInt(obj, "version")
	if !ok {
		version = doc.MetadataFile.Version
	}
	setJSONField(obj, "version", version+1)
	setJSONField(obj, "lastModified", strconv.FormatInt(time.Now().UnixMilli(), 10))
	setJSONField(obj, "metadatamodified", true)
	updated, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	hash, size, err := writeBlobBytes(ls, updated)
	if err != nil {
		return err
	}
	entry.Hash = hash
	entry.Size = size
	syncKnownMetadata(doc, obj)
	return writeDocIndex(ls, doc)
}

func documentSize(doc *models.HashDoc) int64 {
	var size int64
	for _, f := range doc.Files {
		size += f.Size
	}
	doc.Size = size
	return size
}

// UpdateBlobDocument updates metadata, preserving unknown JSON fields.
func (fs *FileSystemStorage) UpdateBlobDocument(uid, docID, name, parent string) (err error) {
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
		err = mutateMetadata(blobStorage, hashDoc, func(obj map[string]json.RawMessage) {
			setJSONField(obj, "visibleName", name)
			setJSONField(obj, "parent", parent)
		})
		if err != nil {
			return err
		}
		hashDoc.DocumentName = name
		hashDoc.Parent = parent
		return t.Rehash()
	})
}

// MoveBlobDocuments moves many documents/folders in one tree update.
func (fs *FileSystemStorage) MoveBlobDocuments(uid string, ids []string, parent string) error {
	if len(ids) == 0 {
		return errors.New("no documents selected")
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	blobStorage := fs.BlobStorage(uid)
	return updateTree(tree, blobStorage, func(t *models.HashTree) error {
		if err := validateMove(t, ids, parent); err != nil {
			return err
		}
		for _, id := range ids {
			doc, err := t.FindDoc(id)
			if err != nil {
				return err
			}
			if doc.MetadataFile.Parent == parent {
				continue
			}
			err = mutateMetadata(blobStorage, doc, func(obj map[string]json.RawMessage) {
				setJSONField(obj, "parent", parent)
			})
			if err != nil {
				return err
			}
			doc.Parent = parent
		}
		return t.Rehash()
	})
}

func validateMove(t *models.HashTree, ids []string, parent string) error {
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		if _, err := t.FindDoc(id); err != nil {
			return err
		}
		selected[id] = true
	}
	if parent != "" && parent != "trash" {
		dest, err := t.FindDoc(parent)
		if err != nil {
			return errors.New("destination folder not found")
		}
		if dest.MetadataFile.CollectionType != common.CollectionType {
			return errors.New("destination is not a folder")
		}
		seen := map[string]bool{}
		current := parent
		for current != "" && current != "trash" && !seen[current] {
			if selected[current] {
				return errors.New("a folder cannot be moved into itself")
			}
			seen[current] = true
			doc, err := t.FindDoc(current)
			if err != nil {
				break
			}
			current = doc.MetadataFile.Parent
		}
	}
	return nil
}

// SetBlobDocumentsPinned sets the favorite flag for many items at once.
func (fs *FileSystemStorage) SetBlobDocumentsPinned(uid string, ids []string, pinned bool) error {
	if len(ids) == 0 {
		return errors.New("no documents selected")
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	blobStorage := fs.BlobStorage(uid)
	return updateTree(tree, blobStorage, func(t *models.HashTree) error {
		for _, id := range ids {
			doc, err := t.FindDoc(id)
			if err != nil {
				return err
			}
			err = mutateMetadata(blobStorage, doc, func(obj map[string]json.RawMessage) {
				setJSONField(obj, "pinned", pinned)
			})
			if err != nil {
				return err
			}
			doc.Pinned = pinned
		}
		return t.Rehash()
	})
}

func contentTagName(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	if raw[0] == '"' {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
		return ""
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	if name, ok := obj["name"]; ok {
		return contentTagName(name)
	}
	if value, ok := obj["value"]; ok {
		return contentTagName(value)
	}
	return ""
}

func updateContentTags(ls *LocalBlobStorage, doc *models.HashDoc, add, remove []string) error {
	entry := contentEntry(doc)
	var obj map[string]json.RawMessage
	if entry == nil {
		obj = map[string]json.RawMessage{}
		entry = &models.HashEntry{
			Type:      "0",
			EntryName: doc.EntryName + storage.ContentFileExt,
		}
		doc.Files = append(doc.Files, entry)
	} else {
		data, err := readBlobBytes(ls, entry.Hash)
		if err != nil {
			return err
		}
		obj, err = decodeJSONObject(data)
		if err != nil {
			return err
		}
	}
	tags := make([]json.RawMessage, 0)
	if raw, ok := obj["tags"]; ok && len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &tags)
	}
	removed := map[string]bool{}
	for _, name := range remove {
		removed[name] = true
	}
	kept := make([]json.RawMessage, 0, len(tags))
	present := map[string]bool{}
	for _, tag := range tags {
		name := contentTagName(tag)
		if name != "" && removed[name] {
			continue
		}
		if name != "" {
			present[name] = true
		}
		kept = append(kept, tag)
	}
	now := time.Now().UnixMilli()
	for _, name := range add {
		name = strings.TrimSpace(name)
		if name == "" || present[name] || removed[name] {
			continue
		}
		tag, _ := json.Marshal(map[string]interface{}{"name": name, "timestamp": now})
		kept = append(kept, tag)
		present[name] = true
	}
	setJSONField(obj, "tags", kept)
	updated, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	hash, size, err := writeBlobBytes(ls, updated)
	if err != nil {
		return err
	}
	entry.Hash = hash
	entry.Size = size
	return writeDocIndex(ls, doc)
}

// UpdateBlobDocumentTags adds and/or removes tags on many items in one tree update.
func (fs *FileSystemStorage) UpdateBlobDocumentTags(uid string, ids []string, add, remove []string) error {
	if len(ids) == 0 {
		return errors.New("no documents selected")
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	blobStorage := fs.BlobStorage(uid)
	return updateTree(tree, blobStorage, func(t *models.HashTree) error {
		for _, id := range ids {
			doc, err := t.FindDoc(id)
			if err != nil {
				return err
			}
			err = updateContentTags(blobStorage, doc, add, remove)
			if err != nil {
				return err
			}
			if err := mutateMetadata(blobStorage, doc, func(obj map[string]json.RawMessage) {}); err != nil {
				return err
			}
		}
		return t.Rehash()
	})
}

func copyName(t *models.HashTree, parent, original string) string {
	taken := map[string]bool{}
	for _, d := range t.Docs {
		if d.MetadataFile.Parent == parent {
			taken[d.MetadataFile.DocumentName] = true
		}
	}
	candidate := original + " copy"
	if !taken[candidate] {
		return candidate
	}
	for i := 2; ; i++ {
		candidate = fmt.Sprintf("%s copy %d", original, i)
		if !taken[candidate] {
			return candidate
		}
	}
}

func renamedEntry(name, oldID, newID string) string {
	if strings.HasPrefix(name, oldID) {
		return newID + strings.TrimPrefix(name, oldID)
	}
	return name
}

func cloneHashDoc(ls *LocalBlobStorage, oldDoc *models.HashDoc, newID, newParent, newName string) (*models.HashDoc, error) {
	oldMeta := metadataEntry(oldDoc)
	if oldMeta == nil {
		return nil, fmt.Errorf("metadata missing for %s", oldDoc.EntryName)
	}
	data, err := readBlobBytes(ls, oldMeta.Hash)
	if err != nil {
		return nil, err
	}
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	now := strconv.FormatInt(time.Now().UnixMilli(), 10)
	setJSONField(obj, "visibleName", newName)
	setJSONField(obj, "parent", newParent)
	setJSONField(obj, "createdTime", now)
	setJSONField(obj, "lastModified", now)
	setJSONField(obj, "version", 1)
	updatedMeta, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	metaHash, metaSize, err := writeBlobBytes(ls, updatedMeta)
	if err != nil {
		return nil, err
	}

	newDoc := &models.HashDoc{
		HashEntry: models.HashEntry{EntryName: newID},
		Files:     make([]*models.HashEntry, 0, len(oldDoc.Files)),
	}
	for _, f := range oldDoc.Files {
		if f.IsMetadata() {
			newDoc.Files = append(newDoc.Files, models.NewHashEntry(metaHash, newID+storage.MetadataFileExt, metaSize))
			continue
		}
		newDoc.Files = append(newDoc.Files, &models.HashEntry{
			Hash:      f.Hash,
			Type:      f.Type,
			EntryName: renamedEntry(f.EntryName, oldDoc.EntryName, newID),
			Subfiles:  f.Subfiles,
			Size:      f.Size,
		})
	}
	if err := json.Unmarshal(updatedMeta, &newDoc.MetadataFile); err != nil {
		return nil, err
	}
	newDoc.PayloadType = oldDoc.PayloadType
	documentSize(newDoc)
	if err := newDoc.Rehash(); err != nil {
		return nil, err
	}
	indexReader, err := newDoc.IndexReader()
	if err != nil {
		return nil, err
	}
	if err := ls.Write(newDoc.Hash, indexReader); err != nil {
		return nil, err
	}
	return newDoc, nil
}

func (fs *FileSystemStorage) duplicateRecursive(ls *LocalBlobStorage, tree *models.HashTree, oldDoc *models.HashDoc, newParent, newName string, created *[]string) (string, error) {
	newID := uuid.NewString()
	newDoc, err := cloneHashDoc(ls, oldDoc, newID, newParent, newName)
	if err != nil {
		return "", err
	}
	isFolder := oldDoc.MetadataFile.CollectionType == common.CollectionType
	var children []*models.HashDoc
	if isFolder {
		for _, d := range tree.Docs {
			if d.EntryName != oldDoc.EntryName && d.MetadataFile.Parent == oldDoc.EntryName && !d.Deleted {
				children = append(children, d)
			}
		}
	}
	tree.Docs = append(tree.Docs, newDoc)
	*created = append(*created, newID)
	for _, child := range children {
		if _, err := fs.duplicateRecursive(ls, tree, child, newID, child.MetadataFile.DocumentName, created); err != nil {
			return "", err
		}
	}
	return newID, nil
}

// DuplicateBlobDocuments clones many documents (and folder trees) in one tree update.
func (fs *FileSystemStorage) DuplicateBlobDocuments(uid string, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, errors.New("no documents selected")
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return nil, err
	}
	blobStorage := fs.BlobStorage(uid)
	created := make([]string, 0, len(ids))
	err = updateTree(tree, blobStorage, func(t *models.HashTree) error {
		for _, id := range ids {
			doc, err := t.FindDoc(id)
			if err != nil {
				return err
			}
			name := copyName(t, doc.MetadataFile.Parent, doc.MetadataFile.DocumentName)
			if _, err := fs.duplicateRecursive(blobStorage, t, doc, doc.MetadataFile.Parent, name, &created); err != nil {
				return err
			}
		}
		return t.Rehash()
	})
	return created, err
}
