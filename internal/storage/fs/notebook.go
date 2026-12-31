package fs

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/rm6"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
	"github.com/google/uuid"
)

// blankRMPage returns an empty v6 page with the default layer scene.
func blankRMPage() ([]byte, error) {
	var authorUUID [16]byte
	authorUUID[15] = 1
	doc := &rm6.Document{Blocks: []rm6.Block{
		&rm6.AuthorIdsBlock{
			Header:  rm6.BlockHeader{BlockType: 9, MinVersion: 1, CurrentVersion: 1},
			Authors: []rm6.AuthorID{{ID: 1, UUID: authorUUID}},
		},
		&rm6.MigrationInfoBlock{
			Header:      rm6.BlockHeader{BlockType: 0, MinVersion: 1, CurrentVersion: 1},
			MigrationID: rm6.CrdtId{Part1: 1, Part2: 1},
			IsDevice:    true,
		},
		&rm6.PageInfoBlock{
			Header:         rm6.BlockHeader{BlockType: 10, MinVersion: 0, CurrentVersion: 1},
			LoadsCount:     1,
			TextCharsCount: 1,
			TextLinesCount: 1,
			HasTypeFolio:   true,
		},
		&rm6.SceneTreeBlock{
			Header:   rm6.BlockHeader{BlockType: 1, MinVersion: 1, CurrentVersion: 1},
			TreeID:   rm6.CrdtId{Part1: 0, Part2: 11},
			NodeID:   rm6.CrdtId{Part1: 0, Part2: 0},
			IsUpdate: true,
			ParentID: rm6.CrdtId{Part1: 0, Part2: 1},
		},
		&rm6.TreeNodeBlock{
			Header: rm6.BlockHeader{BlockType: 2, MinVersion: 1, CurrentVersion: 2},
			Group: rm6.Group{
				NodeID:  rm6.CrdtId{Part1: 0, Part2: 1},
				Label:   rm6.Lww[string]{Timestamp: rm6.CrdtId{}},
				Visible: rm6.Lww[bool]{Timestamp: rm6.CrdtId{}, Value: true},
			},
		},
		&rm6.TreeNodeBlock{
			Header: rm6.BlockHeader{BlockType: 2, MinVersion: 1, CurrentVersion: 2},
			Group: rm6.Group{
				NodeID:  rm6.CrdtId{Part1: 0, Part2: 11},
				Label:   rm6.Lww[string]{Timestamp: rm6.CrdtId{Part1: 0, Part2: 12}, Value: "Layer 1"},
				Visible: rm6.Lww[bool]{Timestamp: rm6.CrdtId{}, Value: true},
			},
		},
		&rm6.GroupItemBlock{
			Header: rm6.BlockHeader{BlockType: 4, MinVersion: 1, CurrentVersion: 1},
			Item: rm6.SceneItemBase{
				ParentID: rm6.CrdtId{Part1: 0, Part2: 1},
				ItemID:   rm6.CrdtId{Part1: 0, Part2: 13},
				LeftID:   rm6.CrdtId{},
				RightID:  rm6.CrdtId{},
				HasValue: true,
				ItemType: 2,
			},
			NodeID: rm6.CrdtId{Part1: 0, Part2: 11},
		},
	}}
	return doc.Write()
}

func cleanTags(tags []string) []string {
	seen := make(map[string]bool, len(tags))
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	return out
}

func tagObjects(tags []string) []map[string]any {
	now := time.Now().UnixMilli()
	clean := cleanTags(tags)
	out := make([]map[string]any, 0, len(clean))
	for _, tag := range clean {
		out = append(out, map[string]any{"name": tag, "timestamp": now})
	}
	return out
}

func notebookContent(pageID string, tags []string, rmSize int) ([]byte, error) {
	content := map[string]any{
		"cPages": map[string]any{
			"lastOpened": map[string]any{"timestamp": "1:1", "value": pageID},
			"original":   map[string]any{"timestamp": "0:0", "value": -1},
			"pages": []any{map[string]any{
				"id":       pageID,
				"idx":      map[string]any{"timestamp": "1:2", "value": "baa"},
				"template": map[string]any{"timestamp": "1:1", "value": "Blank"},
			}},
			"uuids": []any{map[string]any{
				"first":  "00000000-0000-0000-0000-000000000001",
				"second": 1,
			}},
		},
		"coverPageNumber":  -1,
		"documentMetadata": map[string]any{},
		"extraMetadata":    map[string]any{},
		"fileType":         "notebook",
		"fontName":         "",
		"formatVersion":    2,
		"lineHeight":       -1,
		"margins":          125,
		"orientation":      "portrait",
		"pageCount":        1,
		"pageTags":         []any{},
		"sizeInBytes":      strconv.Itoa(rmSize),
		"tags":             tagObjects(tags),
		"textAlignment":    "justify",
		"textScale":        1,
		"zoomMode":         "bestFit",
	}
	return json.Marshal(content)
}

