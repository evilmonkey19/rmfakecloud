package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/config"
	"github.com/ddvk/rmfakecloud/internal/rm6"
	"github.com/ddvk/rmfakecloud/internal/storage/fs"
	"github.com/gin-gonic/gin"
)

type pageVersionBench struct {
	t      *testing.T
	store  *fs.FileSystemStorage
	app    *ReactAppWrapper
	router *gin.Engine
	docID  string
}

func newPageVersionBench(t *testing.T) *pageVersionBench {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dataDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dataDir, "users", "alice", fs.SyncFolder), 0700); err != nil {
		t.Fatal(err)
	}
	store := fs.NewStorage(&config.Config{DataDir: dataDir, HashSchemaVersion: "4"})
	if err := store.CreateEmptyRoot("alice"); err != nil {
		t.Fatal(err)
	}
	doc, err := store.CreateBlobNotebook("alice", "Notes", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := store.AppendBlobPage("alice", doc.ID); err != nil {
		t.Fatal(err)
	}
	app := &ReactAppWrapper{blobHandler: store}
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set(userIDContextKey, "alice") })
	router.GET("/ui/api/documents/:docid/pages", app.listDocumentPages)
	router.GET("/ui/api/documents/:docid/pages/:pageid", app.getPageSVG)
	router.GET("/ui/api/documents/:docid/thumbnail", app.getDocumentThumbnail)
	return &pageVersionBench{t: t, store: store, app: app, router: router, docID: doc.ID}
}

func (b *pageVersionBench) get(path, ifNoneMatch string) *httptest.ResponseRecorder {
	b.t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	w := httptest.NewRecorder()
	b.router.ServeHTTP(w, req)
	return w
}

func (b *pageVersionBench) pages() []apiPage {
	b.t.Helper()
	w := b.get("/ui/api/documents/"+b.docID+"/pages", "")
	if w.Code != http.StatusOK {
		b.t.Fatalf("page list: %d %s", w.Code, w.Body)
	}
	var resp apiPagesResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		b.t.Fatal(err)
	}
	return resp.Pages
}

// write changes the page file, as a sync from the tablet would.
func (b *pageVersionBench) write(pageID, text string) {
	b.t.Helper()
	tree, err := b.store.GetCachedTree("alice")
	if err != nil {
		b.t.Fatal(err)
	}
	doc, err := tree.FindDoc(b.docID)
	if err != nil {
		b.t.Fatal(err)
	}
	hash := ""
	for _, f := range doc.Files {
		if f.EntryName == b.docID+"/"+pageID+".rm" && f.Size > 0 {
			hash = f.Hash
		}
	}
	paragraphs := []rm6.EditParagraph{{Runs: []rm6.EditRun{{Text: text}}}}
	if _, err := b.store.SaveBlobPageText("alice", b.docID, pageID, hash, paragraphs); err != nil {
		b.t.Fatal(err)
	}
}

func isImmutable(w *httptest.ResponseRecorder) bool {
	return strings.Contains(w.Header().Get("Cache-Control"), "immutable")
}

func TestPageAddressChangesWithItsInk(t *testing.T) {
	b := newPageVersionBench(t)
	before := b.pages()
	again := b.pages()
	for i := range before {
		if before[i].SVGURL != again[i].SVGURL || before[i].ThumbnailURL != again[i].ThumbnailURL {
			t.Fatalf("page %d: the address changed without a change of the page", i+1)
		}
		if !strings.Contains(before[i].SVGURL, "?v=") || !strings.Contains(before[i].ThumbnailURL, "&v=") {
			t.Fatalf("page %d has no version: %s %s", i+1, before[i].SVGURL, before[i].ThumbnailURL)
		}
	}

	b.write(before[0].ID, "changed")

	after := b.pages()
	if after[0].SVGURL == before[0].SVGURL || after[0].ThumbnailURL == before[0].ThumbnailURL {
		t.Fatal("the changed page kept its address")
	}
	if after[1].SVGURL != before[1].SVGURL || after[1].ThumbnailURL != before[1].ThumbnailURL {
		t.Fatal("the other page lost its address")
	}
}

func TestOnlyTheCurrentPageVersionIsImmutable(t *testing.T) {
	b := newPageVersionBench(t)
	old := b.pages()[0]
	b.write(old.ID, "changed")
	current := b.pages()[0]
	bare, _, _ := strings.Cut(current.SVGURL, "?")
	bareThumb, _, _ := strings.Cut(current.ThumbnailURL, "&v=")

	for _, url := range []string{current.SVGURL, current.ThumbnailURL} {
		if w := b.get(url, ""); w.Code != http.StatusOK || !isImmutable(w) {
			t.Errorf("%s: %d %q, want an immutable answer", url, w.Code, w.Header().Get("Cache-Control"))
		}
	}
	for _, url := range []string{bare, old.SVGURL, bareThumb, old.ThumbnailURL} {
		w := b.get(url, "")
		if w.Code != http.StatusOK || isImmutable(w) {
			t.Errorf("%s: %d %q, want an answer that is checked again", url, w.Code, w.Header().Get("Cache-Control"))
		}
		if !strings.Contains(w.Body.String(), "changed") {
			t.Errorf("%s does not show the current page", url)
		}
	}
}
