package fs

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/config"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

func newOrganizeStorage(t *testing.T) (*FileSystemStorage, string) {
	t.Helper()
	dir := t.TempDir()
	fs := NewStorage(&config.Config{DataDir: dir, HashSchemaVersion: "4"})
	uid := "test-user"
	if err := os.MkdirAll(fs.getUserBlobPath(uid), 0700); err != nil {
		t.Fatal(err)
	}
	if err := fs.CreateEmptyRoot(uid); err != nil {
		t.Fatal(err)
	}
	return fs, uid
}

func newTestDoc(t *testing.T, fs *FileSystemStorage, uid, name string) string {
	t.Helper()
	doc, err := fs.CreateBlobDocument(uid, name+".pdf", "", bytes.NewReader(minimalPDF()))
	if err != nil {
		t.Fatal(err)
	}
	return doc.ID
}

func addUnknownFields(t *testing.T, fs *FileSystemStorage, uid, docID string) {
	t.Helper()
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	ls := fs.BlobStorage(uid)
	err = UpdateTree(tree, ls, func(t *models.HashTree) error {
		doc, err := t.FindDoc(docID)
		if err != nil {
			return err
		}
		meta := metadataEntry(doc)
		data, err := readBlobBytes(ls, meta.Hash)
		if err != nil {
			return err
		}
		obj, err := decodeJSONObject(data)
		if err != nil {
			return err
		}
		obj["futureField"] = json.RawMessage(`{"keep":true}`)
		updated, _ := json.Marshal(obj)
		hash, size, err := writeBlobBytes(ls, updated)
		if err != nil {
			return err
		}
		meta.Hash, meta.Size = hash, size
		content := contentEntry(doc)
		contentData, err := readBlobBytes(ls, content.Hash)
		if err != nil {
			return err
		}
		cobj, err := decodeJSONObject(contentData)
		if err != nil {
			return err
		}
		cobj["futureContentField"] = json.RawMessage(`[1,2,3]`)
		contentUpdated, _ := json.Marshal(cobj)
		chash, csize, err := writeBlobBytes(ls, contentUpdated)
		if err != nil {
			return err
		}
		content.Hash, content.Size = chash, csize
		if err := doc.Rehash(); err != nil {
			return err
		}
		return t.Rehash()
	})
	if err != nil {
		t.Fatal(err)
	}
}

func rawField(t *testing.T, fs *FileSystemStorage, uid, docID, kind, field string) string {
	t.Helper()
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := tree.FindDoc(docID)
	if err != nil {
		t.Fatal(err)
	}
	ls := fs.BlobStorage(uid)
	entry := metadataEntry(doc)
	if kind == "content" {
		entry = contentEntry(doc)
	}
	data, err := readBlobBytes(ls, entry.Hash)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := decodeJSONObject(data)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(obj[field]))
}

func assertTreeValid(t *testing.T, fs *FileSystemStorage, uid string) *models.HashTree {
	t.Helper()
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range tree.Docs {
		expected, err := models.HashEntries(doc.Files)
		if err != nil {
			t.Fatal(err)
		}
		if expected != doc.Hash {
			t.Fatalf("doc %s hash mismatch: %s != %s", doc.EntryName, doc.Hash, expected)
		}
	}
	expectedRoot, err := models.HashEntries(func() []*models.HashEntry {
		out := make([]*models.HashEntry, 0, len(tree.Docs))
		for _, d := range tree.Docs {
			out = append(out, &d.HashEntry)
		}
		return out
	}())
	if err != nil {
		t.Fatal(err)
	}
	if expectedRoot != tree.Hash {
		t.Fatalf("root hash mismatch: %s != %s", tree.Hash, expectedRoot)
	}
	return tree
}

