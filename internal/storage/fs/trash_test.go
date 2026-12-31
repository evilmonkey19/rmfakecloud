package fs

import (
	"encoding/json"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

func rawMetadataMap(t *testing.T, fs *FileSystemStorage, uid, docID string) map[string]json.RawMessage {
	t.Helper()
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := tree.FindDoc(docID)
	if err != nil {
		t.Fatal(err)
	}
	entry := entryBySuffix(doc, storage.MetadataFileExt)
	if entry == nil {
		t.Fatal("missing metadata entry")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(readDocBlob(t, fs, uid, entry.Hash), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func assertValidTree(t *testing.T, fs *FileSystemStorage, uid string) {
	t.Helper()
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	entries := make([]*models.HashEntry, 0, len(tree.Docs))
	for _, d := range tree.Docs {
		entries = append(entries, &d.HashEntry)
	}
	want, err := models.HashEntries(entries)
	if err != nil || tree.Hash != want {
		t.Fatalf("root hash = %s want %s err=%v", tree.Hash, want, err)
	}
	if _, err := models.BuildTree(fs.BlobStorage(uid)); err != nil {
		t.Fatalf("rebuild tree: %v", err)
	}
}

func TestTrashRestorePreservesUnknownFieldsAndPreviousFolder(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	folder, err := fs.CreateBlobFolder(uid, "Projects", "")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := fs.CreateBlobNotebook(uid, "Notes", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Add a field the Go structs do not know about, as the tablet would.
	if err := fs.mutateBlobMetadata(uid, doc.ID, func(m map[string]json.RawMessage, t *models.HashTree, d *models.HashDoc) error {
		m["futureField"] = json.RawMessage(`{"nested":42}`)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := fs.TrashBlobDocument(uid, doc.ID); err != nil {
		t.Fatal(err)
	}
	meta := rawMetadataMap(t, fs, uid, doc.ID)
	if rawString(meta, "parent") != "trash" {
		t.Fatalf("parent after trash = %s", meta["parent"])
	}
	if string(meta["futureField"]) != `{"nested":42}` {
		t.Fatalf("futureField lost on trash: %s", meta["futureField"])
	}
	assertValidTree(t, fs, uid)

	if err := fs.RestoreBlobDocument(uid, doc.ID); err != nil {
		t.Fatal(err)
	}
	meta = rawMetadataMap(t, fs, uid, doc.ID)
	if rawString(meta, "parent") != folder.ID {
		t.Fatalf("parent after restore = %s, want %s", meta["parent"], folder.ID)
	}
	if string(meta["futureField"]) != `{"nested":42}` {
		t.Fatalf("futureField lost on restore: %s", meta["futureField"])
	}
	if _, ok := meta[trashOriginField]; ok {
		t.Fatal("trash origin field should be removed after restore")
	}
	assertValidTree(t, fs, uid)
}

func TestTrashFolderAndRestoreFallbackToMyFiles(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	folder, err := fs.CreateBlobFolder(uid, "Projects", "")
	if err != nil {
		t.Fatal(err)
	}
	child, err := fs.CreateBlobNotebook(uid, "Child", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.TrashBlobDocument(uid, folder.ID); err != nil {
		t.Fatal(err)
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	folderDoc, _ := tree.FindDoc(folder.ID)
	childDoc, _ := tree.FindDoc(child.ID)
	if folderDoc.Parent != "trash" || childDoc.Parent != folder.ID {
		t.Fatalf("folder parent=%q child parent=%q", folderDoc.Parent, childDoc.Parent)
	}
	if !docInTrash(tree, childDoc) {
		t.Fatal("child of trashed folder should be considered trashed")
	}

	// Restoring the folder restores it at root and brings the child back.
	if err := fs.RestoreBlobDocument(uid, folder.ID); err != nil {
		t.Fatal(err)
	}
	tree, _ = fs.GetCachedTree(uid)
	folderDoc, _ = tree.FindDoc(folder.ID)
	if folderDoc.Parent != "" {
		t.Fatalf("restored folder parent=%q", folderDoc.Parent)
	}
	if docInTrash(tree, folderDoc) {
		t.Fatal("restored folder should not be trashed")
	}

	// Trash the child, then trash the folder, then delete the folder forever:
	// restoring the child must fall back to My files.
	if err := fs.TrashBlobDocument(uid, child.ID); err != nil {
		t.Fatal(err)
	}
	if err := fs.TrashBlobDocument(uid, folder.ID); err != nil {
		t.Fatal(err)
	}
	if err := fs.DeleteBlobDocument(uid, folder.ID); err != nil {
		t.Fatal(err)
	}
	tree, _ = fs.GetCachedTree(uid)
	if _, err := tree.FindDoc(folder.ID); err == nil {
		t.Fatal("folder should be permanently deleted")
	}
	if err := fs.RestoreBlobDocument(uid, child.ID); err != nil {
		t.Fatal(err)
	}
	meta := rawMetadataMap(t, fs, uid, child.ID)
	if rawString(meta, "parent") != "" {
		t.Fatalf("fallback parent = %q, want root", rawString(meta, "parent"))
	}
	assertValidTree(t, fs, uid)
}

func TestDeleteFolderDeletesContentAndEmptyTrash(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	folder, err := fs.CreateBlobFolder(uid, "Folder", "")
	if err != nil {
		t.Fatal(err)
	}
	child, err := fs.CreateBlobNotebook(uid, "Child", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	keep, err := fs.CreateBlobNotebook(uid, "Keep", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.TrashBlobDocument(uid, folder.ID); err != nil {
		t.Fatal(err)
	}
	if err := fs.TrashBlobDocument(uid, keep.ID); err != nil {
		t.Fatal(err)
	}
	extra, err := fs.CreateBlobNotebook(uid, "Extra", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.TrashBlobDocument(uid, extra.ID); err != nil {
		t.Fatal(err)
	}
	if err := fs.EmptyBlobTrash(uid); err != nil {
		t.Fatal(err)
	}
	tree, _ := fs.GetCachedTree(uid)
	if len(tree.Docs) != 0 {
		ids := []string{}
		for _, d := range tree.Docs {
			ids = append(ids, d.EntryName)
		}
		t.Fatalf("tree not empty after trash emptied: %v (folder=%s child=%s keep=%s extra=%s)", ids, folder.ID, child.ID, keep.ID, extra.ID)
	}
	assertValidTree(t, fs, uid)

	// Deleting a single trashed folder removes its content only.
	other, _ := fs.CreateBlobNotebook(uid, "Other", "")
	sub, _ := fs.CreateBlobFolder(uid, "Sub", "")
	subChild, _ := fs.CreateBlobNotebook(uid, "Sub child", sub.ID)
	if err := fs.TrashBlobDocument(uid, sub.ID); err != nil {
		t.Fatal(err)
	}
	if err := fs.TrashBlobDocument(uid, other.ID); err != nil {
		t.Fatal(err)
	}
	if err := fs.DeleteBlobDocument(uid, sub.ID); err != nil {
		t.Fatal(err)
	}
	tree, _ = fs.GetCachedTree(uid)
	if _, err := tree.FindDoc(sub.ID); err == nil {
		t.Fatal("folder not deleted")
	}
	if _, err := tree.FindDoc(subChild.ID); err == nil {
		t.Fatal("folder child not deleted")
	}
	if _, err := tree.FindDoc(other.ID); err != nil {
		t.Fatal("unrelated trashed doc deleted")
	}
	assertValidTree(t, fs, uid)
}
