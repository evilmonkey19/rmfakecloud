package fs

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/rm6"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

func makeTextEditRMDoc(t *testing.T, docID, pageID string) []byte {
	t.Helper()
	rmBytes, err := blankRMPage()
	if err != nil {
		t.Fatal(err)
	}
	meta := `{"createdTime":"1","deleted":false,"lastModified":"2","lastOpened":"3","lastOpenedPage":0,"metadatamodified":false,"modified":false,"parent":"","pinned":false,"synced":true,"type":"DocumentType","version":1,"visibleName":"Notes","futureMeta":{"keep":true}}`
	content := `{"fileType":"notebook","formatVersion":2,"futureRoot":"keep","sizeInBytes":"100","cPages":{"lastOpened":{"timestamp":"1:1","value":"` + pageID + `"},"original":{"timestamp":"0:0","value":-1},"pages":[{"id":"` + pageID + `","idx":{"timestamp":"1:2","value":"baa"},"template":{"timestamp":"1:1","value":"Blank"}}]}}`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range map[string][]byte{
		docID + ".metadata":          []byte(meta),
		docID + ".content":           []byte(content),
		docID + "/" + pageID + ".rm": rmBytes,
	} {
		w, err := zw.Create(name)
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

func TestSaveBlobPageTextUpdatesTreeAndPreservesJSON(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	docID := "11111111-2222-4333-8444-555555555555"
	pageID := "aaaaaaaa-2222-4333-8444-555555555555"
	if _, err := fs.CreateBlobDocument(uid, "Notes.rmdoc", "", bytes.NewReader(makeTextEditRMDoc(t, docID, pageID))); err != nil {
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
	pageEntry := entryBySuffix(docBefore, "/"+pageID+storage.RmFileExt)
	if pageEntry == nil {
		t.Fatal("missing page entry")
	}
	oldHash := pageEntry.Hash
	paragraphs := []rm6.EditParagraph{
		{Style: rm6.ParagraphHeading, Runs: []rm6.EditRun{{Text: "Hello"}}},
		{Style: rm6.ParagraphPlain, Runs: []rm6.EditRun{{Text: "World", Italic: true}}},
	}
	newHash, err := fs.SaveBlobPageText(uid, docID, pageID, oldHash, paragraphs)
	if err != nil {
		t.Fatal(err)
	}
	if newHash == "" || newHash == oldHash {
		t.Fatalf("hash = %q old %q", newHash, oldHash)
	}
	// Drop the cache so the updated root index is read back from disk.
	treeAfter, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	docAfter, err := treeAfter.FindDoc(docID)
	if err != nil {
		t.Fatal(err)
	}
	pageEntry = entryBySuffix(docAfter, "/"+pageID+storage.RmFileExt)
	if pageEntry == nil || pageEntry.Hash != newHash {
		t.Fatalf("page entry not updated: %+v", pageEntry)
	}
	rmData := readDocBlob(t, fs, uid, newHash)
	parsed, err := rm6.Parse(rmData)
	if err != nil {
		t.Fatal(err)
	}
	paras := parsed.Scene().RootText.Value.EditParagraphs()
	if len(paras) != 2 || paras[0].Style != rm6.ParagraphHeading || paras[1].Runs[0].Italic != true {
		t.Fatalf("paras = %+v", paras)
	}
	// .metadata unknown fields kept and version bumped.
	metaEntry := entryBySuffix(docAfter, storage.MetadataFileExt)
	var meta map[string]json.RawMessage
	if err := json.Unmarshal(readDocBlob(t, fs, uid, metaEntry.Hash), &meta); err != nil {
		t.Fatal(err)
	}
	if string(meta["futureMeta"]) != `{"keep":true}` {
		t.Fatalf("futureMeta lost: %s", meta["futureMeta"])
	}
	var version int
	if err := json.Unmarshal(meta["version"], &version); err != nil || version != 2 {
		t.Fatalf("version = %s (%v)", meta["version"], err)
	}
	// .content unknown fields kept and sizeInBytes increased by delta.
	contentEntry := entryBySuffix(docAfter, storage.ContentFileExt)
	var content map[string]json.RawMessage
	if err := json.Unmarshal(readDocBlob(t, fs, uid, contentEntry.Hash), &content); err != nil {
		t.Fatal(err)
	}
	if string(content["futureRoot"]) != `"keep"` {
		t.Fatalf("futureRoot lost: %s", content["futureRoot"])
	}
	var sizeStr string
	if err := json.Unmarshal(content["sizeInBytes"], &sizeStr); err != nil {
		t.Fatal(err)
	}
	if parseSizeInBytes(content["sizeInBytes"]) <= 100 {
		t.Fatalf("sizeInBytes not updated: %q", sizeStr)
	}
	// Hash tree must rebuild cleanly from disk and rehash identically.
	rebuilt, err := models.BuildTree(fs.BlobStorage(uid))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rebuilt.FindDoc(docID); err != nil {
		t.Fatal(err)
	}
	rootBeforeRehash := treeAfter.Hash
	if err := treeAfter.Rehash(); err != nil {
		t.Fatal(err)
	}
	if treeAfter.Hash != rootBeforeRehash {
		t.Fatal("root hash is not rehash of docs")
	}

	// A stale expected hash must be refused with the conflict error and the
	// current hash, leaving the page untouched.
	staleHash, err := fs.SaveBlobPageText(uid, docID, pageID, oldHash, []rm6.EditParagraph{{Style: 1, Runs: []rm6.EditRun{{Text: "Nope"}}}})
	if !errors.Is(err, storage.ErrPageConflict) {
		t.Fatalf("err = %v, want conflict", err)
	}
	if staleHash != newHash {
		t.Fatalf("conflict hash = %q want %q", staleHash, newHash)
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := tree.FindDoc(docID)
	entry := entryBySuffix(doc, "/"+pageID+storage.RmFileExt)
	if entry == nil || entry.Hash != newHash {
		t.Fatal("conflict changed page")
	}
}