func hashBytes(data []byte) (string, int64, error) {
	return models.Hash(bytes.NewReader(data))
}

func writeNewBlob(blobStorage *LocalBlobStorage, data []byte) (string, int64, error) {
	hash, size, err := hashBytes(data)
	if err != nil {
		return "", 0, err
	}
	if err := blobStorage.Write(hash, bytes.NewReader(data)); err != nil {
		return "", 0, err
	}
	return hash, size, nil
}

func readBlobBytes(blobStorage *LocalBlobStorage, hash string) ([]byte, error) {
	r, err := blobStorage.GetReader(hash)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// CreateBlobNotebook creates a blank formatVersion 2 v6 notebook with one page.
func (fs *FileSystemStorage) CreateBlobNotebook(uid, name, parent string) (*storage.Document, error) {
	docID := uuid.NewString()
	pageID := uuid.NewString()
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return nil, err
	}
	blobStorage := fs.BlobStorage(uid)

	now := time.Now()
	nowStr := models.FromTime(now)
	metadata := models.MetadataFile{
		DocumentName:     name,
		CollectionType:   common.DocumentType,
		Parent:           parent,
		Version:          1,
		CreatedTime:      nowStr,
		LastModified:     nowStr,
		LastOpened:       nowStr,
		LastOpenedPage:   0,
		Synced:           true,
		MetadataModified: true,
	}
	metaReader, metaHash, metaSize, err := createMetadataFile(metadata)
	if err != nil {
		return nil, err
	}
	if err := blobStorage.Write(metaHash, metaReader); err != nil {
		return nil, err
	}

	rmBytes, err := blankRMPage()
	if err != nil {
		return nil, err
	}
	contentBytes, err := notebookContent(pageID, nil, len(rmBytes))
	if err != nil {
		return nil, err
	}
	contentHash, contentSize, err := writeNewBlob(blobStorage, contentBytes)
	if err != nil {
		return nil, err
	}
	rmHash, rmSize, err := writeNewBlob(blobStorage, rmBytes)
	if err != nil {
		return nil, err
	}

	hashDoc := models.NewHashDocWithMeta(docID, metadata)
	hashDoc.PayloadType = "notebook"
	for _, entry := range []*models.HashEntry{
		models.NewHashEntry(metaHash, docID+storage.MetadataFileExt, metaSize),
		models.NewHashEntry(contentHash, docID+storage.ContentFileExt, contentSize),
		models.NewHashEntry(rmHash, docID+"/"+pageID+storage.RmFileExt, rmSize),
	} {
		if err := hashDoc.AddFile(entry); err != nil {
			return nil, err
		}
	}
	indexReader, err := hashDoc.IndexReader()
	if err != nil {
		return nil, err
	}
	if err := blobStorage.Write(hashDoc.Hash, indexReader); err != nil {
		return nil, err
	}
	if err := updateTree(tree, blobStorage, func(t *models.HashTree) error {
		return t.Add(hashDoc)
	}); err != nil {
		return nil, err
	}

	return &storage.Document{
		ID:      docID,
		Type:    common.DocumentType,
		Parent:  parent,
		Name:    name,
		Version: 1,
	}, nil
}

func lwwValueString(raw json.RawMessage) string {
	var obj struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}
	var s string
	if json.Unmarshal(obj.Value, &s) == nil {
		return s
	}
	return ""
}

func nextPageIdx(pages []json.RawMessage) string {
	best := ""
	for _, raw := range pages {
		var page struct {
			Idx json.RawMessage `json:"idx"`
		}
		if json.Unmarshal(raw, &page) != nil || len(page.Idx) == 0 {
			continue
		}
		v := lwwValueString(page.Idx)
		if v != "" && v > best {
			best = v
		}
	}
	if best == "" {
		return "baa"
	}
	chars := []byte(best)
	for i := len(chars) - 1; i >= 0; i-- {
		if chars[i] < 'z' {
			chars[i]++
			return string(chars)
		}
		chars[i] = 'a'
	}
	return "b" + string(chars)
}

