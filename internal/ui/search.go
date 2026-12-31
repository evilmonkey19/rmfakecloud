package ui

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ddvk/rmfakecloud/internal/docview"
	"github.com/ddvk/rmfakecloud/internal/search"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const searchRequestWait = 1500 * time.Millisecond

type searchResultItem struct {
	ID               string   `json:"id"`
	Parent           string   `json:"parent"`
	Name             string   `json:"name"`
	Type             string   `json:"type"`
	Tags             []string `json:"tags"`
	PageCount        int      `json:"pageCount"`
	LastOpenedPage   int      `json:"lastOpenedPage"`
	ThumbnailVersion string   `json:"thumbnailVersion"`

	Kind    string `json:"kind"` // name, tag, content
	Page    int    `json:"page,omitempty"`
	Before  string `json:"before,omitempty"`
	Match   string `json:"match,omitempty"`
	After   string `json:"after,omitempty"`
	Snippet string `json:"snippet,omitempty"`
	Tag     string `json:"tag,omitempty"`
}

type searchResponse struct {
	Query   string             `json:"query"`
	Pending int                `json:"pending"`
	Results []searchResultItem `json:"results"`
}

type docSearchMatch struct {
	Page    int    `json:"page"`
	Before  string `json:"before,omitempty"`
	Match   string `json:"match,omitempty"`
	After   string `json:"after,omitempty"`
	Snippet string `json:"snippet,omitempty"`
}

type docSearchPage struct {
	Page    int              `json:"page"`
	Matches []docSearchMatch `json:"matches"`
	Marks   []search.Rect    `json:"marks"`
}

type docSearchResponse struct {
	DocID      string           `json:"docId"`
	Query      string           `json:"query"`
	Pending    int              `json:"pending"`
	MatchCount int              `json:"matchCount"`
	Matches    []docSearchMatch `json:"matches"`
	Pages      []docSearchPage  `json:"pages"`
}

func payloadForSearch(doc *models.HashDoc, docID string) (*models.HashEntry, string) {
	var pdfEntry, epubEntry *models.HashEntry
	for _, f := range doc.Files {
		lower := strings.ToLower(f.EntryName)
		if strings.HasSuffix(lower, ".pdf") && (f.EntryName == docID+".pdf" || pdfEntry == nil) {
			pdfEntry = f
		}
		if strings.HasSuffix(lower, ".epub") && (f.EntryName == docID+".epub" || epubEntry == nil) {
			epubEntry = f
		}
	}
	if pdfEntry != nil {
		return pdfEntry, "pdf"
	}
	if epubEntry != nil {
		return epubEntry, "epub"
	}
	return nil, ""
}

func contentHashOf(doc *models.HashDoc) string {
	for _, f := range doc.Files {
		if f.IsContent() {
			return f.Hash
		}
	}
	return ""
}

func pageSourceNumber(page docview.Page) int {
	if page.Redir != nil && *page.Redir >= 0 {
		return *page.Redir + 1
	}
	return page.Index + 1
}

// buildSearchSource describes the indexable content of one document.
func (app *ReactAppWrapper) buildSearchSource(uid string, doc *models.HashDoc, content *docview.Content) (search.Source, bool) {
	if doc == nil || content == nil {
		return search.Source{}, false
	}
	if string(doc.MetadataFile.CollectionType) == "CollectionType" {
		return search.Source{}, false
	}
	kind := strings.ToLower(content.FileType)
	if kind == "" {
		kind = strings.ToLower(doc.PayloadType)
	}
	payloadEntry, payloadKind := payloadForSearch(doc, doc.EntryName)
	src := search.Source{
		Load: func(hash string) ([]byte, error) {
			return app.readBlob(uid, hash)
		},
		Limits: search.Limits{MaxTextBytes: search.DefaultMaxTextBytes, TimeLimit: search.DefaultTimeLimit},
	}
	switch kind {
	case "pdf", "epub":
		if payloadKind == "pdf" {
			src.Kind = "pdf"
		} else if payloadKind == "epub" {
			src.Kind = "epub"
		} else {
			return search.Source{}, false
		}
		src.PayloadHash = payloadEntry.Hash
		for _, p := range content.Pages {
			src.Pages = append(src.Pages, search.PageSource{
				Number:     p.Index + 1,
				SourcePage: pageSourceNumber(p),
				Tags:       p.Tags,
			})
		}
	default:
		src.Kind = "notebook"
		for _, p := range content.Pages {
			entry := findRMPage(doc, doc.EntryName, p)
			hash := ""
			if entry != nil {
				hash = entry.Hash
			}
			src.Pages = append(src.Pages, search.PageSource{
				Number: p.Index + 1,
				Hash:   hash,
				Tags:   p.Tags,
			})
		}
	}
	if src.PayloadHash == "" && len(src.Pages) == 0 {
		return search.Source{}, false
	}
	return src, true
}

