package fs

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/docview"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

func contentDocInfo(t *testing.T, fs *FileSystemStorage, uid, docID string) (*docview.Content, *contentDoc) {
	t.Helper()
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := tree.FindDoc(docID)
	if err != nil {
		t.Fatal(err)
	}
	ce := contentEntry(doc)
	if ce == nil {
		t.Fatal("missing content entry")
	}
	raw := readDocBlob(t, fs, uid, ce.Hash)
	parsed, err := docview.ParseContent(raw)
	if err != nil {
		t.Fatal(err)
	}
	cd, err := parseContentDoc(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed, cd
}

func TestPageAddCopyMoveDeleteTagsKeepTreeValid(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	doc, err := fs.CreateBlobNotebook(uid, "Page edit", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := fs.AppendBlobPage(uid, doc.ID); err != nil {
		t.Fatal(err)
	}
	addUnknownFields(t, fs, uid, doc.ID)
	before, _ := contentDocInfo(t, fs, uid, doc.ID)
	if len(before.Pages) != 2 {
		t.Fatalf("initial pages=%d", len(before.Pages))
	}
	firstID := before.Pages[0].ID
	secondID := before.Pages[1].ID
	treeBefore, _ := fs.GetCachedTree(uid)
	hashDocBefore, _ := treeBefore.FindDoc(doc.ID)
	firstEntry := findDocRMEntry(hashDocBefore, doc.ID, firstID)
	if firstEntry == nil {
		t.Fatal("first rm entry missing")
	}
	firstHash := firstEntry.Hash

	// Add a copy of page 1 after page 1.
	created, err := fs.AddBlobPages(uid, doc.ID, storage.AddPagesOptions{
		Placement:    storage.PagePlacement{AfterPageID: firstID},
		Mode:         "copy",
		SourcePageID: firstID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 1 {
		t.Fatalf("created=%v", created)
	}
	afterCopy, _ := contentDocInfo(t, fs, uid, doc.ID)
	if len(afterCopy.Pages) != 3 || afterCopy.Pages[0].ID != firstID || afterCopy.Pages[1].ID != created[0] || afterCopy.Pages[2].ID != secondID {
		t.Fatalf("order after copy=%+v", afterCopy.Pages)
	}
	tree, _ := fs.GetCachedTree(uid)
	hd, _ := tree.FindDoc(doc.ID)
	copiedEntry := findDocRMEntry(hd, doc.ID, created[0])
	if copiedEntry == nil || copiedEntry.Hash != firstHash {
		t.Fatalf("copied ink entry=%+v want hash %s", copiedEntry, firstHash)
	}

	// Add a blank page before page 2 with a template.
	blankIDs, err := fs.AddBlobPages(uid, doc.ID, storage.AddPagesOptions{
		Placement: storage.PagePlacement{BeforePageID: secondID},
		Mode:      "blank",
		Template:  "Lined",
	})
	if err != nil {
		t.Fatal(err)
	}
	afterBlank, parsedBlank := contentDocInfo(t, fs, uid, doc.ID)
	if len(afterBlank.Pages) != 4 || afterBlank.Pages[2].ID != blankIDs[0] || afterBlank.Pages[2].Template != "Lined" {
		t.Fatalf("order after blank=%+v", afterBlank.Pages)
	}
	if _, ok := parsedBlank.pages[2].obj["redir"]; ok {
		t.Fatal("notebook page unexpectedly has redir")
	}

	// Move page 2 to the first position by position index.
	idx := 0
	if err := fs.MoveBlobPages(uid, doc.ID, []string{secondID}, storage.PagePlacement{Index: &idx}); err != nil {
		t.Fatal(err)
	}
	afterMove, _ := contentDocInfo(t, fs, uid, doc.ID)
	if len(afterMove.Pages) != 4 || afterMove.Pages[0].ID != secondID {
		t.Fatalf("order after move=%+v", afterMove.Pages)
	}
	tree, _ = fs.GetCachedTree(uid)
	hd, _ = tree.FindDoc(doc.ID)
	if entry := findDocRMEntry(hd, doc.ID, firstID); entry == nil || entry.Hash != firstHash {
		t.Fatalf("page 1 ink moved with page: %+v", entry)
	}
	if hd.MetadataFile.LastOpenedPage != 0 {
		t.Fatalf("lastOpenedPage should follow page id after move, got %d", hd.MetadataFile.LastOpenedPage)
	}

	// Tag page 1, duplicate it, and verify tags travel with the copy.
	if err := fs.UpdateBlobPageTags(uid, doc.ID, []string{firstID}, []string{"Review"}, nil); err != nil {
		t.Fatal(err)
	}
	dups, err := fs.DuplicateBlobPages(uid, doc.ID, []string{firstID})
	if err != nil || len(dups) != 1 {
		t.Fatalf("duplicate ids=%v err=%v", dups, err)
	}
	afterDup, _ := contentDocInfo(t, fs, uid, doc.ID)
	if len(afterDup.Pages) != 5 {
		t.Fatalf("pages after duplicate=%d", len(afterDup.Pages))
	}
	var dupPage *docview.Page
	for i := range afterDup.Pages {
		if afterDup.Pages[i].ID == dups[0] {
			dupPage = &afterDup.Pages[i]
		}
	}
	if dupPage == nil || len(dupPage.Tags) != 1 || dupPage.Tags[0] != "Review" {
		t.Fatalf("duplicated page tags=%+v", dupPage)
	}
	if err := fs.UpdateBlobPageTags(uid, doc.ID, []string{firstID, dups[0]}, nil, []string{"Review"}); err != nil {
		t.Fatal(err)
	}
	afterUntag, _ := contentDocInfo(t, fs, uid, doc.ID)
	for _, p := range afterUntag.Pages {
		if (p.ID == firstID || p.ID == dups[0]) && len(p.Tags) != 0 {
			t.Fatalf("tag not removed from %s: %+v", p.ID, p.Tags)
		}
	}

	// Delete one page permanently; its rm entry disappears.
	if err := fs.DeleteBlobPages(uid, doc.ID, []string{dups[0]}); err != nil {
		t.Fatal(err)
	}
	afterDelete, _ := contentDocInfo(t, fs, uid, doc.ID)
	if len(afterDelete.Pages) != 4 {
		t.Fatalf("pages after delete=%d", len(afterDelete.Pages))
	}
	tree, _ = fs.GetCachedTree(uid)
	hd, _ = tree.FindDoc(doc.ID)
	if findDocRMEntry(hd, doc.ID, dups[0]) != nil {
		t.Fatal("deleted page rm entry still present")
	}
	for _, p := range afterDelete.Pages {
		if findDocRMEntry(hd, doc.ID, p.ID) == nil {
			t.Fatalf("remaining page %s lost its rm entry", p.ID)
		}
	}
	if got := rawField(t, fs, uid, doc.ID, "metadata", "futureField"); got != `{"keep":true}` {
		t.Fatalf("unknown metadata lost: %s", got)
	}
	if got := rawField(t, fs, uid, doc.ID, "content", "futureContentField"); got != `[1,2,3]` {
		t.Fatalf("unknown content lost: %s", got)
	}
	assertTreeValid(t, fs, uid)

	// Deleting every remaining page must fail.
	all := make([]string, 0, len(afterDelete.Pages))
	for _, p := range afterDelete.Pages {
		all = append(all, p.ID)
	}
	if err := fs.DeleteBlobPages(uid, doc.ID, all); err == nil || !strings.Contains(err.Error(), "all pages") {
		t.Fatalf("deleting all pages should fail, got %v", err)
	}
}

func TestPageAddToPdfNotePageNoRedir(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	docID := newTestDoc(t, fs, uid, "PDF pages")
	before, parsedBefore := contentDocInfo(t, fs, uid, docID)
	if len(before.Pages) == 0 {
		t.Fatal("pdf has no pages")
	}
	if parsedBefore.pages[0].obj["redir"] == nil {
		t.Fatal("imported pdf page should have redir")
	}
	oldRedir := string(parsedBefore.pages[0].obj["redir"])
	created, err := fs.AddBlobPages(uid, docID, storage.AddPagesOptions{
		Placement: storage.PagePlacement{AfterPageID: before.Pages[0].ID},
		Mode:      "blank",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 1 {
		t.Fatalf("created=%v", created)
	}
	// Copying a PDF page also creates a note page without redir.
	copied, err := fs.AddBlobPages(uid, docID, storage.AddPagesOptions{
		Placement:    storage.PagePlacement{AfterPageID: created[0]},
		Mode:         "copy",
		SourcePageID: before.Pages[0].ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	after, parsedAfter := contentDocInfo(t, fs, uid, docID)
	if len(after.Pages) != len(before.Pages)+2 {
		t.Fatalf("pages after add=%d", len(after.Pages))
	}
	find := func(id string) *pageObj {
		for _, p := range parsedAfter.pages {
			if p.id == id {
				return p
			}
		}
		return nil
	}
	if string(find(before.Pages[0].ID).obj["redir"]) != oldRedir {
		t.Fatal("existing pdf page redir changed")
	}
	if _, ok := find(created[0]).obj["redir"]; ok {
		t.Fatal("added note page must not have redir")
	}
	if _, ok := find(copied[0]).obj["redir"]; ok {
		t.Fatal("copied note page must not have redir")
	}
	tree, _ := fs.GetCachedTree(uid)
	hd, _ := tree.FindDoc(docID)
	for _, id := range []string{created[0], copied[0]} {
		if findDocRMEntry(hd, docID, id) == nil {
			t.Fatalf("note page %s has no rm entry", id)
		}
	}
	assertTreeValid(t, fs, uid)
}

func TestTransferPagesBetweenNotebooks(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	src, err := fs.CreateBlobNotebook(uid, "Source", "")
	if err != nil {
		t.Fatal(err)
	}
	dst, err := fs.CreateBlobNotebook(uid, "Target", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := fs.AppendBlobPage(uid, src.ID); err != nil {
		t.Fatal(err)
	}
	addUnknownFields(t, fs, uid, src.ID)
	addUnknownFields(t, fs, uid, dst.ID)
	srcBefore, _ := contentDocInfo(t, fs, uid, src.ID)
	dstBefore, _ := contentDocInfo(t, fs, uid, dst.ID)
	moveID := srcBefore.Pages[1].ID
	srcTree, _ := fs.GetCachedTree(uid)
	srcDoc, _ := srcTree.FindDoc(src.ID)
	moveEntry := findDocRMEntry(srcDoc, src.ID, moveID)
	moveHash := moveEntry.Hash

	// Copy page 1 to the target after its first page.
	copyIDs, err := fs.TransferBlobPages(uid, src.ID, dst.ID, []string{srcBefore.Pages[0].ID}, storage.TransferPagesOptions{
		Mode:      "copy",
		Placement: storage.PagePlacement{AfterPageID: dstBefore.Pages[0].ID},
	})
	if err != nil || len(copyIDs) != 1 {
		t.Fatalf("copy ids=%v err=%v", copyIDs, err)
	}
	srcAfterCopy, _ := contentDocInfo(t, fs, uid, src.ID)
	dstAfterCopy, _ := contentDocInfo(t, fs, uid, dst.ID)
	if len(srcAfterCopy.Pages) != len(srcBefore.Pages) {
		t.Fatal("copy changed source page count")
	}
	if len(dstAfterCopy.Pages) != 2 || dstAfterCopy.Pages[1].ID != copyIDs[0] {
		t.Fatalf("target pages after copy=%+v", dstAfterCopy.Pages)
	}

	// Move page 2 from source to the beginning of target.
	moveIDs, err := fs.TransferBlobPages(uid, src.ID, dst.ID, []string{moveID}, storage.TransferPagesOptions{
		Mode:      "move",
		Placement: storage.PagePlacement{Index: intPtr(0)},
	})
	if err != nil || len(moveIDs) != 1 {
		t.Fatalf("move ids=%v err=%v", moveIDs, err)
	}
	srcAfterMove, _ := contentDocInfo(t, fs, uid, src.ID)
	dstAfterMove, _ := contentDocInfo(t, fs, uid, dst.ID)
	if len(srcAfterMove.Pages) != 1 || len(dstAfterMove.Pages) != 3 || dstAfterMove.Pages[0].ID != moveIDs[0] {
		t.Fatalf("after move src=%d dst=%+v", len(srcAfterMove.Pages), dstAfterMove.Pages)
	}
	tree, _ := fs.GetCachedTree(uid)
	srcDoc, _ = tree.FindDoc(src.ID)
	dstDoc, _ := tree.FindDoc(dst.ID)
	if findDocRMEntry(srcDoc, src.ID, moveID) != nil {
		t.Fatal("moved page rm entry still in source")
	}
	movedEntry := findDocRMEntry(dstDoc, dst.ID, moveIDs[0])
	if movedEntry == nil || movedEntry.Hash != moveHash {
		t.Fatalf("moved page ink not preserved: %+v want %s", movedEntry, moveHash)
	}
	if got := rawField(t, fs, uid, src.ID, "content", "futureContentField"); got != `[1,2,3]` {
		t.Fatalf("source unknown content lost: %s", got)
	}
	if got := rawField(t, fs, uid, dst.ID, "content", "futureContentField"); got != `[1,2,3]` {
		t.Fatalf("target unknown content lost: %s", got)
	}
	assertTreeValid(t, fs, uid)
}

func TestExportSelectedPagesRmDoc(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	doc, err := fs.CreateBlobNotebook(uid, "Export me", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := fs.AppendBlobPage(uid, doc.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := fs.AppendBlobPage(uid, doc.ID); err != nil {
		t.Fatal(err)
	}
	info, _ := contentDocInfo(t, fs, uid, doc.ID)
	if len(info.Pages) != 3 {
		t.Fatalf("pages=%d", len(info.Pages))
	}
	if err := fs.UpdateBlobPageTags(uid, doc.ID, []string{info.Pages[1].ID}, []string{"Second"}, nil); err != nil {
		t.Fatal(err)
	}
	reader, err := fs.ExportBlobPagesRmDoc(uid, doc.ID, []string{info.Pages[0].ID, info.Pages[2].ID})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	var contentRaw []byte
	for _, f := range zr.File {
		names[f.Name] = true
		if strings.HasSuffix(f.Name, storage.ContentFileExt) {
			rc, _ := f.Open()
			contentRaw, _ = io.ReadAll(rc)
			rc.Close()
		}
	}
	if !strings.HasSuffix(firstKey(names, ".metadata"), ".metadata") {
		t.Fatalf("zip entries=%v", names)
	}
	parsed, err := docview.ParseContent(contentRaw)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Pages) != 2 || parsed.Pages[0].ID != info.Pages[0].ID || parsed.Pages[1].ID != info.Pages[2].ID {
		t.Fatalf("exported pages=%+v", parsed.Pages)
	}
	rmCount := 0
	for name := range names {
		if strings.HasSuffix(name, storage.RmFileExt) {
			rmCount++
		}
	}
	if rmCount != 2 {
		t.Fatalf("exported rm files=%d entries=%v", rmCount, names)
	}
	var rawObj map[string]json.RawMessage
	_ = json.Unmarshal(contentRaw, &rawObj)
	var pageCount int
	_ = json.Unmarshal(rawObj["pageCount"], &pageCount)
	if pageCount != 2 {
		t.Fatalf("pageCount=%d", pageCount)
	}
	for _, p := range parsed.Pages {
		if len(p.Tags) != 0 {
			t.Fatalf("tag from unselected page leaked: %+v", p.Tags)
		}
	}
}

func intPtr(v int) *int { return &v }

func firstKey(m map[string]bool, suffix string) string {
	for k := range m {
		if strings.HasSuffix(k, suffix) {
			return k
		}
	}
	return ""
}

var _ = models.HashEntries

func TestV1ContentConvertsToCPagesOnSerialize(t *testing.T) {
	raw := []byte(`{"fileType":"pdf","formatVersion":1,"pages":["p1","p2"],"redirectionPageMap":[2,0],"futureRoot":{"keep":true},"pageCount":2,"sizeInBytes":"10"}`)
	cd, err := parseContentDoc(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !cd.fromV1 || len(cd.pages) != 2 {
		t.Fatalf("parsed v1 pages=%+v", cd.pages)
	}
	out, err := cd.serialize()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := docview.ParseContent(out)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.FormatVersion != 2 || len(parsed.Pages) != 2 {
		t.Fatalf("converted content=%+v", parsed)
	}
	if parsed.Pages[0].ID != "p1" || parsed.Pages[0].Redir == nil || *parsed.Pages[0].Redir != 2 {
		t.Fatalf("page0=%+v", parsed.Pages[0])
	}
	if parsed.Pages[1].ID != "p2" || parsed.Pages[1].Redir == nil || *parsed.Pages[1].Redir != 0 {
		t.Fatalf("page1=%+v", parsed.Pages[1])
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(out, &root); err != nil {
		t.Fatal(err)
	}
	if string(bytes.TrimSpace(root["futureRoot"])) != `{"keep":true}` {
		t.Fatalf("futureRoot lost: %s", root["futureRoot"])
	}
	if _, ok := root["pages"]; ok {
		t.Fatal("v1 pages field should be replaced by cPages")
	}
	if _, ok := root["redirectionPageMap"]; ok {
		t.Fatal("v1 redirectionPageMap should be removed after conversion")
	}
}
