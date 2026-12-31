package ui

import (
	"strings"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/docview"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
)

func TestParseLibraryMetadataKeepsUnknownFields(t *testing.T) {
	data := []byte(`{"visibleName":"Notes","type":"DocumentType","parent":"","createdTime":"1700000000000","lastModified":1700000000001,"lastOpened":"1700000000002","lastOpenedPage":"7","pinned":true,"deleted":false,"unknownFutureField":{"nested":1}}`)
	m, err := parseLibraryMetadata(data)
	if err != nil {
		t.Fatal(err)
	}
	if m.VisibleName != "Notes" || !m.Pinned || m.Parent != "" {
		t.Fatalf("bad metadata %+v", m)
	}
	if got := parseTimeMillis(m.CreatedTime); got != 1700000000000 {
		t.Fatalf("created=%d", got)
	}
	if got := parseTimeMillis(m.LastModified); got != 1700000000001 {
		t.Fatalf("modified=%d", got)
	}
	if n, ok := parseRawInt(m.LastOpenedPage); !ok || n != 7 {
		t.Fatalf("lastOpenedPage=%d ok=%v", n, ok)
	}
}

func TestLibraryBuilderFieldsAndCache(t *testing.T) {
	blobs := map[string][]byte{
		"m-folder": []byte(`{"visibleName":"Projects","type":"CollectionType","parent":"","createdTime":"10","lastModified":"20","lastOpened":"0","pinned":true,"tags":["ignored"]}`),
		"c-folder": []byte(`{"tags":[{"name":"Important","timestamp":1},{"name":"Work","timestamp":2}]}`),
		"m-nb":     []byte(`{"visibleName":"Plan","type":"DocumentType","parent":"folder-1","createdTime":"100","lastModified":"200","lastOpened":"300","lastOpenedPage":1,"pinned":false}`),
		"c-nb":     []byte(`{"fileType":"notebook","formatVersion":2,"tags":[{"name":"Studies"}],"cPages":{"pages":[{"id":"p1","idx":{"value":"a"}},{"id":"p2","idx":{"value":"b"}}]}}`),
		"r-p1":     []byte("page1"),
		"r-p2":     []byte("page2"),
		"m-pdf":    []byte(`{"visibleName":"Coverage","type":"DocumentType","parent":"trash","createdTime":"1","lastModified":"2","lastOpened":"3","lastOpenedPage":11,"pinned":false}`),
		"c-pdf":    []byte(`{"fileType":"pdf","formatVersion":2,"pages":["p0","p1","p2"]}`),
		"p-pdf":    []byte("pdf"),
		"m-epub":   []byte(`{"visibleName":"Book","type":"DocumentType","parent":"","createdTime":"5","lastModified":"6","lastOpened":"7","lastOpenedPage":0,"pinned":true}`),
		"c-epub":   []byte(`{"fileType":"epub","formatVersion":2,"pages":["e0","e1","e2","e3"]}`),
		"p-epub":   []byte("epub-pdf"),
	}
	reads := 0
	b := newLibraryBuilder(func(uid, hash string) ([]byte, error) {
		reads++
		d, ok := blobs[hash]
		if !ok {
			return nil, ioError("missing " + hash)
		}
		return d, nil
	})
	doc := func(id string, files ...*models.HashEntry) *models.HashDoc {
		size := int64(0)
		for _, f := range files {
			size += f.Size
		}
		return &models.HashDoc{HashEntry: models.HashEntry{EntryName: id, Size: size}, Files: files}
	}
	tree := &models.HashTree{Hash: "root-1", Docs: []*models.HashDoc{
		doc("folder-1",
			models.NewHashEntry("m-folder", "folder-1.metadata", 10),
			models.NewHashEntry("c-folder", "folder-1.content", 10)),
		doc("nb-1",
			models.NewHashEntry("m-nb", "nb-1.metadata", 10),
			models.NewHashEntry("c-nb", "nb-1.content", 10),
			models.NewHashEntry("r-p1", "nb-1/p1.rm", 5),
			models.NewHashEntry("r-p2", "nb-1/p2.rm", 5)),
		doc("pdf-1",
			models.NewHashEntry("m-pdf", "pdf-1.metadata", 10),
			models.NewHashEntry("c-pdf", "pdf-1.content", 10),
			models.NewHashEntry("p-pdf", "pdf-1.pdf", 100)),
		doc("epub-1",
			models.NewHashEntry("m-epub", "epub-1.metadata", 10),
			models.NewHashEntry("c-epub", "epub-1.content", 10),
			models.NewHashEntry("p-epub", "epub-1.pdf", 200)),
	}}
	resp := b.build("u1", tree)
	if len(resp.Entries) != 4 {
		t.Fatalf("entries=%d %+v", len(resp.Entries), resp.Entries)
	}
	byID := map[string]libraryEntry{}
	for _, e := range resp.Entries {
		byID[e.ID] = e
	}
	folder := byID["folder-1"]
	if folder.Type != "folder" || !folder.Pinned || len(folder.Tags) != 2 || folder.Tags[0] != "Important" || folder.Trashed {
		t.Fatalf("folder=%+v", folder)
	}
	nb := byID["nb-1"]
	if nb.Type != "notebook" || nb.Parent != "folder-1" || nb.PageCount != 2 || nb.LastOpenedPage != 1 || len(nb.Tags) != 1 || nb.Tags[0] != "Studies" || nb.Created != 100 || nb.Modified != 200 || nb.Opened != 300 {
		t.Fatalf("nb=%+v", nb)
	}
	// nd = 2 pages, last opened page 1 (0-based), thumbnail version must be stable hash.
	if len(nb.ThumbnailVersion) < 32 {
		t.Fatalf("thumb version=%q", nb.ThumbnailVersion)
	}
	pdf := byID["pdf-1"]
	if pdf.Type != "pdf" || pdf.PageCount != 3 || pdf.LastOpenedPage != 2 || !pdf.Trashed {
		t.Fatalf("pdf=%+v", pdf)
	}
	epub := byID["epub-1"]
	if epub.Type != "epub" || !epub.Pinned || epub.PageCount != 4 || epub.Size != 220 {
		t.Fatalf("epub=%+v", epub)
	}
	firstReads := reads
	// Warm response cache: no blob reads at all.
	resp2 := b.build("u1", tree)
	if reads != firstReads || len(resp2.Entries) != 4 {
		t.Fatalf("warm cache reread: reads %d -> %d", firstReads, reads)
	}
	// Root hash changes: rebuild entry metadata using cached blobs, only one new read.
	reads = 0
	tree2 := &models.HashTree{Hash: "root-2", Docs: tree.Docs}
	tree2.Docs[1].Files = append(tree2.Docs[1].Files, models.NewHashEntry("r-p2", "nb-1/extra.rm", 1))
	b.build("u1", tree2)
	if reads != 0 {
		t.Fatalf("hash-level cache should reuse blobs, got %d reads", reads)
	}
}

