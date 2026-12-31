package ui

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/docview"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
	"github.com/gin-gonic/gin"
)

// libraryEntry is one flat item of the library API. Folders and documents are
// returned in the same list; the UI builds its folder/document views from it.
type libraryEntry struct {
	ID               string   `json:"id"`
	Parent           string   `json:"parent"`
	Name             string   `json:"name"`
	Type             string   `json:"type"`
	Pinned           bool     `json:"pinned"`
	Tags             []string `json:"tags"`
	PageCount        int      `json:"pageCount"`
	LastOpenedPage   int      `json:"lastOpenedPage"`
	Created          int64    `json:"created"`
	Modified         int64    `json:"modified"`
	Opened           int64    `json:"opened"`
	Size             int64    `json:"size"`
	Trashed          bool     `json:"trashed"`
	ThumbnailVersion string   `json:"thumbnailVersion"`
}

type libraryPage struct {
	DocID            string   `json:"docId"`
	DocName          string   `json:"docName"`
	DocType          string   `json:"docType"`
	PageID           string   `json:"pageId"`
	PageIndex        int      `json:"pageIndex"`
	PageNumber       int      `json:"pageNumber"`
	PageCount        int      `json:"pageCount"`
	Tags             []string `json:"tags"`
	Pinned           bool     `json:"pinned"`
	Trashed          bool     `json:"trashed"`
	Opened           int64    `json:"opened"`
	ThumbnailVersion string   `json:"thumbnailVersion"`
}

type libraryResponse struct {
	Entries []libraryEntry `json:"entries"`
	Pages   []libraryPage  `json:"pages"`
}

// rawLibraryMetadata is read directly from the .metadata blob so we keep every
// field we do not understand untouched. The hash tree's MetadataFile struct is
// only a subset used for indexing.
type rawLibraryMetadata struct {
	VisibleName    string          `json:"visibleName"`
	CollectionType string          `json:"type"`
	Parent         string          `json:"parent"`
	CreatedTime    json.RawMessage `json:"createdTime"`
	LastModified   json.RawMessage `json:"lastModified"`
	LastOpened     json.RawMessage `json:"lastOpened"`
	LastOpenedPage json.RawMessage `json:"lastOpenedPage"`
	Pinned         bool            `json:"pinned"`
	Deleted        bool            `json:"deleted"`
}

type rawContentExtra struct {
	PageCount   int             `json:"pageCount"`
	SizeInBytes json.RawMessage `json:"sizeInBytes"`
}

func parseTimeMillis(raw json.RawMessage) int64 {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var str string
		if json.Unmarshal(raw, &str) == nil {
			s = strings.TrimSpace(str)
		}
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int64(f)
	}
	return 0
}

func parseRawInt(raw json.RawMessage) (int, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, false
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var str string
		if json.Unmarshal(raw, &str) == nil {
			s = strings.TrimSpace(str)
		}
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int(f), true
	}
	return 0, false
}

func parseLibraryMetadata(data []byte) (*rawLibraryMetadata, error) {
	m := &rawLibraryMetadata{}
	if err := json.Unmarshal(data, m); err != nil {
		return nil, err
	}
	return m, nil
}

func parseContentExtra(data []byte) rawContentExtra {
	var extra rawContentExtra
	_ = json.Unmarshal(data, &extra)
	return extra
}

type cachedContent struct {
	content *docview.Content
	extra   rawContentExtra
}

type libraryBuilder struct {
	mu        sync.Mutex
	meta      map[string]*rawLibraryMetadata
	content   map[string]cachedContent
	responses map[string]libraryResponseCache
	load      func(uid, hash string) ([]byte, error)
}

type libraryResponseCache struct {
	hash     string
	response *libraryResponse
}

func newLibraryBuilder(load func(uid, hash string) ([]byte, error)) *libraryBuilder {
	return &libraryBuilder{
		meta:      make(map[string]*rawLibraryMetadata),
		content:   make(map[string]cachedContent),
		responses: make(map[string]libraryResponseCache),
		load:      load,
	}
}

func (b *libraryBuilder) metadata(uid, hash string) (*rawLibraryMetadata, error) {
	if hash == "" {
		return nil, io.ErrUnexpectedEOF
	}
	b.mu.Lock()
	m, ok := b.meta[hash]
	b.mu.Unlock()
	if ok {
		return m, nil
	}
	data, err := b.load(uid, hash)
	if err != nil {
		return nil, err
	}
	m, err = parseLibraryMetadata(data)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.meta[hash] = m
	b.mu.Unlock()
	return m, nil
}