func parseSizeInBytes(raw json.RawMessage) int64 {
	s := strings.TrimSpace(string(raw))
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var str string
		if json.Unmarshal(raw, &str) == nil {
			s = str
		}
	}
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// appendPageContent adds a page to .content while keeping every unknown field.
func appendPageContent(raw []byte, pageID string, rmSize int) ([]byte, int, int, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, 0, 0, err
	}
	newSize := parseSizeInBytes(root["sizeInBytes"]) + int64(rmSize)
	if encoded, err := json.Marshal(strconv.FormatInt(newSize, 10)); err == nil {
		root["sizeInBytes"] = encoded
	}

	if cpRaw, ok := root["cPages"]; ok && len(bytes.TrimSpace(cpRaw)) > 0 && string(bytes.TrimSpace(cpRaw)) != "null" {
		var cPages map[string]json.RawMessage
		if err := json.Unmarshal(cpRaw, &cPages); err != nil {
			return nil, 0, 0, err
		}
		var pages []json.RawMessage
		if pRaw, ok := cPages["pages"]; ok {
			if err := json.Unmarshal(pRaw, &pages); err != nil {
				return nil, 0, 0, err
			}
		}
		pageJSON, err := json.Marshal(map[string]any{
			"id":       pageID,
			"idx":      map[string]any{"timestamp": "1:2", "value": nextPageIdx(pages)},
			"template": map[string]any{"timestamp": "1:1", "value": "Blank"},
		})
		if err != nil {
			return nil, 0, 0, err
		}
		pages = append(pages, pageJSON)
		pagesRaw, err := json.Marshal(pages)
		if err != nil {
			return nil, 0, 0, err
		}
		cPages["pages"] = pagesRaw
		lastOpened, _ := json.Marshal(map[string]any{"timestamp": "1:1", "value": pageID})
		cPages["lastOpened"] = lastOpened
		cpOut, err := json.Marshal(cPages)
		if err != nil {
			return nil, 0, 0, err
		}
		root["cPages"] = cpOut
		countRaw, _ := json.Marshal(len(pages))
		root["pageCount"] = countRaw
		out, err := json.Marshal(root)
		if err != nil {
			return nil, 0, 0, err
		}
		return out, len(pages), len(pages), nil
	}

	// formatVersion 1 documents store a plain pages array.
	var pages []json.RawMessage
	if pRaw, ok := root["pages"]; ok {
		if err := json.Unmarshal(pRaw, &pages); err != nil {
			return nil, 0, 0, err
		}
	}
	pageJSON, _ := json.Marshal(pageID)
	pages = append(pages, pageJSON)
	pagesRaw, _ := json.Marshal(pages)
	root["pages"] = pagesRaw
	countRaw, _ := json.Marshal(len(pages))
	root["pageCount"] = countRaw
	out, err := json.Marshal(root)
	if err != nil {
		return nil, 0, 0, err
	}
	return out, len(pages), len(pages), nil
}

// touchMetadata updates modification time and last page, keeping unknown fields.
func touchMetadata(raw []byte, pageIndex int) ([]byte, int, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, 0, err
	}
	version := 1
	if vRaw, ok := root["version"]; ok {
		_ = json.Unmarshal(vRaw, &version)
	}
	version++
	nowStr := models.FromTime(time.Now())
	encodedVersion, _ := json.Marshal(version)
	encodedTime, _ := json.Marshal(nowStr)
	encodedPage, _ := json.Marshal(pageIndex)
	root["version"] = encodedVersion
	root["lastModified"] = encodedTime
	root["lastOpened"] = encodedTime
	root["lastOpenedPage"] = encodedPage
	out, err := json.Marshal(root)
	return out, version, err
}