func (app *ReactAppWrapper) docContent(uid string, doc *models.HashDoc) *docview.Content {
	content, _, err := app.library.contentData(uid, contentHashOf(doc))
	if err != nil || content == nil {
		return &docview.Content{}
	}
	return content
}

// warmSearch starts background index builds for the whole library.
func (app *ReactAppWrapper) warmSearch(uid string, tree *models.HashTree) {
	if app.search == nil || tree == nil {
		return
	}
	for _, doc := range tree.Docs {
		if doc == nil || doc.Deleted || string(doc.MetadataFile.CollectionType) == "CollectionType" {
			continue
		}
		content := app.docContent(uid, doc)
		src, ok := app.buildSearchSource(uid, doc, content)
		if !ok {
			continue
		}
		key := search.Key(src)
		app.search.LookupOrStart(key, func(ctx context.Context) (*search.Index, error) {
			return search.Build(ctx, src)
		})
	}
}

func containsFolded(haystack, needle string) bool {
	if needle == "" {
		return false
	}
	return strings.Contains(search.Fold(haystack), needle)
}

func (app *ReactAppWrapper) searchAll(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	resp := searchResponse{Query: q, Results: []searchResultItem{}}
	if q == "" || search.Fold(q) == "" {
		c.JSON(http.StatusOK, resp)
		return
	}
	if app.search == nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "search unavailable"})
		return
	}
	uid := userID(c)
	tree, err := app.blobHandler.GetCachedTree(uid)
	if err != nil {
		app.pageError(c, err)
		return
	}
	lib := app.library.build(uid, tree)
	fq := search.Fold(q)
	docs := make(map[string]*models.HashDoc, len(tree.Docs))
	for _, doc := range tree.Docs {
		if doc != nil && !doc.Deleted {
			docs[doc.EntryName] = doc
		}
	}

	var named []searchResultItem
	type docJob struct {
		entry  libraryEntry
		key    string
		source search.Source
	}
	var jobs []docJob
	for _, entry := range lib.Entries {
		if entry.Trashed || entry.Parent == "trash" {
			continue
		}
		matched := false
		if containsFolded(entry.Name, fq) {
			item := searchResultItem{
				ID:               entry.ID,
				Parent:           entry.Parent,
				Name:             entry.Name,
				Type:             entry.Type,
				Tags:             entry.Tags,
				PageCount:        entry.PageCount,
				LastOpenedPage:   entry.LastOpenedPage,
				ThumbnailVersion: entry.ThumbnailVersion,
				Kind:             "name",
			}
			named = append(named, item)
			matched = true
		}
		if !matched {
			for _, tag := range entry.Tags {
				if containsFolded(tag, fq) {
					named = append(named, searchResultItem{
						ID:               entry.ID,
						Parent:           entry.Parent,
						Name:             entry.Name,
						Type:             entry.Type,
						Tags:             entry.Tags,
						PageCount:        entry.PageCount,
						LastOpenedPage:   entry.LastOpenedPage,
						ThumbnailVersion: entry.ThumbnailVersion,
						Kind:             "tag",
						Tag:              tag,
						Match:            tag,
					})
					break
				}
			}
		}
		if entry.Type == "folder" {
			continue
		}
		doc := docs[entry.ID]
		if doc == nil {
			continue
		}
		src, ok := app.buildSearchSource(uid, doc, app.docContent(uid, doc))
		if !ok {
			continue
		}
		jobs = append(jobs, docJob{entry: entry, key: search.Key(src), source: src})
	}

	// Start every build in parallel, then wait a bounded time for them.
	for _, job := range jobs {
		src := job.source
		app.search.LookupOrStart(job.key, func(ctx context.Context) (*search.Index, error) {
			return search.Build(ctx, src)
		})
	}
	waitCtx, cancel := context.WithTimeout(c.Request.Context(), searchRequestWait)
	defer cancel()
	for {
		allReady := true
		for _, job := range jobs {
			if app.search.Ready(job.key) == nil {
				allReady = false
				break
			}
		}
		if allReady || waitCtx.Err() != nil {
			break
		}
		select {
		case <-time.After(15 * time.Millisecond):
		case <-waitCtx.Done():
		}
	}

	var contentItems []searchResultItem
	for _, job := range jobs {
		idx := app.search.Ready(job.key)
		if idx == nil {
			resp.Pending++
			continue
		}
		hits := idx.Search(q, 8)
		for _, hit := range hits {
			if len(contentItems) >= 80 {
				break
			}
			contentItems = append(contentItems, searchResultItem{
				ID:               job.entry.ID,
				Parent:           job.entry.Parent,
				Name:             job.entry.Name,
				Type:             job.entry.Type,
				Tags:             job.entry.Tags,
				PageCount:        job.entry.PageCount,
				LastOpenedPage:   job.entry.LastOpenedPage,
				ThumbnailVersion: job.entry.ThumbnailVersion,
				Kind:             "content",
				Page:             hit.Page,
				Before:           hit.Before,
				Match:            hit.Match,
				After:            hit.After,
				Snippet:          hit.Snippet,
			})
		}
	}

	sort.SliceStable(named, func(i, j int) bool {
		a, b := named[i], named[j]
		an, bn := search.Fold(a.Name), search.Fold(b.Name)
		// Folders and documents match by name; folder first, then prefix
		// matches, then alphabetical.
		if a.Type == "folder" && b.Type != "folder" {
			return true
		}
		if a.Type != "folder" && b.Type == "folder" {
			return false
		}
		ap := strings.HasPrefix(an, fq)
		bp := strings.HasPrefix(bn, fq)
		if ap != bp {
			return ap
		}
		if an != bn {
			return an < bn
		}
		return a.ID < b.ID
	})
	resp.Results = append(resp.Results, named...)
	resp.Results = append(resp.Results, contentItems...)
	c.Header("Cache-Control", "private, no-cache")
	c.JSON(http.StatusOK, resp)
}