func (b *libraryBuilder) contentData(uid, hash string) (*docview.Content, rawContentExtra, error) {
	if hash == "" {
		return &docview.Content{}, rawContentExtra{}, nil
	}
	b.mu.Lock()
	cached, ok := b.content[hash]
	b.mu.Unlock()
	if ok {
		return cached.content, cached.extra, nil
	}
	data, err := b.load(uid, hash)
	if err != nil {
		return nil, rawContentExtra{}, err
	}
	c, err := docview.ParseContent(data)
	if err != nil {
		c = &docview.Content{}
	}
	extra := parseContentExtra(data)
	b.mu.Lock()
	b.content[hash] = cachedContent{content: c, extra: extra}
	b.mu.Unlock()
	return c, extra, nil
}

func findLibraryEntries(doc *models.HashDoc) (meta, content, payload *models.HashEntry) {
	for _, f := range doc.Files {
		if f.IsMetadata() {
			meta = f
		}
		if f.IsContent() {
			content = f
		}
		lower := strings.ToLower(f.EntryName)
		if payload == nil && (strings.HasSuffix(lower, ".pdf") || strings.HasSuffix(lower, ".epub")) {
			payload = f
		}
	}
	return
}

func findRMPage(doc *models.HashDoc, docID string, page docview.Page) *models.HashEntry {
	wanted := docID + "/" + page.ID + ".rm"
	for _, f := range doc.Files {
		if f.EntryName == wanted {
			return f
		}
	}
	alt := docID + "/" + strconv.Itoa(page.Index) + ".rm"
	for _, f := range doc.Files {
		if f.EntryName == alt {
			return f
		}
	}
	return nil
}

func entryKind(meta *rawLibraryMetadata, content *docview.Content, doc *models.HashDoc, payload *models.HashEntry) string {
	if (meta != nil && meta.CollectionType == string(common.CollectionType)) ||
		(doc.MetadataFile.CollectionType == common.CollectionType) {
		return "folder"
	}
	ft := strings.ToLower(content.FileType)
	if ft == "" {
		ft = strings.ToLower(doc.PayloadType)
	}
	switch ft {
	case "pdf":
		return "pdf"
	case "epub":
		return "epub"
	case "notebook":
		return "notebook"
	}
	if payload != nil {
		lower := strings.ToLower(payload.EntryName)
		if strings.HasSuffix(lower, ".pdf") {
			return "pdf"
		}
		if strings.HasSuffix(lower, ".epub") {
			return "epub"
		}
	}
	return "notebook"
}