// AppendBlobPage appends a blank v6 page to an existing document.
func (fs *FileSystemStorage) AppendBlobPage(uid, docID string) (pageID string, pageNumber int, pageCount int, err error) {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return "", 0, 0, err
	}
	doc, err := tree.FindDoc(docID)
	if err != nil {
		return "", 0, 0, err
	}
	if doc.MetadataFile.CollectionType == common.CollectionType {
		return "", 0, 0, errors.New("cannot add a page to a folder")
	}
	var metaEntry, contentEntry *models.HashEntry
	for _, entry := range doc.Files {
		if entry.IsMetadata() {
			metaEntry = entry
		}
		if entry.IsContent() {
			contentEntry = entry
		}
	}
	if metaEntry == nil || contentEntry == nil {
		return "", 0, 0, errors.New("document has no content")
	}
	blobStorage := fs.BlobStorage(uid)
	contentBytes, err := readBlobBytes(blobStorage, contentEntry.Hash)
	if err != nil {
		return "", 0, 0, err
	}
	metaBytes, err := readBlobBytes(blobStorage, metaEntry.Hash)
	if err != nil {
		return "", 0, 0, err
	}

	newPageID := uuid.NewString()
	rmBytes, err := blankRMPage()
	if err != nil {
		return "", 0, 0, err
	}
	newContent, pageNumber, pageCount, err := appendPageContent(contentBytes, newPageID, len(rmBytes))
	if err != nil {
		return "", 0, 0, err
	}
	newMeta, version, err := touchMetadata(metaBytes, pageNumber-1)
	if err != nil {
		return "", 0, 0, err
	}
	contentHash, contentSize, err := writeNewBlob(blobStorage, newContent)
	if err != nil {
		return "", 0, 0, err
	}
	rmHash, rmSize, err := writeNewBlob(blobStorage, rmBytes)
	if err != nil {
		return "", 0, 0, err
	}
	metaHash, metaSize, err := writeNewBlob(blobStorage, newMeta)
	if err != nil {
		return "", 0, 0, err
	}

	rmEntryName := docID + "/" + newPageID + storage.RmFileExt
	nowStr := models.FromTime(time.Now())
	err = updateTree(tree, blobStorage, func(t *models.HashTree) error {
		d, err := t.FindDoc(docID)
		if err != nil {
			return err
		}
		var mEntry, cEntry *models.HashEntry
		for _, entry := range d.Files {
			if entry.IsMetadata() {
				mEntry = entry
			}
			if entry.IsContent() {
				cEntry = entry
			}
		}
		if mEntry == nil || cEntry == nil {
			return errors.New("document has no content")
		}
		mEntry.Hash = metaHash
		mEntry.Size = metaSize
		cEntry.Hash = contentHash
		cEntry.Size = contentSize
		found := false
		for _, entry := range d.Files {
			if entry.EntryName == rmEntryName {
				entry.Hash = rmHash
				entry.Size = rmSize
				found = true
				break
			}
		}
		if !found {
			d.Files = append(d.Files, models.NewHashEntry(rmHash, rmEntryName, rmSize))
		}
		d.MetadataFile.Version = version
		d.MetadataFile.LastModified = nowStr
		d.MetadataFile.LastOpened = nowStr
		d.MetadataFile.LastOpenedPage = pageNumber - 1
		totalSize := int64(0)
		for _, entry := range d.Files {
			totalSize += entry.Size
		}
		d.Size = totalSize
		if err := d.Rehash(); err != nil {
			return err
		}
		indexReader, err := d.IndexReader()
		if err != nil {
			return err
		}
		if err := blobStorage.Write(d.Hash, indexReader); err != nil {
			return err
		}
		return t.Rehash()
	})
	if err != nil {
		return "", 0, 0, err
	}
	return newPageID, pageNumber, pageCount, nil
}

// CreateBlobFolderWithTags creates a folder and stores its tags in .content.
func (fs *FileSystemStorage) CreateBlobFolderWithTags(uid, foldername, parent string, tags []string) (*storage.Document, error) {
	docID := uuid.NewString()
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return nil, err
	}
	blobStorage := fs.BlobStorage(uid)
	now := time.Now()
	nowStr := models.FromTime(now)
	metadata := models.MetadataFile{
		DocumentName:     foldername,
		CollectionType:   common.CollectionType,
		Parent:           parent,
		Version:          1,
		CreatedTime:      nowStr,
		LastModified:     nowStr,
		LastOpened:       "0",
		Synced:           true,
		MetadataModified: true,
	}
	metaReader, metaHash, metaSize, err := createMetadataFile(metadata)
	if err != nil {
		return nil, err
	}
	if err := blobStorage.Write(metaHash, metaReader); err != nil {
		return nil, err
	}
	contentBytes, err := json.Marshal(map[string]any{"tags": tagObjects(tags)})
	if err != nil {
		return nil, err
	}
	contentHash, contentSize, err := writeNewBlob(blobStorage, contentBytes)
	if err != nil {
		return nil, err
	}

	hashDoc := models.NewHashDocWithMeta(docID, metadata)
	for _, entry := range []*models.HashEntry{
		models.NewHashEntry(metaHash, docID+storage.MetadataFileExt, metaSize),
		models.NewHashEntry(contentHash, docID+storage.ContentFileExt, contentSize),
	} {
		if err := hashDoc.AddFile(entry); err != nil {
			return nil, err
		}
	}
	indexReader, err := hashDoc.IndexReader()
	if err != nil {
		return nil, err
	}
	if err := blobStorage.Write(hashDoc.Hash, indexReader); err != nil {
		return nil, err
	}
	if err := updateTree(tree, blobStorage, func(t *models.HashTree) error {
		return t.Add(hashDoc)
	}); err != nil {
		return nil, err
	}
	return &storage.Document{
		ID:      docID,
		Type:    common.CollectionType,
		Parent:  parent,
		Name:    foldername,
		Version: 1,
	}, nil
}
