package fs

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/docview"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

func TestTagContentHelpersPreserveUnknownFields(t *testing.T) {
	raw := []byte(`{"fileType":"notebook","futureRoot":{"n":1},"tags":[{"name":"Old","timestamp":1,"futureTag":"keep"}],"pageTags":[{"name":"Old","pageId":"p2","timestamp":2,"futurePageTag":true},{"name":"Stay","pageId":"p1","timestamp":3}]}`)

	out, changed, err := setContentDocTags(raw, []string{"Old", "New"})
	if err != nil || !changed {
		t.Fatalf("setContentDocTags changed=%v err=%v", changed, err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(out, &root); err != nil {
		t.Fatal(err)
	}
	if string(bytes.TrimSpace(root["futureRoot"])) != `{"n":1}` {
		t.Fatalf("futureRoot = %s", root["futureRoot"])
	}
	var tags []map[string]any
	if err := json.Unmarshal(root["tags"], &tags); err != nil || len(tags) != 2 {
		t.Fatalf("tags = %s (%v)", root["tags"], err)
	}
	if tags[0]["name"] != "Old" || tags[0]["futureTag"] != "keep" || tags[1]["name"] != "New" {
		t.Fatalf("tags = %+v", tags)
	}

	out2, changed, err := setContentPageTags(out, "p1", []string{"Stay", "Page New"})
	if err != nil || !changed {
		t.Fatalf("setContentPageTags changed=%v err=%v", changed, err)
	}
	var decoded struct {
		FutureRoot map[string]int `json:"futureRoot"`
		PageTags   []struct {
			Name          string `json:"name"`
			PageID        string `json:"pageId"`
			FuturePageTag bool   `json:"futurePageTag"`
		} `json:"pageTags"`
	}
	if err := json.Unmarshal(out2, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.FutureRoot["n"] != 1 || len(decoded.PageTags) != 3 {
		t.Fatalf("decoded = %+v", decoded)
	}
	foundOldP2 := false
	for _, pt := range decoded.PageTags {
		if pt.Name == "Old" && pt.PageID == "p2" && pt.FuturePageTag {
			foundOldP2 = true
		}
	}
	if !foundOldP2 {
		t.Fatalf("pageTags = %+v", decoded.PageTags)
	}

	out3, changed, err := renameContentTag(out2, "Old", "Renamed")
	if err != nil || !changed {
		t.Fatalf("renameContentTag changed=%v err=%v", changed, err)
	}
	content, err := docview.ParseContent(out3)
	if err != nil {
		t.Fatal(err)
	}
	if len(content.DocTags) != 2 || content.DocTags[0] != "Renamed" || content.DocTags[1] != "New" {
		t.Fatalf("doc tags = %+v", content.DocTags)
	}
	if !strings.Contains(string(out3), `"futureTag":"keep"`) || !strings.Contains(string(out3), `"futurePageTag":true`) {
		t.Fatalf("unknown tag fields lost: %s", out3)
	}
	if !strings.Contains(string(out3), `"futureRoot":{"n":1}`) {
		t.Fatalf("unknown root fields lost: %s", out3)
	}
	// The rename applies to both document and page tags.
	seenPageRenamed := false
	for _, pt := range content.PageTags {
		if pt.PageID == "p2" && pt.Name == "Renamed" {
			seenPageRenamed = true
		}
	}
	if !seenPageRenamed {
		t.Fatalf("page tags after rename = %+v", content.PageTags)
	}

	out4, changed, err := deleteContentTag(out3, "Renamed")
	if err != nil || !changed {
		t.Fatalf("deleteContentTag changed=%v err=%v", changed, err)
	}
	content, err = docview.ParseContent(out4)
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range content.DocTags {
		if tag == "Renamed" {
			t.Fatalf("renamed tag still on doc: %+v", content.DocTags)
		}
	}
	for _, pt := range content.PageTags {
		if pt.Name == "Renamed" {
			t.Fatalf("renamed tag still on page: %+v", content.PageTags)
		}
	}
	if len(content.DocTags) != 1 || content.DocTags[0] != "New" {
		t.Fatalf("doc tags after delete = %+v", content.DocTags)
	}
}

func TestTagTreeUpdatesKeepHashTreeValid(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	nb, err := fs.CreateBlobNotebook(uid, "Tagged notebook", "")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := fs.CreateBlobFolderWithTags(uid, "Tagged folder", "", []string{"Existing"})
	if err != nil {
		t.Fatal(err)
	}
	treeBefore, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	genBefore := treeBefore.Generation

	if err := fs.SetBlobDocTags(uid, nb.ID, []string{"Work", "Ideas"}); err != nil {
		t.Fatal(err)
	}
	if err := fs.SetBlobDocTags(uid, folder.ID, []string{"Work"}); err != nil {
		t.Fatal(err)
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Generation != genBefore+2 {
		t.Fatalf("generation = %d, want %d", tree.Generation, genBefore+2)
	}
	hashDoc, err := tree.FindDoc(nb.ID)
	if err != nil {
		t.Fatal(err)
	}
	contentEntry := entryBySuffix(hashDoc, storage.ContentFileExt)
	content, err := docview.ParseContent(readDocBlob(t, fs, uid, contentEntry.Hash))
	if err != nil {
		t.Fatal(err)
	}
	if len(content.DocTags) != 2 || content.DocTags[0] != "Work" || content.DocTags[1] != "Ideas" {
		t.Fatalf("doc tags = %+v", content.DocTags)
	}
	if hashDoc.MetadataFile.Version != 2 {
		t.Fatalf("metadata version = %d", hashDoc.MetadataFile.Version)
	}
	// No-op tag update must not bump the tree generation.
	if err := fs.SetBlobDocTags(uid, nb.ID, []string{"Work", "Ideas"}); err != nil {
		t.Fatal(err)
	}
	tree, _ = fs.GetCachedTree(uid)
	if tree.Generation != genBefore+2 {
		t.Fatalf("no-op update bumped generation to %d", tree.Generation)
	}

	pageID := content.Pages[0].ID
	if err := fs.SetBlobPageTags(uid, nb.ID, pageID, []string{"Page tag"}); err != nil {
		t.Fatal(err)
	}
	tree, _ = fs.GetCachedTree(uid)
	hashDoc, _ = tree.FindDoc(nb.ID)
	contentEntry = entryBySuffix(hashDoc, storage.ContentFileExt)
	content, err = docview.ParseContent(readDocBlob(t, fs, uid, contentEntry.Hash))
	if err != nil {
		t.Fatal(err)
	}
	if len(content.PageTags) != 1 || content.PageTags[0].Name != "Page tag" || content.PageTags[0].PageID != pageID {
		t.Fatalf("page tags = %+v", content.PageTags)
	}

	// Rename one tree update across doc, folder and page, then delete everywhere.
	if err := fs.RenameBlobTag(uid, "Work", "Job"); err != nil {
		t.Fatal(err)
	}
	if err := fs.DeleteBlobTag(uid, "Ideas"); err != nil {
		t.Fatal(err)
	}

	tree, err = fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	nbDoc, _ := tree.FindDoc(nb.ID)
	nbContent, err := docview.ParseContent(readDocBlob(t, fs, uid, entryBySuffix(nbDoc, storage.ContentFileExt).Hash))
	if err != nil {
		t.Fatal(err)
	}
	if len(nbContent.DocTags) != 1 || nbContent.DocTags[0] != "Job" {
		t.Fatalf("renamed/deleted doc tags = %+v", nbContent.DocTags)
	}
	folderDoc, _ := tree.FindDoc(folder.ID)
	folderContent, err := docview.ParseContent(readDocBlob(t, fs, uid, entryBySuffix(folderDoc, storage.ContentFileExt).Hash))
	if err != nil {
		t.Fatal(err)
	}
	if len(folderContent.DocTags) != 1 || folderContent.DocTags[0] != "Job" {
		t.Fatalf("renamed folder tags = %+v", folderContent.DocTags)
	}

	// Root hash must equal the hash of document index entries and the tree
	// must rebuild from the blobs.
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
	if _, err := rebuilt.FindDoc(nb.ID); err != nil {
		t.Fatalf("rebuilt tree missing notebook: %v", err)
	}
}