func (b *libraryBuilder) build(uid string, tree *models.HashTree) *libraryResponse {
	if tree == nil {
		return &libraryResponse{Entries: []libraryEntry{}, Pages: []libraryPage{}}
	}
	rootHash := tree.Hash
	b.mu.Lock()
	if cached, ok := b.responses[uid]; ok && cached.response != nil && cached.hash == rootHash {
		b.mu.Unlock()
		return cached.response
	}
	b.mu.Unlock()

	entries := make([]libraryEntry, 0, len(tree.Docs))
	allPages := make([]libraryPage, 0)
	for _, doc := range tree.Docs {
		if doc == nil || doc.Deleted {
			continue
		}
		metaEntry, contentEntry, payloadEntry := findLibraryEntries(doc)
		meta := &rawLibraryMetadata{
			VisibleName:    doc.MetadataFile.DocumentName,
			CollectionType: string(doc.MetadataFile.CollectionType),
			Parent:         doc.MetadataFile.Parent,
			Pinned:         doc.MetadataFile.Pinned,
			Deleted:        doc.MetadataFile.Deleted,
		}
		if metaEntry != nil {
			if parsed, err := b.metadata(uid, metaEntry.Hash); err == nil && parsed != nil {
				meta = parsed
			}
		}
		contentHash := ""
		if contentEntry != nil {
			contentHash = contentEntry.Hash
		}
		content, extra, err := b.contentData(uid, contentHash)
		if err != nil {
			content = &docview.Content{}
		}
		kind := entryKind(meta, content, doc, payloadEntry)

		name := meta.VisibleName
		if name == "" {
			name = doc.MetadataFile.DocumentName
		}
		parent := meta.Parent
		pageCount := len(content.Pages)
		if pageCount == 0 && extra.PageCount > 0 {
			pageCount = extra.PageCount
		}
		lastOpenedPage, ok := parseRawInt(meta.LastOpenedPage)
		if !ok {
			lastOpenedPage = doc.MetadataFile.LastOpenedPage
		}
		if lastOpenedPage < 0 {
			lastOpenedPage = 0
		}
		if pageCount > 0 && lastOpenedPage >= pageCount {
			lastOpenedPage = pageCount - 1
		}
		tags := content.DocTags
		if tags == nil {
			tags = []string{}
		}
		size := doc.Size
		if size == 0 {
			var s string
			if json.Unmarshal(extra.SizeInBytes, &s) == nil {
				if n, err := strconv.ParseInt(s, 10, 64); err == nil {
					size = n
				}
			}
		}

		// The thumbnail for notebooks and ebook covers is the first page; for
		// PDFs it is the last opened page. Page order comes from .content.
		pageIdx := -1
		switch kind {
		case "notebook", "epub":
			pageIdx = 0
		case "pdf":
			pageIdx = lastOpenedPage
		}
		pageEntry := (*models.HashEntry)(nil)
		if pageIdx >= 0 && pageIdx < len(content.Pages) {
			pageEntry = findRMPage(doc, doc.EntryName, content.Pages[pageIdx])
		}
		versionParts := []string{}
		if contentHash != "" {
			versionParts = append(versionParts, contentHash)
		}
		if pageEntry != nil {
			versionParts = append(versionParts, pageEntry.Hash)
		}
		if payloadEntry != nil && (kind == "pdf" || kind == "epub") {
			versionParts = append(versionParts, payloadEntry.Hash)
		}
		thumbVersion := ""
		if len(versionParts) > 0 {
			thumbVersion = sha256Hex(strings.Join(versionParts, "|"))
		}

		entry := libraryEntry{
			ID:               doc.EntryName,
			Parent:           parent,
			Name:             name,
			Type:             kind,
			Pinned:           meta.Pinned,
			Tags:             tags,
			PageCount:        pageCount,
			LastOpenedPage:   lastOpenedPage,
			Created:          parseTimeMillis(meta.CreatedTime),
			Modified:         parseTimeMillis(meta.LastModified),
			Opened:           parseTimeMillis(meta.LastOpened),
			Size:             size,
			Trashed:          parent == "trash" || meta.Deleted,
			ThumbnailVersion: thumbVersion,
		}
		entries = append(entries, entry)
		if len(content.PageTags) > 0 {
			pageTagMap := map[string][]string{}
			for _, pt := range content.PageTags {
				pageTagMap[pt.PageID] = append(pageTagMap[pt.PageID], pt.Name)
			}
			for _, page := range content.Pages {
				pageTags := pageTagMap[page.ID]
				if len(pageTags) == 0 {
					continue
				}
				allPages = append(allPages, libraryPage{
					DocID:            doc.EntryName,
					DocName:          name,
					DocType:          kind,
					PageID:           page.ID,
					PageIndex:        page.Index,
					PageNumber:       page.Index + 1,
					PageCount:        pageCount,
					Tags:             pageTags,
					Pinned:           meta.Pinned,
					Trashed:          entry.Trashed,
					Opened:           entry.Opened,
					ThumbnailVersion: thumbVersion,
				})
			}
		}
	}
	// Content of a trashed folder keeps the folder as its parent, so mark
	// descendants as trashed too and keep them out of every other view.
	byID := make(map[string]*libraryEntry, len(entries))
	for i := range entries {
		byID[entries[i].ID] = &entries[i]
	}
	var ancestorTrashed func(parent string, seen map[string]bool) bool
	ancestorTrashed = func(parent string, seen map[string]bool) bool {
		if parent == "" {
			return false
		}
		if parent == "trash" {
			return true
		}
		if seen[parent] {
			return false
		}
		seen[parent] = true
		entry, ok := byID[parent]
		if !ok {
			return false
		}
		if entry.Trashed {
			return true
		}
		return ancestorTrashed(entry.Parent, seen)
	}
	for i := range entries {
		if entries[i].Trashed {
			continue
		}
		entries[i].Trashed = ancestorTrashed(entries[i].Parent, map[string]bool{})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Name != entries[j].Name {
			return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
		}
		return entries[i].ID < entries[j].ID
	})
	resp := &libraryResponse{Entries: entries, Pages: allPages}
	b.mu.Lock()
	b.responses[uid] = libraryResponseCache{hash: rootHash, response: resp}
	b.mu.Unlock()
	return resp
}

func (app *ReactAppWrapper) getLibrary(c *gin.Context) {
	uid := userID(c)
	tree, err := app.blobHandler.GetCachedTree(uid)
	if err != nil {
		app.pageError(c, err)
		return
	}
	resp := app.library.build(uid, tree)
	go app.warmSearch(uid, tree)
	c.Header("Cache-Control", "private, no-cache")
	c.JSON(http.StatusOK, resp)
}