func (app *ReactAppWrapper) searchDocument(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	resp := docSearchResponse{Query: q, Matches: []docSearchMatch{}, Pages: []docSearchPage{}}
	ctx, err := app.loadPageContext(c)
	if err != nil {
		app.pageError(c, err)
		return
	}
	resp.DocID = ctx.docid
	if q == "" || search.Fold(q) == "" {
		c.JSON(http.StatusOK, resp)
		return
	}
	if app.search == nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "search unavailable"})
		return
	}
	src, ok := app.buildSearchSource(ctx.uid, ctx.doc, ctx.content)
	if !ok {
		c.JSON(http.StatusOK, resp)
		return
	}
	key := search.Key(src)
	waitCtx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	app.search.LookupOrStart(key, func(buildCtx context.Context) (*search.Index, error) {
		return search.Build(buildCtx, src)
	})
	idx := app.search.Wait(waitCtx, key)
	if idx == nil {
		resp.Pending = 1
		c.JSON(http.StatusOK, resp)
		return
	}
	hits := idx.Search(q, 100)
	if len(hits) == 0 {
		c.JSON(http.StatusOK, resp)
		return
	}
	pageSource := make(map[int]int, len(src.Pages))
	for _, p := range src.Pages {
		pageSource[p.Number] = p.SourcePage
		if p.SourcePage == 0 {
			pageSource[p.Number] = p.Number
		}
	}
	marksByPage := map[int][]search.Rect{}
	if src.Kind == "pdf" && src.PayloadHash != "" {
		seen := map[int]bool{}
		var queries []search.PDFPageQuery
		for _, hit := range hits {
			sp := pageSource[hit.Page]
			if sp <= 0 {
				sp = hit.Page
			}
			if seen[sp] {
				continue
			}
			seen[sp] = true
			queries = append(queries, search.PDFPageQuery{SourcePage: sp, Query: q})
		}
		if data, err := app.readBlob(ctx.uid, src.PayloadHash); err == nil {
			if results, err := search.PDFMarks(waitCtx, data, queries); err == nil {
				for _, r := range results {
					marksByPage[r.SourcePage] = r.Rects
				}
			} else {
				log.Debug("pdf search marks: ", err)
			}
		}
	}
	type pageGroup struct {
		page    int
		matches []docSearchMatch
	}
	var groupOrder []int
	groups := map[int]*pageGroup{}
	for _, hit := range hits {
		m := docSearchMatch{
			Page:    hit.Page,
			Before:  hit.Before,
			Match:   hit.Match,
			After:   hit.After,
			Snippet: hit.Snippet,
		}
		resp.Matches = append(resp.Matches, m)
		g := groups[hit.Page]
		if g == nil {
			g = &pageGroup{page: hit.Page}
			groups[hit.Page] = g
			groupOrder = append(groupOrder, hit.Page)
		}
		g.matches = append(g.matches, m)
	}
	for _, pageNo := range groupOrder {
		g := groups[pageNo]
		sp := pageSource[pageNo]
		if sp <= 0 {
			sp = pageNo
		}
		marks := marksByPage[sp]
		if marks == nil {
			marks = []search.Rect{}
		}
		resp.Pages = append(resp.Pages, docSearchPage{
			Page:    pageNo,
			Matches: g.matches,
			Marks:   marks,
		})
	}
	resp.MatchCount = len(resp.Matches)
	c.Header("Cache-Control", "private, no-cache")
	c.JSON(http.StatusOK, resp)
}
