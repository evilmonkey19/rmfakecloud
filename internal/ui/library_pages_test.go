package ui

import (
	"testing"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

func TestLibraryBuilderIncludesTaggedPages(t *testing.T) {
	blobs := map[string][]byte{
		"m": []byte(`{"visibleName":"Notebook","type":"DocumentType","parent":"","createdTime":"10","lastModified":"20","lastOpened":"30","lastOpenedPage":0,"pinned":false}`),
		"c": []byte(`{"fileType":"notebook","formatVersion":2,"tags":[{"name":"Doc tag"}],"pageTags":[{"name":"Page tag","pageId":"p2","timestamp":1}],"cPages":{"pages":[{"id":"p1","idx":{"value":"a"}},{"id":"p2","idx":{"value":"b"}}]}}`),
	}
	b := newLibraryBuilder(func(uid, hash string) ([]byte, error) { return blobs[hash], nil })
	tree := &models.HashTree{Hash: "root", Docs: []*models.HashDoc{{
		HashEntry: models.HashEntry{EntryName: "doc-1"},
		Files: []*models.HashEntry{
			models.NewHashEntry("m", "doc-1.metadata", 10),
			models.NewHashEntry("c", "doc-1.content", 10),
		},
	}}}
	resp := b.build("u", tree)
	if len(resp.Entries) != 1 || resp.Entries[0].Tags[0] != "Doc tag" {
		t.Fatalf("entries = %+v", resp.Entries)
	}
	if len(resp.Pages) != 1 {
		t.Fatalf("pages = %+v", resp.Pages)
	}
	page := resp.Pages[0]
	if page.DocID != "doc-1" || page.PageID != "p2" || page.PageNumber != 2 || page.PageCount != 2 || len(page.Tags) != 1 || page.Tags[0] != "Page tag" {
		t.Fatalf("page = %+v", page)
	}
	// Folders still parse as folders.
	if got := entryKind(&rawLibraryMetadata{CollectionType: string(common.CollectionType)}, nil, &models.HashDoc{MetadataFile: models.MetadataFile{CollectionType: common.CollectionType}}, nil); got != "folder" {
		t.Fatalf("folder kind = %s", got)
	}
}
