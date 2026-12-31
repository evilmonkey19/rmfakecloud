package fs

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

type rawTagEntry struct {
	name string
	raw  json.RawMessage
}

type rawPageTagEntry struct {
	name   string
	pageID string
	raw    json.RawMessage
}

func tagJSONName(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return ""
	}
	if raw[0] == '"' {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return strings.TrimSpace(s)
		}
	}
	var obj struct {
		Name json.RawMessage `json:"name"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		var s string
		if json.Unmarshal(obj.Name, &s) == nil {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func decodeRawTags(raw json.RawMessage) []rawTagEntry {
	var arr []json.RawMessage
	if len(bytes.TrimSpace(raw)) == 0 || json.Unmarshal(raw, &arr) != nil {
		return nil
	}
	out := make([]rawTagEntry, 0, len(arr))
	for _, item := range arr {
		item = bytes.TrimSpace(item)
		if len(item) == 0 {
			continue
		}
		if name := tagJSONName(item); name != "" {
			out = append(out, rawTagEntry{name: name, raw: item})
		}
	}
	return out
}

func decodeRawPageTags(raw json.RawMessage) []rawPageTagEntry {
	var arr []json.RawMessage
	if len(bytes.TrimSpace(raw)) == 0 || json.Unmarshal(raw, &arr) != nil {
		return nil
	}
	out := make([]rawPageTagEntry, 0, len(arr))
	for _, item := range arr {
		item = bytes.TrimSpace(item)
		if len(item) == 0 {
			continue
		}
		var obj struct {
			Name   json.RawMessage `json:"name"`
			PageID json.RawMessage `json:"pageId"`
		}
		if json.Unmarshal(item, &obj) != nil {
			continue
		}
		var name, pageID string
		_ = json.Unmarshal(obj.Name, &name)
		_ = json.Unmarshal(obj.PageID, &pageID)
		name = strings.TrimSpace(name)
		pageID = strings.TrimSpace(pageID)
		if name != "" && pageID != "" {
			out = append(out, rawPageTagEntry{name: name, pageID: pageID, raw: item})
		}
	}
	return out
}

func marshalRaw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func newTagJSON(name string, now int64) json.RawMessage {
	return marshalRaw(map[string]any{"name": name, "timestamp": now})
}

func newPageTagJSON(name, pageID string, now int64) json.RawMessage {
	return marshalRaw(map[string]any{"name": name, "pageId": pageID, "timestamp": now})
}

// renameTagJSON keeps every unknown field of an existing tag object.
func renameTagJSON(raw json.RawMessage, name string, now int64) json.RawMessage {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return newTagJSON(name, now)
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return newTagJSON(name, now)
	}
	obj["name"] = marshalRaw(name)
	return marshalRaw(obj)
}

func marshalRawArray[T any](items []T) (json.RawMessage, error) {
	b, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func sameTagNames(entries []rawTagEntry, names []string) bool {
	if len(entries) != len(names) {
		return false
	}
	for i := range names {
		if entries[i].name != names[i] {
			return false
		}
	}
	return true
}

func setContentDocTags(raw []byte, tags []string) ([]byte, bool, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, false, err
	}
	desired := cleanTags(tags)
	old := decodeRawTags(root["tags"])
	// Keep the existing order for retained tags, then append new ones.
	byName := map[string]rawTagEntry{}
	for _, t := range old {
		if _, ok := byName[t.name]; !ok {
			byName[t.name] = t
		}
	}
	now := time.Now().UnixMilli()
	result := make([]json.RawMessage, 0, len(desired))
	seen := map[string]bool{}
	kept := map[string]bool{}
	for _, t := range old {
		if seen[t.name] {
			continue
		}
		for _, name := range desired {
			if name == t.name {
				result = append(result, t.raw)
				kept[name] = true
				seen[t.name] = true
				break
			}
		}
	}
	for _, name := range desired {
		if kept[name] || seen[name] {
			continue
		}
		result = append(result, newTagJSON(name, now))
		seen[name] = true
	}
	finalEntries := make([]rawTagEntry, 0, len(result))
	for _, item := range result {
		finalEntries = append(finalEntries, rawTagEntry{name: tagJSONName(item), raw: item})
	}
	if sameTagNames(old, cleanNames(finalEntries)) && len(old) == len(finalEntries) {
		return raw, false, nil
	}
	encoded, err := marshalRawArray(result)
	if err != nil {
		return nil, false, err
	}
	root["tags"] = encoded
	out, err := json.Marshal(root)
	return out, err == nil, err
}

func cleanNames(entries []rawTagEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.name)
	}
	return out
}

func samePageTags(old []rawPageTagEntry, pageID string, desired []string) bool {
	oldNames := []string{}
	for _, t := range old {
		if t.pageID == pageID {
			oldNames = append(oldNames, t.name)
		}
	}
	if len(oldNames) != len(desired) {
		return false
	}
	for i := range desired {
		if oldNames[i] != desired[i] {
			return false
		}
	}
	return true
}

func setContentPageTags(raw []byte, pageID string, tags []string) ([]byte, bool, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, false, err
	}
	desired := cleanTags(tags)
	old := decodeRawPageTags(root["pageTags"])
	if samePageTags(old, pageID, desired) {
		return raw, false, nil
	}
	now := time.Now().UnixMilli()
	result := make([]json.RawMessage, 0, len(old)+len(desired))
	kept := map[string]bool{}
	for _, t := range old {
		if t.pageID != pageID {
			result = append(result, t.raw)
			continue
		}
		if kept[t.name] {
			continue
		}
		found := false
		for _, name := range desired {
			if name == t.name {
				found = true
				break
			}
		}
		if found {
			result = append(result, t.raw)
			kept[t.name] = true
		}
	}
	for _, name := range desired {
		if kept[name] {
			continue
		}
		result = append(result, newPageTagJSON(name, pageID, now))
		kept[name] = true
	}
	encoded, err := marshalRawArray(result)
	if err != nil {
		return nil, false, err
	}
	root["pageTags"] = encoded
	out, err := json.Marshal(root)
	return out, err == nil, err
}

func renameContentTag(raw []byte, oldName, newName string) ([]byte, bool, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, false, err
	}
	now := time.Now().UnixMilli()
	changed := false

	if tk, ok := root["tags"]; ok {
		old := decodeRawTags(tk)
		result := make([]json.RawMessage, 0, len(old))
		seen := map[string]bool{}
		for _, t := range old {
			name := t.name
			if name == oldName {
				name = newName
				changed = true
			}
			if seen[name] {
				changed = true
				continue
			}
			seen[name] = true
			if name != t.name {
				result = append(result, renameTagJSON(t.raw, name, now))
			} else {
				result = append(result, t.raw)
			}
		}
		if changed {
			encoded, err := marshalRawArray(result)
			if err != nil {
				return nil, false, err
			}
			root["tags"] = encoded
		}
	}
	if pk, ok := root["pageTags"]; ok {
		old := decodeRawPageTags(pk)
		result := make([]json.RawMessage, 0, len(old))
		seen := map[string]bool{}
		pageChanged := false
		for _, t := range old {
			name := t.name
			if name == oldName {
				name = newName
				pageChanged = true
			}
			key := t.pageID + "\x00" + name
			if seen[key] {
				pageChanged = true
				continue
			}
			seen[key] = true
			if name != t.name {
				result = append(result, renameTagJSON(t.raw, name, now))
			} else {
				result = append(result, t.raw)
			}
		}
		if pageChanged {
			changed = true
			encoded, err := marshalRawArray(result)
			if err != nil {
				return nil, false, err
			}
			root["pageTags"] = encoded
		}
	}
	if !changed {
		return raw, false, nil
	}
	out, err := json.Marshal(root)
	return out, err == nil, err
}

func deleteContentTag(raw []byte, name string) ([]byte, bool, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, false, err
	}
	changed := false
	if tk, ok := root["tags"]; ok {
		old := decodeRawTags(tk)
		result := make([]json.RawMessage, 0, len(old))
		for _, t := range old {
			if t.name == name {
				changed = true
				continue
			}
			result = append(result, t.raw)
		}
		if changed {
			encoded, err := marshalRawArray(result)
			if err != nil {
				return nil, false, err
			}
			root["tags"] = encoded
		}
	}
	if pk, ok := root["pageTags"]; ok {
		old := decodeRawPageTags(pk)
		result := make([]json.RawMessage, 0, len(old))
		pageChanged := false
		for _, t := range old {
			if t.name == name {
				pageChanged = true
				continue
			}
			result = append(result, t.raw)
		}
		if pageChanged {
			changed = true
			encoded, err := marshalRawArray(result)
			if err != nil {
				return nil, false, err
			}
			root["pageTags"] = encoded
		}
	}
	if !changed {
		return raw, false, nil
	}
	out, err := json.Marshal(root)
	return out, err == nil, err
}

// touchMetadataModified bumps version and lastModified while keeping every
// unknown field of .metadata intact.
func touchMetadataModified(raw []byte) ([]byte, int, string, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, 0, "", err
	}
	version := 1
	if vRaw, ok := root["version"]; ok {
		_ = json.Unmarshal(vRaw, &version)
	}
	version++
	nowStr := models.FromTime(time.Now())
	root["version"] = marshalRaw(version)
	root["lastModified"] = marshalRaw(nowStr)
	out, err := json.Marshal(root)
	return out, version, nowStr, err
}

func findContentAndMeta(doc *models.HashDoc) (content, meta *models.HashEntry) {
	for _, f := range doc.Files {
		if f.IsContent() {
			content = f
		}
		if f.IsMetadata() {
			meta = f
		}
	}
	return
}

type contentChange struct {
	contentHash string
	contentSize int64
	metaHash    string
	metaSize    int64
	version     int
	lastMod     string
	content     []byte
	meta        []byte
}

func prepareContentChange(blobStorage *LocalBlobStorage, doc *models.HashDoc, change func([]byte) ([]byte, bool, error)) (*contentChange, bool, error) {
	contentEntry, metaEntry := findContentAndMeta(doc)
	if contentEntry == nil {
		return nil, false, errors.New("document has no content")
	}
	if metaEntry == nil {
		return nil, false, errors.New("document has no metadata")
	}
	oldContent, err := readBlobBytes(blobStorage, contentEntry.Hash)
	if err != nil {
		return nil, false, err
	}
	newContent, changed, err := change(oldContent)
	if err != nil || !changed {
		return nil, false, err
	}
	oldMeta, err := readBlobBytes(blobStorage, metaEntry.Hash)
	if err != nil {
		return nil, false, err
	}
	newMeta, version, lastMod, err := touchMetadataModified(oldMeta)
	if err != nil {
		return nil, false, err
	}
	contentHash, contentSize, err := hashBytes(newContent)
	if err != nil {
		return nil, false, err
	}
	metaHash, metaSize, err := hashBytes(newMeta)
	if err != nil {
		return nil, false, err
	}
	return &contentChange{
		contentHash: contentHash,
		contentSize: contentSize,
		metaHash:    metaHash,
		metaSize:    metaSize,
		version:     version,
		lastMod:     lastMod,
		content:     newContent,
		meta:        newMeta,
	}, true, nil
}

func commitContentChange(blobStorage *LocalBlobStorage, doc *models.HashDoc, change *contentChange) error {
	contentEntry, metaEntry := findContentAndMeta(doc)
	if contentEntry == nil || metaEntry == nil {
		return errors.New("document has no content")
	}
	if err := blobStorage.Write(change.contentHash, bytes.NewReader(change.content)); err != nil {
		return err
	}
	if err := blobStorage.Write(change.metaHash, bytes.NewReader(change.meta)); err != nil {
		return err
	}
	contentEntry.Hash = change.contentHash
	contentEntry.Size = change.contentSize
	metaEntry.Hash = change.metaHash
	metaEntry.Size = change.metaSize
	doc.MetadataFile.Version = change.version
	doc.MetadataFile.LastModified = change.lastMod
	total := int64(0)
	for _, f := range doc.Files {
		total += f.Size
	}
	doc.Size = total
	if err := doc.Rehash(); err != nil {
		return err
	}
	indexReader, err := doc.IndexReader()
	if err != nil {
		return err
	}
	return blobStorage.Write(doc.Hash, indexReader)
}

func (fs *FileSystemStorage) applyContentChange(uid, docID string, change func([]byte) ([]byte, bool, error)) error {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	blobStorage := fs.BlobStorage(uid)
	doc, err := tree.FindDoc(docID)
	if err != nil {
		return err
	}
	if _, changed, err := prepareContentChange(blobStorage, doc, change); err != nil {
		return err
	} else if !changed {
		return nil
	}
	return updateTree(tree, blobStorage, func(t *models.HashTree) error {
		d, err := t.FindDoc(docID)
		if err != nil {
			return err
		}
		ch, changed, err := prepareContentChange(blobStorage, d, change)
		if err != nil || !changed {
			return err
		}
		if err := commitContentChange(blobStorage, d, ch); err != nil {
			return err
		}
		return t.Rehash()
	})
}

func (fs *FileSystemStorage) applyAllContentChange(uid string, change func([]byte) ([]byte, bool, error)) error {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	blobStorage := fs.BlobStorage(uid)
	any := false
	for _, d := range tree.Docs {
		if _, changed, err := prepareContentChange(blobStorage, d, change); err != nil {
			return err
		} else if changed {
			any = true
			break
		}
	}
	if !any {
		return nil
	}
	return updateTree(tree, blobStorage, func(t *models.HashTree) error {
		type pending struct {
			doc    *models.HashDoc
			change *contentChange
		}
		changes := make([]pending, 0)
		for _, d := range t.Docs {
			ch, changed, err := prepareContentChange(blobStorage, d, change)
			if err != nil {
				return err
			}
			if changed {
				changes = append(changes, pending{doc: d, change: ch})
			}
		}
		for _, p := range changes {
			if err := commitContentChange(blobStorage, p.doc, p.change); err != nil {
				return err
			}
		}
		return t.Rehash()
	})
}

// SetBlobDocTags replaces the tags of a document or folder in one tree update.
func (fs *FileSystemStorage) SetBlobDocTags(uid, docID string, tags []string) error {
	return fs.applyContentChange(uid, docID, func(raw []byte) ([]byte, bool, error) {
		return setContentDocTags(raw, tags)
	})
}

// SetBlobPageTags replaces the tags of a single page in one tree update.
func (fs *FileSystemStorage) SetBlobPageTags(uid, docID, pageID string, tags []string) error {
	return fs.applyContentChange(uid, docID, func(raw []byte) ([]byte, bool, error) {
		return setContentPageTags(raw, pageID, tags)
	})
}

// RenameBlobTag renames a tag on every document and page in one tree update.
func (fs *FileSystemStorage) RenameBlobTag(uid, oldName, newName string) error {
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == "" || newName == "" {
		return errors.New("tag name is required")
	}
	if oldName == newName {
		return nil
	}
	return fs.applyAllContentChange(uid, func(raw []byte) ([]byte, bool, error) {
		return renameContentTag(raw, oldName, newName)
	})
}

// DeleteBlobTag removes a tag from every document and page in one tree update.
func (fs *FileSystemStorage) DeleteBlobTag(uid, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("tag name is required")
	}
	return fs.applyAllContentChange(uid, func(raw []byte) ([]byte, bool, error) {
		return deleteContentTag(raw, name)
	})
}