func TestMoveBlobDocumentsPreservesUnknownAndRejectsSelf(t *testing.T) {
	fs, uid := newOrganizeStorage(t)
	dest, err := fs.CreateBlobFolder(uid, "Dest", "")
	if err != nil {
		t.Fatal(err)
	}
	doc1 := newTestDoc(t, fs, uid, "One")
	doc2 := newTestDoc(t, fs, uid, "Two")
	addUnknownFields(t, fs, uid, doc1)
	beforeTree, _ := fs.GetCachedTree(uid)
	beforeGen := beforeTree.Generation

	if err := fs.MoveBlobDocuments(uid, []string{doc1, doc2}, dest.ID); err != nil {
		t.Fatal(err)
	}
	tree := assertTreeValid(t, fs, uid)
	if tree.Generation != beforeGen+1 {
		t.Fatalf("expected one tree update, gen %d -> %d", beforeGen, tree.Generation)
	}
	for _, id := range []string{doc1, doc2} {
		doc, err := tree.FindDoc(id)
		if err != nil {
			t.Fatal(err)
		}
		if doc.Parent != dest.ID {
			t.Fatalf("doc %s parent=%q want %q", id, doc.Parent, dest.ID)
		}
	}
	if got := rawField(t, fs, uid, doc1, "metadata", "futureField"); got != `{"keep":true}` {
		t.Fatalf("unknown metadata field lost: %s", got)
	}
	if got := rawField(t, fs, uid, doc1, "content", "futureContentField"); got != `[1,2,3]` {
		t.Fatalf("unknown content field lost: %s", got)
	}
	if err := fs.MoveBlobDocuments(uid, []string{dest.ID}, dest.ID); err == nil || !strings.Contains(err.Error(), "itself") {
		t.Fatalf("moving folder into itself should fail, got %v", err)
	}
	child, err := fs.CreateBlobFolder(uid, "Child", dest.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.MoveBlobDocuments(uid, []string{dest.ID}, child.ID); err == nil || !strings.Contains(err.Error(), "itself") {
		t.Fatalf("moving folder into descendant should fail, got %v", err)
	}
}

func TestFavoriteRenameAndTagsPreserveUnknown(t *testing.T) {
	fs, uid := newOrganizeStorage(t)
	doc := newTestDoc(t, fs, uid, "Note")
	addUnknownFields(t, fs, uid, doc)

	if err := fs.SetBlobDocumentsPinned(uid, []string{doc}, true); err != nil {
		t.Fatal(err)
	}
	tree := assertTreeValid(t, fs, uid)
	d, _ := tree.FindDoc(doc)
	if !d.Pinned {
		t.Fatal("document not pinned")
	}
	if got := rawField(t, fs, uid, doc, "metadata", "futureField"); got != `{"keep":true}` {
		t.Fatalf("unknown metadata field lost: %s", got)
	}

	if err := fs.UpdateBlobDocument(uid, doc, "Renamed", ""); err != nil {
		t.Fatal(err)
	}
	tree = assertTreeValid(t, fs, uid)
	d, _ = tree.FindDoc(doc)
	if d.DocumentName != "Renamed" {
		t.Fatalf("name=%q", d.DocumentName)
	}
	if got := rawField(t, fs, uid, doc, "metadata", "futureField"); got != `{"keep":true}` {
		t.Fatalf("unknown metadata field lost after rename: %s", got)
	}

	if err := fs.UpdateBlobDocumentTags(uid, []string{doc}, []string{"Work", "Urgent"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := rawField(t, fs, uid, doc, "content", "tags"); !strings.Contains(got, "Work") || !strings.Contains(got, "Urgent") {
		t.Fatalf("tags not added: %s", got)
	}
	if got := rawField(t, fs, uid, doc, "content", "futureContentField"); got != `[1,2,3]` {
		t.Fatalf("unknown content field lost after tags: %s", got)
	}
	if err := fs.UpdateBlobDocumentTags(uid, []string{doc}, []string{"New"}, []string{"Work"}); err != nil {
		t.Fatal(err)
	}
	got := rawField(t, fs, uid, doc, "content", "tags")
	if strings.Contains(got, "Work") || !strings.Contains(got, "Urgent") || !strings.Contains(got, "New") {
		t.Fatalf("tag update wrong: %s", got)
	}
	if got := rawField(t, fs, uid, doc, "metadata", "futureField"); got != `{"keep":true}` {
		t.Fatalf("unknown metadata field lost after tags: %s", got)
	}
}

func TestDuplicateDocumentAndFolder(t *testing.T) {
	fs, uid := newOrganizeStorage(t)
	src := newTestDoc(t, fs, uid, "Source")
	addUnknownFields(t, fs, uid, src)
	created, err := fs.DuplicateBlobDocuments(uid, []string{src})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 1 {
		t.Fatalf("created=%v", created)
	}
	tree := assertTreeValid(t, fs, uid)
	copyDoc, err := tree.FindDoc(created[0])
	if err != nil {
		t.Fatal(err)
	}
	if copyDoc.DocumentName != "Source copy" || copyDoc.EntryName != created[0] {
		t.Fatalf("copy metadata name=%q id=%q", copyDoc.DocumentName, copyDoc.EntryName)
	}
	for _, f := range copyDoc.Files {
		if !strings.HasPrefix(f.EntryName, created[0]) {
			t.Fatalf("copy entry name not re-prefixed: %s", f.EntryName)
		}
	}
	if got := rawField(t, fs, uid, created[0], "metadata", "futureField"); got != `{"keep":true}` {
		t.Fatalf("unknown metadata field lost on duplicate: %s", got)
	}
	if got := rawField(t, fs, uid, created[0], "content", "futureContentField"); got != `[1,2,3]` {
		t.Fatalf("unknown content field lost on duplicate: %s", got)
	}

	folder, err := fs.CreateBlobFolder(uid, "Folder", "")
	if err != nil {
		t.Fatal(err)
	}
	child := newTestDoc(t, fs, uid, "Child")
	if err := fs.MoveBlobDocuments(uid, []string{child}, folder.ID); err != nil {
		t.Fatal(err)
	}
	created, err = fs.DuplicateBlobDocuments(uid, []string{folder.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 2 {
		t.Fatalf("folder duplicate should create folder + child: %v", created)
	}
	tree = assertTreeValid(t, fs, uid)
	newFolder, err := tree.FindDoc(created[0])
	if err != nil {
		t.Fatal(err)
	}
	if newFolder.DocumentName != "Folder copy" || newFolder.Parent != "" {
		t.Fatalf("folder copy=%+v", newFolder.MetadataFile)
	}
	var childCopy *models.HashDoc
	for _, d := range tree.Docs {
		if d.Parent == newFolder.EntryName {
			childCopy = d
		}
	}
	if childCopy == nil || childCopy.DocumentName != "Child" || childCopy.EntryName == child {
		t.Fatalf("child copy missing or wrong: %+v", childCopy)
	}
	for _, f := range childCopy.Files {
		if !strings.HasPrefix(f.EntryName, childCopy.EntryName) {
			t.Fatalf("child copy entry name not re-prefixed: %s", f.EntryName)
		}
	}
}

func TestOrganizeMutationsWriteDocumentIndex(t *testing.T) {
	fs, uid := newOrganizeStorage(t)
	folder, err := fs.CreateBlobFolder(uid, "Destination", "")
	if err != nil {
		t.Fatal(err)
	}
	doc := newTestDoc(t, fs, uid, "Original")
	addUnknownFields(t, fs, uid, doc)
	if err := fs.MoveBlobDocuments(uid, []string{doc}, folder.ID); err != nil {
		t.Fatal(err)
	}
	if err := fs.UpdateBlobDocument(uid, doc, "Renamed", folder.ID); err != nil {
		t.Fatal(err)
	}
	if err := fs.SetBlobDocumentsPinned(uid, []string{doc}, true); err != nil {
		t.Fatal(err)
	}
	if err := fs.UpdateBlobDocumentTags(uid, []string{doc}, []string{"Work"}, nil); err != nil {
		t.Fatal(err)
	}
	// Drop the cached tree so it is rebuilt from the root index and blobs.
	if err := os.Remove(path.Join(fs.getUserPath(uid), cachedTreeName)); err != nil {
		t.Fatal(err)
	}
	tree := assertTreeValid(t, fs, uid)
	rebuilt, err := tree.FindDoc(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(rebuilt.Files) == 0 || rebuilt.DocumentName != "Renamed" || rebuilt.Parent != folder.ID || !rebuilt.Pinned {
		t.Fatalf("rebuilt doc=%+v files=%d", rebuilt.MetadataFile, len(rebuilt.Files))
	}
	if got := rawField(t, fs, uid, doc, "metadata", "futureField"); got != `{"keep":true}` {
		t.Fatalf("unknown metadata field lost: %s", got)
	}
}
