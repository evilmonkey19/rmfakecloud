package fs

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/config"
	"github.com/ddvk/rmfakecloud/internal/docview"
	"github.com/ddvk/rmfakecloud/internal/rm6"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

func newNotebookTestStorage(t *testing.T) (*FileSystemStorage, string) {
	t.Helper()
	cfg := &config.Config{DataDir: t.TempDir(), HashSchemaVersion: "4"}
	fs := NewStorage(cfg)
	uid := "alice"
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, userDir, uid, SyncFolder), 0700); err != nil {
		t.Fatal(err)
	}
	if err := fs.CreateEmptyRoot(uid); err != nil {
		t.Fatal(err)
	}
	return fs, uid
}

func entryBySuffix(doc *models.HashDoc, suffix string) *models.HashEntry {
	for _, entry := range doc.Files {
		if len(entry.EntryName) >= len(suffix) && entry.EntryName[len(entry.EntryName)-len(suffix):] == suffix {
			return entry
		}
	}
	return nil
}

func readDocBlob(t *testing.T, fs *FileSystemStorage, uid, hash string) []byte {
	t.Helper()
	data, err := readBlobBytes(fs.BlobStorage(uid), hash)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCreateBlobNotebookValidV6(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	doc, err := fs.CreateBlobNotebook(uid, "My notebook", "")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Name != "My notebook" || doc.Type != common.DocumentType || doc.Parent != "" {
		t.Fatalf("doc = %+v", doc)
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	hashDoc, err := tree.FindDoc(doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if hashDoc.MetadataFile.DocumentName != "My notebook" || hashDoc.MetadataFile.CollectionType != common.DocumentType {
		t.Fatalf("metadata = %+v", hashDoc.MetadataFile)
	}
	contentEntry := entryBySuffix(hashDoc, storage.ContentFileExt)
	if contentEntry == nil {
		t.Fatal("missing content entry")
	}
	content, err := docview.ParseContent(readDocBlob(t, fs, uid, contentEntry.Hash))
	if err != nil {
		t.Fatal(err)
	}
	if content.FileType != "notebook" || content.FormatVersion != 2 || len(content.Pages) != 1 || content.Pages[0].Template != "Blank" {
		t.Fatalf("content = %+v", content)
	}
	pageID := content.Pages[0].ID
	rmEntry := entryBySuffix(hashDoc, "/"+pageID+storage.RmFileExt)
	if rmEntry == nil {
		t.Fatalf("missing page entry for %s in %+v", pageID, hashDoc.Files)
	}
	rmBytes := readDocBlob(t, fs, uid, rmEntry.Hash)
	parsed, err := rm6.Parse(rmBytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Blocks) < 7 {
		t.Fatalf("blank page has %d blocks", len(parsed.Blocks))
	}
	lines := 0
	parsed.Scene().WalkVisible(func(child *rm6.SceneChild) bool {
		if child.Line != nil {
			lines++
		}
		return true
	})
	if lines != 0 {
		t.Fatalf("blank page has %d lines", lines)
	}
	// The root hash must match the document index and load back from blobs.
	entries := make([]*models.HashEntry, 0, len(tree.Docs))
	for _, d := range tree.Docs {
		entries = append(entries, &d.HashEntry)
	}
	wantHash, err := models.HashEntries(entries)
	if err != nil || tree.Hash != wantHash {
		t.Fatalf("root hash = %s, want %s (%v)", tree.Hash, wantHash, err)
	}
	rebuilt, err := models.BuildTree(fs.BlobStorage(uid))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rebuilt.FindDoc(doc.ID); err != nil {
		t.Fatalf("rebuilt tree missing doc: %v", err)
	}
}

func TestAppendBlobPageUpdatesContentMetadataAndTree(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	doc, err := fs.CreateBlobNotebook(uid, "Quick sheets", "")
	if err != nil {
		t.Fatal(err)
	}
	pageID, pageNumber, pageCount, err := fs.AppendBlobPage(uid, doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if pageID == "" || pageNumber != 2 || pageCount != 2 {
		t.Fatalf("append returned pageID=%q number=%d count=%d", pageID, pageNumber, pageCount)
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	hashDoc, err := tree.FindDoc(doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	contentEntry := entryBySuffix(hashDoc, storage.ContentFileExt)
	content, err := docview.ParseContent(readDocBlob(t, fs, uid, contentEntry.Hash))
	if err != nil {
		t.Fatal(err)
	}
	if content.FormatVersion != 2 || len(content.Pages) != 2 || content.Pages[0].ID == content.Pages[1].ID {
		t.Fatalf("content after append = %+v", content)
	}
	if entryBySuffix(hashDoc, "/"+pageID+storage.RmFileExt) == nil {
		t.Fatal("new page rm entry missing")
	}
	metaEntry := entryBySuffix(hashDoc, storage.MetadataFileExt)
	var meta map[string]json.RawMessage
	if err := json.Unmarshal(readDocBlob(t, fs, uid, metaEntry.Hash), &meta); err != nil {
		t.Fatal(err)
	}
	var lastPage int
	if err := json.Unmarshal(meta["lastOpenedPage"], &lastPage); err != nil || lastPage != 1 {
		t.Fatalf("lastOpenedPage = %s (%v)", meta["lastOpenedPage"], err)
	}
	var version int
	if err := json.Unmarshal(meta["version"], &version); err != nil || version != 2 {
		t.Fatalf("version = %s (%v)", meta["version"], err)
	}
	if hashDoc.DocumentName != "Quick sheets" || hashDoc.LastOpenedPage != 1 || hashDoc.Version != 2 {
		t.Fatalf("in-memory metadata = %+v", hashDoc.MetadataFile)
	}
	entries := make([]*models.HashEntry, 0, len(tree.Docs))
	for _, d := range tree.Docs {
		entries = append(entries, &d.HashEntry)
	}
	wantHash, err := models.HashEntries(entries)
	if err != nil || tree.Hash != wantHash {
		t.Fatalf("root hash = %s, want %s (%v)", tree.Hash, wantHash, err)
	}
	if _, err := models.BuildTree(fs.BlobStorage(uid)); err != nil {
		t.Fatal(err)
	}
}

func TestCreateBlobFolderWithTags(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	doc, err := fs.CreateBlobFolderWithTags(uid, "Projects", "parent-1", []string{"Work", "Ideas", "Work", " "})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Type != common.CollectionType || doc.Parent != "parent-1" || doc.Name != "Projects" {
		t.Fatalf("doc = %+v", doc)
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	hashDoc, err := tree.FindDoc(doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	contentEntry := entryBySuffix(hashDoc, storage.ContentFileExt)
	if contentEntry == nil {
		t.Fatal("folder missing content entry")
	}
	content, err := docview.ParseContent(readDocBlob(t, fs, uid, contentEntry.Hash))
	if err != nil {
		t.Fatal(err)
	}
	if len(content.DocTags) != 2 || content.DocTags[0] != "Work" || content.DocTags[1] != "Ideas" {
		t.Fatalf("tags = %+v", content.DocTags)
	}
	if _, _, _, err := fs.AppendBlobPage(uid, doc.ID); err == nil {
		t.Fatal("appending a page to a folder should fail")
	}
}

func TestAppendPageContentPreservesUnknownFields(t *testing.T) {
	raw := []byte(`{"fileType":"notebook","formatVersion":2,"futureRoot":{"n":1},"pageCount":1,"sizeInBytes":"10","cPages":{"lastOpened":{"timestamp":"1:1","value":"p1"},"original":{"timestamp":"0:0","value":-1},"futureCPage":"keep","pages":[{"id":"p1","idx":{"timestamp":"1:2","value":"baa"},"template":{"timestamp":"1:1","value":"Blank"},"futurePage":true}]},"tags":[{"name":"T"}]}`)
	out, pageNumber, pageCount, err := appendPageContent(raw, "p2", 20)
	if err != nil {
		t.Fatal(err)
	}
	if pageNumber != 2 || pageCount != 2 {
		t.Fatalf("pageNumber=%d pageCount=%d", pageNumber, pageCount)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(out, &root); err != nil {
		t.Fatal(err)
	}
	if string(bytes.TrimSpace(root["futureRoot"])) != `{"n":1}` {
		t.Fatalf("futureRoot = %s", root["futureRoot"])
	}
	if string(bytes.TrimSpace(root["tags"])) != `[{"name":"T"}]` {
		t.Fatalf("tags = %s", root["tags"])
	}
	if string(bytes.TrimSpace(root["sizeInBytes"])) != `"30"` {
		t.Fatalf("sizeInBytes = %s", root["sizeInBytes"])
	}
	var cp map[string]json.RawMessage
	if err := json.Unmarshal(root["cPages"], &cp); err != nil {
		t.Fatal(err)
	}
	if string(bytes.TrimSpace(cp["futureCPage"])) != `"keep"` {
		t.Fatalf("futureCPage = %s", cp["futureCPage"])
	}
	var pages []json.RawMessage
	if err := json.Unmarshal(cp["pages"], &pages); err != nil || len(pages) != 2 {
		t.Fatalf("pages = %s (%v)", cp["pages"], err)
	}
	var first, second map[string]json.RawMessage
	_ = json.Unmarshal(pages[0], &first)
	_ = json.Unmarshal(pages[1], &second)
	if string(bytes.TrimSpace(first["futurePage"])) != `true` {
		t.Fatalf("futurePage = %s", first["futurePage"])
	}
	if string(second["id"]) != `"p2"` {
		t.Fatalf("new page id = %s", second["id"])
	}
	var idx struct {
		Value string `json:"value"`
	}
	_ = json.Unmarshal(second["idx"], &idx)
	if idx.Value != "bab" {
		t.Fatalf("new page idx = %q", idx.Value)
	}
}

func TestTouchMetadataPreservesUnknownFields(t *testing.T) {
	raw := []byte(`{"visibleName":"Keep","version":1,"future":{"x":1},"lastOpenedPage":0}`)
	out, version, err := touchMetadata(raw, 3)
	if err != nil {
		t.Fatal(err)
	}
	if version != 2 {
		t.Fatalf("version=%d", version)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(out, &root); err != nil {
		t.Fatal(err)
	}
	if string(bytes.TrimSpace(root["future"])) != `{"x":1}` {
		t.Fatalf("future = %s", root["future"])
	}
	if string(bytes.TrimSpace(root["visibleName"])) != `"Keep"` {
		t.Fatalf("visibleName = %s", root["visibleName"])
	}
	if string(bytes.TrimSpace(root["lastOpenedPage"])) != `3` {
		t.Fatalf("lastOpenedPage = %s", root["lastOpenedPage"])
	}
}
