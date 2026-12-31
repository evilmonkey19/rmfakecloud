package fs

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/ddvk/rmfakecloud/internal/config"
)

func TestPatchProgressMetadataKeepsUnknownFields(t *testing.T) {
	raw := []byte(`{"visibleName":"Notes","type":"DocumentType","lastOpened":"1","lastOpenedPage":0,"version":3,"futureField":{"nested":[1,2,3]},"keep":"yes"}`)
	now := time.UnixMilli(1700000000123).UTC()
	out, err := patchProgressMetadata(raw, 5, now)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(out, &obj); err != nil {
		t.Fatal(err)
	}
	if string(obj["futureField"]) != `{"nested":[1,2,3]}` {
		t.Fatalf("futureField changed: %s", obj["futureField"])
	}
	if string(obj["keep"]) != `"yes"` {
		t.Fatalf("keep changed: %s", obj["keep"])
	}
	var page int
	if err := json.Unmarshal(obj["lastOpenedPage"], &page); err != nil || page != 5 {
		t.Fatalf("lastOpenedPage=%s err=%v", obj["lastOpenedPage"], err)
	}
	var opened string
	if err := json.Unmarshal(obj["lastOpened"], &opened); err != nil || opened != "1700000000123" {
		t.Fatalf("lastOpened=%s err=%v", obj["lastOpened"], err)
	}
	var version int
	if err := json.Unmarshal(obj["version"], &version); err != nil || version != 4 {
		t.Fatalf("version=%s err=%v", obj["version"], err)
	}
	if string(obj["visibleName"]) != `"Notes"` {
		t.Fatalf("visibleName changed: %s", obj["visibleName"])
	}
}

func makeProgressTestDoc(t *testing.T, docID, name string) []byte {
	t.Helper()
	meta := `{"createdTime":"1","deleted":false,"lastModified":"2","lastOpened":"3","lastOpenedPage":0,"metadatamodified":false,"modified":false,"parent":"","pinned":false,"synced":true,"type":"DocumentType","version":1,"visibleName":"` + name + `","futureField":{"nested":[1,2,3]},"keep":"yes"}`
	content := `{"fileType":"notebook","formatVersion":1,"pages":["page-1"]}`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string][]byte{
		docID + ".metadata":  []byte(meta),
		docID + ".content":   []byte(content),
		docID + "/page-1.rm": []byte(""),
	}
	for n, data := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newProgressTestStorage(t *testing.T) (*FileSystemStorage, string) {
	t.Helper()
	cfg := &config.Config{DataDir: t.TempDir(), HashSchemaVersion: "4"}
	fs := NewStorage(cfg)
	uid := "alice"
	if err := os.MkdirAll(fs.getUserBlobPath(uid), 0700); err != nil {
		t.Fatal(err)
	}
	if err := fs.CreateEmptyRoot(uid); err != nil {
		t.Fatal(err)
	}
	return fs, uid
}

func TestUpdateBlobDocumentProgressPreservesMetadataAndTree(t *testing.T) {
	fs, uid := newProgressTestStorage(t)
	docID := "11111111-2222-4333-8444-555555555555"
	if _, err := fs.CreateBlobDocument(uid, "Notes.rmdoc", "", bytes.NewReader(makeProgressTestDoc(t, docID, "Notes"))); err != nil {
		t.Fatal(err)
	}
	treeBefore, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	docBefore, err := treeBefore.FindDoc(docID)
	if err != nil {
		t.Fatal(err)
	}
	var contentHashBefore string
	for _, f := range docBefore.Files {
		if f.IsContent() {
			contentHashBefore = f.Hash
		}
	}

	if err := fs.UpdateBlobDocumentProgress(uid, docID, 5); err != nil {
		t.Fatal(err)
	}
	// Drop the cache so the updated root index is read back from disk.
	if err := os.Remove(path.Join(fs.getUserPath(uid), cachedTreeName)); err != nil {
		t.Fatal(err)
	}

	treeAfter, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	if treeAfter.Generation != treeBefore.Generation+1 {
		t.Fatalf("generation %d -> %d", treeBefore.Generation, treeAfter.Generation)
	}
	rootHash := treeAfter.Hash
	if err := treeAfter.Rehash(); err != nil {
		t.Fatal(err)
	}
	if treeAfter.Hash != rootHash {
		t.Fatalf("root hash is not rehash of docs")
	}
	docAfter, err := treeAfter.FindDoc(docID)
	if err != nil {
		t.Fatal(err)
	}
	var metaHash, contentHashAfter string
	for _, f := range docAfter.Files {
		if f.IsMetadata() {
			metaHash = f.Hash
		}
		if f.IsContent() {
			contentHashAfter = f.Hash
		}
	}
	if contentHashAfter != contentHashBefore {
		t.Fatalf("content hash changed")
	}
	raw, err := fs.readBlobBytes(uid, metaHash)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	if string(obj["futureField"]) != `{"nested":[1,2,3]}` || string(obj["keep"]) != `"yes"` {
		t.Fatalf("unknown metadata fields lost: %s", raw)
	}
	var page int
	if err := json.Unmarshal(obj["lastOpenedPage"], &page); err != nil || page != 5 {
		t.Fatalf("lastOpenedPage=%s err=%v", obj["lastOpenedPage"], err)
	}
	var opened string
	if err := json.Unmarshal(obj["lastOpened"], &opened); err != nil {
		t.Fatalf("lastOpened=%s", obj["lastOpened"])
	}
	if n, err := strconv.ParseInt(opened, 10, 64); err != nil || n <= 0 {
		t.Fatalf("lastOpened not a millis string: %q", opened)
	}
}

func TestUpdateBlobDocumentProgressConcurrent(t *testing.T) {
	fs, uid := newProgressTestStorage(t)
	docs := []string{
		"11111111-2222-4333-8444-555555555555",
		"22222222-3333-4444-8555-666666666666",
		"33333333-4444-4555-8666-777777777777",
	}
	for i, id := range docs {
		name := "Notes " + strconv.Itoa(i)
		if _, err := fs.CreateBlobDocument(uid, name+".rmdoc", "", bytes.NewReader(makeProgressTestDoc(t, id, name))); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	errs := make(chan error, len(docs))
	for i, id := range docs {
		wg.Add(1)
		go func(page int, docID string) {
			defer wg.Done()
			errs <- fs.UpdateBlobDocumentProgress(uid, docID, page)
		}(i+3, id)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-ctx.Done():
		t.Fatal("concurrent progress updates timed out")
	case <-done:
	}
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("progress update failed: %v", err)
		}
	}

	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range docs {
		doc, err := tree.FindDoc(id)
		if err != nil {
			t.Fatal(err)
		}
		var metaHash string
		for _, f := range doc.Files {
			if f.IsMetadata() {
				metaHash = f.Hash
			}
		}
		raw, err := fs.readBlobBytes(uid, metaHash)
		if err != nil {
			t.Fatal(err)
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			t.Fatal(err)
		}
		var page int
		if err := json.Unmarshal(obj["lastOpenedPage"], &page); err != nil || page != i+3 {
			t.Fatalf("doc %d lastOpenedPage=%s err=%v", i, obj["lastOpenedPage"], err)
		}
	}
}