type ioError string

func (e ioError) Error() string { return string(e) }

func TestLibraryTypeFromContentAndMetadataFallback(t *testing.T) {
	m := &rawLibraryMetadata{CollectionType: string(common.CollectionType)}
	doc := &models.HashDoc{MetadataFile: models.MetadataFile{CollectionType: common.CollectionType}}
	if got := entryKind(m, &docview.Content{}, doc, nil); got != "folder" {
		t.Fatalf("folder kind=%s", got)
	}
}

func TestLibraryContentCacheKeepsExtra(t *testing.T) {
	blobs := map[string][]byte{"c": []byte(`{"fileType":"notebook","pages":[],"pageCount":5,"sizeInBytes":"42"}`)}
	b := newLibraryBuilder(func(uid, hash string) ([]byte, error) { return blobs[hash], nil })
	_, extra1, err := b.contentData("u", "c")
	if err != nil {
		t.Fatal(err)
	}
	_, extra2, err := b.contentData("u", "c")
	if err != nil {
		t.Fatal(err)
	}
	if extra1.PageCount != 5 || extra2.PageCount != 5 || strings.TrimSpace(string(extra2.SizeInBytes)) != `"42"` {
		t.Fatalf("extra1=%+v extra2=%+v", extra1, extra2)
	}
}

func TestLibraryTrashMarksDescendants(t *testing.T) {
	blobs := map[string][]byte{
		"mf": []byte(`{"visibleName":"Folder","type":"CollectionType","parent":"trash"}`),
		"cf": []byte(`{"tags":[]}`),
		"md": []byte(`{"visibleName":"Child","type":"DocumentType","parent":"folder-1"}`),
		"cd": []byte(`{"fileType":"notebook","pages":["p1"]}`),
		"mr": []byte("page"),
	}
	b := newLibraryBuilder(func(uid, hash string) ([]byte, error) { return blobs[hash], nil })
	doc := func(id string, files ...*models.HashEntry) *models.HashDoc {
		return &models.HashDoc{HashEntry: models.HashEntry{EntryName: id}, Files: files}
	}
	tree := &models.HashTree{Hash: "root", Docs: []*models.HashDoc{
		doc("folder-1",
			models.NewHashEntry("mf", "folder-1.metadata", 1),
			models.NewHashEntry("cf", "folder-1.content", 1)),
		doc("child-1",
			models.NewHashEntry("md", "child-1.metadata", 1),
			models.NewHashEntry("cd", "child-1.content", 1),
			models.NewHashEntry("mr", "child-1/p1.rm", 1)),
	}}
	resp := b.build("u", tree)
	for _, entry := range resp.Entries {
		if !entry.Trashed {
			t.Fatalf("entry %s should be trashed: %+v", entry.ID, entry)
		}
	}
}
