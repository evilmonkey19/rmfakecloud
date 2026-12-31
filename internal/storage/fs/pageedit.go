package fs

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/storage"
	"github.com/ddvk/rmfakecloud/internal/storage/models"
	"github.com/google/uuid"
)

type pageObj struct {
	obj      map[string]json.RawMessage
	id       string
	deleted  bool
	template string
	order    int
	hasIdx   bool
	idxStr   string
	idxNum   float64
	idxIsNum bool
}

type contentDoc struct {
	root     map[string]json.RawMessage
	cpages   map[string]json.RawMessage
	pages    []*pageObj
	hidden   []*pageObj
	pageTags []json.RawMessage
	fromV1   bool
}

func jsonTrim(raw json.RawMessage) json.RawMessage {
	return json.RawMessage(strings.TrimSpace(string(raw)))
}

func jsonLWWValue(raw json.RawMessage) json.RawMessage {
	raw = jsonTrim(raw)
	if len(raw) == 0 {
		return nil
	}
	if raw[0] == '{' {
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw, &obj) == nil {
			if v, ok := obj["value"]; ok {
				return jsonTrim(v)
			}
		}
	}
	return raw
}

func jsonStringValue(raw json.RawMessage) string {
	raw = jsonLWWValue(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return n.String()
	}
	return ""
}

func jsonIntValue(raw json.RawMessage) (int, bool) {
	raw = jsonLWWValue(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n, true
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return int(f), true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if v, err := strconv.Atoi(s); err == nil {
			return v, true
		}
	}
	return 0, false
}

func jsonTruthy(raw json.RawMessage) bool {
	raw = jsonLWWValue(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b
	}
	if n, ok := jsonIntValue(raw); ok {
		return n != 0
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		s = strings.ToLower(s)
		return s == "1" || s == "true"
	}
	return false
}

func parsePageObj(raw json.RawMessage, order int) *pageObj {
	raw = jsonTrim(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	p := &pageObj{order: order}
	if raw[0] == '"' {
		var id string
		if json.Unmarshal(raw, &id) != nil || id == "" {
			return nil
		}
		p.id = id
		p.template = "Blank"
		p.obj = map[string]json.RawMessage{}
		setJSONField(p.obj, "id", id)
		setJSONField(p.obj, "template", map[string]any{"timestamp": "1:1", "value": "Blank"})
		return p
	}
	if err := json.Unmarshal(raw, &p.obj); err != nil {
		return nil
	}
	p.id = jsonStringValue(p.obj["id"])
	if p.id == "" {
		return nil
	}
	p.template = jsonStringValue(p.obj["template"])
	if p.template == "" {
		p.template = "Blank"
	}
	p.deleted = jsonTruthy(p.obj["deleted"])
	if idxRaw, ok := p.obj["idx"]; ok {
		val := jsonLWWValue(idxRaw)
		if len(val) > 0 && string(val) != "null" {
			var s string
			var n json.Number
			if json.Unmarshal(val, &s) == nil {
				p.hasIdx = true
				p.idxStr = s
			} else if json.Unmarshal(val, &n) == nil {
				if f, err := n.Float64(); err == nil {
					p.hasIdx = true
					p.idxIsNum = true
					p.idxNum = f
					p.idxStr = n.String()
				}
			}
		}
	}
	return p
}

func sortContentPages(pages []*pageObj) {
	sort.SliceStable(pages, func(i, j int) bool {
		a, b := pages[i], pages[j]
		if a.hasIdx != b.hasIdx {
			return a.hasIdx
		}
		if !a.hasIdx {
			return a.order < b.order
		}
		if a.idxIsNum && b.idxIsNum {
			if a.idxNum != b.idxNum {
				return a.idxNum < b.idxNum
			}
			return a.order < b.order
		}
		if a.idxStr != b.idxStr {
			return a.idxStr < b.idxStr
		}
		return a.order < b.order
	})
}

func parseContentDoc(raw []byte) (*contentDoc, error) {
	d := &contentDoc{root: map[string]json.RawMessage{}}
	if err := json.Unmarshal(raw, &d.root); err != nil {
		return nil, err
	}
	if tagRaw, ok := d.root["pageTags"]; ok && len(jsonTrim(tagRaw)) > 0 && string(jsonTrim(tagRaw)) != "null" {
		if err := json.Unmarshal(tagRaw, &d.pageTags); err != nil {
			d.pageTags = nil
		}
	}
	formatVersion := 0
	if v, ok := jsonIntValue(d.root["formatVersion"]); ok {
		formatVersion = v
	}
	cpRaw, hasCP := d.root["cPages"]
	cpRaw = jsonTrim(cpRaw)
	if formatVersion >= 2 && hasCP && len(cpRaw) > 0 && string(cpRaw) != "null" {
		if err := json.Unmarshal(cpRaw, &d.cpages); err != nil {
			return nil, err
		}
		var pagesRaw []json.RawMessage
		if pRaw, ok := d.cpages["pages"]; ok {
			if err := json.Unmarshal(pRaw, &pagesRaw); err != nil {
				return nil, err
			}
		}
		for i, rawPage := range pagesRaw {
			p := parsePageObj(rawPage, i)
			if p == nil {
				continue
			}
			if p.deleted {
				d.hidden = append(d.hidden, p)
			} else {
				d.pages = append(d.pages, p)
			}
		}
		sortContentPages(d.pages)
		d.fromV1 = false
		return d, nil
	}

	// formatVersion 1 (or a v2 file without cPages): pages can be ids or objects.
	d.fromV1 = true
	var pagesRaw []json.RawMessage
	if pRaw, ok := d.root["pages"]; ok && len(jsonTrim(pRaw)) > 0 && string(jsonTrim(pRaw)) != "null" {
		if err := json.Unmarshal(pRaw, &pagesRaw); err != nil {
			return nil, err
		}
	}
	var redirMap []int
	if rmRaw, ok := d.root["redirectionPageMap"]; ok && len(jsonTrim(rmRaw)) > 0 && string(jsonTrim(rmRaw)) != "null" {
		_ = json.Unmarshal(rmRaw, &redirMap)
	}
	for i, rawPage := range pagesRaw {
		p := parsePageObj(rawPage, i)
		if p == nil {
			continue
		}
		if _, ok := p.obj["redir"]; !ok && i < len(redirMap) {
			setJSONField(p.obj, "redir", map[string]any{"timestamp": "1:2", "value": redirMap[i]})
		}
		if p.deleted {
			d.hidden = append(d.hidden, p)
		} else {
			d.pages = append(d.pages, p)
		}
	}
	return d, nil
}

func idxSequence(count int) []string {
	out := make([]string, count)
	next := []byte{'b', 'a', 'a'}
	for i := 0; i < count; i++ {
		out[i] = string(next)
		// base-26 with a..z digits starting at "baa"
		for j := len(next) - 1; j >= 0; j-- {
			if next[j] < 'z' {
				next[j]++
				break
			}
			next[j] = 'a'
			if j == 0 {
				next = append([]byte{'a'}, next...)
			}
		}
	}
	return out
}

func (d *contentDoc) visibleIDs() map[string]bool {
	ids := make(map[string]bool, len(d.pages))
	for _, p := range d.pages {
		ids[p.id] = true
	}
	return ids
}

func (d *contentDoc) ensureLastOpened() {
	if len(d.pages) == 0 {
		return
	}
	ids := d.visibleIDs()
	var lo map[string]json.RawMessage
	if raw, ok := d.cpages["lastOpened"]; ok {
		_ = json.Unmarshal(raw, &lo)
	}
	if lo == nil {
		lo = map[string]json.RawMessage{}
	}
	if current := jsonStringValue(lo["value"]); current == "" || !ids[current] {
		setJSONField(lo, "value", d.pages[0].id)
		if _, ok := lo["timestamp"]; !ok {
			setJSONField(lo, "timestamp", "1:1")
		}
	}
	d.cpages["lastOpened"] = mustJSONRaw(lo)
}

func mustJSONRaw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func (d *contentDoc) adjustSize(delta int64) {
	if delta == 0 {
		return
	}
	cur := int64(0)
	if raw, ok := d.root["sizeInBytes"]; ok {
		cur = parseSizeInBytes(raw)
	}
	n := cur + delta
	if n < 0 {
		n = 0
	}
	setJSONField(d.root, "sizeInBytes", strconv.FormatInt(n, 10))
}

func (d *contentDoc) serialize() ([]byte, error) {
	seq := idxSequence(len(d.pages))
	for i, p := range d.pages {
		var idxObj map[string]json.RawMessage
		if raw, ok := p.obj["idx"]; ok {
			_ = json.Unmarshal(raw, &idxObj)
		}
		if idxObj == nil {
			idxObj = map[string]json.RawMessage{}
		}
		setJSONField(idxObj, "value", seq[i])
		if _, ok := idxObj["timestamp"]; !ok {
			setJSONField(idxObj, "timestamp", "1:2")
		}
		p.obj["idx"] = mustJSONRaw(idxObj)
		// Ensure the id survives as a plain string.
		setJSONField(p.obj, "id", p.id)
	}

	if d.fromV1 {
		cp := map[string]json.RawMessage{}
		setJSONField(cp, "original", map[string]any{"timestamp": "0:0", "value": -1})
		setJSONField(cp, "uuids", []any{map[string]any{
			"first":  "00000000-0000-0000-0000-000000000001",
			"second": 1,
		}})
		d.cpages = cp
		d.root["cPages"] = mustJSONRaw(cp)
		delete(d.root, "pages")
		delete(d.root, "redirectionPageMap")
		setJSONField(d.root, "formatVersion", 2)
		d.fromV1 = false
	}
	if d.cpages == nil {
		d.cpages = map[string]json.RawMessage{}
	}
	if _, ok := d.cpages["original"]; !ok {
		setJSONField(d.cpages, "original", map[string]any{"timestamp": "0:0", "value": -1})
	}
	d.ensureLastOpened()

	pagesRaw := make([]json.RawMessage, 0, len(d.pages)+len(d.hidden))
	for _, p := range d.pages {
		pagesRaw = append(pagesRaw, mustJSONRaw(p.obj))
	}
	for _, p := range d.hidden {
		pagesRaw = append(pagesRaw, mustJSONRaw(p.obj))
	}
	d.cpages["pages"] = mustJSONRaw(pagesRaw)
	d.root["cPages"] = mustJSONRaw(d.cpages)
	setJSONField(d.root, "pageCount", len(d.pages))
	if _, ok := d.root["pages"]; ok {
		ids := make([]string, 0, len(d.pages))
		for _, p := range d.pages {
			ids = append(ids, p.id)
		}
		setJSONField(d.root, "pages", ids)
	}
	if _, ok := d.root["redirectionPageMap"]; ok {
		redir := make([]int, 0, len(d.pages))
		for _, p := range d.pages {
			if v, ok := jsonIntValue(p.obj["redir"]); ok && v >= 0 {
				redir = append(redir, v)
			} else {
				redir = append(redir, -1)
			}
		}
		setJSONField(d.root, "redirectionPageMap", redir)
	}
	tags := d.pageTags
	if tags == nil {
		tags = []json.RawMessage{}
	}
	d.root["pageTags"] = mustJSONRaw(tags)
	return json.Marshal(d.root)
}

func cloneObj(src map[string]json.RawMessage) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func tagPageID(raw json.RawMessage) string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	return jsonStringValue(obj["pageId"])
}

func tagName(raw json.RawMessage) string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	return jsonStringValue(obj["name"])
}

func (d *contentDoc) tagsForPage(pageID string) []json.RawMessage {
	out := make([]json.RawMessage, 0)
	for _, tag := range d.pageTags {
		if tagPageID(tag) == pageID {
			out = append(out, tag)
		}
	}
	return out
}

func (d *contentDoc) copyTags(fromPageID, toPageID string) {
	for _, raw := range d.tagsForPage(fromPageID) {
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw, &obj) != nil {
			continue
		}
		clone := cloneObj(obj)
		setJSONField(clone, "pageId", toPageID)
		d.pageTags = append(d.pageTags, mustJSONRaw(clone))
	}
}

func (d *contentDoc) removeTagsForPages(ids map[string]bool) {
	kept := d.pageTags[:0]
	for _, raw := range d.pageTags {
		if ids[tagPageID(raw)] {
			continue
		}
		kept = append(kept, raw)
	}
	d.pageTags = kept
}

func (d *contentDoc) addTag(pageID, name string) {
	for _, raw := range d.pageTags {
		if tagPageID(raw) == pageID && tagName(raw) == name {
			return
		}
	}
	tag := map[string]any{"name": name, "pageId": pageID, "timestamp": time.Now().UnixMilli()}
	d.pageTags = append(d.pageTags, mustJSONRaw(tag))
}

func (d *contentDoc) removeTag(pageID, name string) {
	kept := d.pageTags[:0]
	for _, raw := range d.pageTags {
		if tagPageID(raw) == pageID && tagName(raw) == name {
			continue
		}
		kept = append(kept, raw)
	}
	d.pageTags = kept
}

func findDocRMEntry(doc *models.HashDoc, docID, pageID string) *models.HashEntry {
	if pageID == "" {
		return nil
	}
	wanted := docID + "/" + pageID + storage.RmFileExt
	for _, f := range doc.Files {
		if f.EntryName == wanted {
			return f
		}
	}
	return nil
}

func removeDocRMEntry(doc *models.HashDoc, entry *models.HashEntry) {
	if entry == nil {
		return
	}
	kept := doc.Files[:0]
	for _, f := range doc.Files {
		if f == entry {
			continue
		}
		kept = append(kept, f)
	}
	doc.Files = kept
}

// normalizeLegacyEntries renames old numeric page entries to the page id so
// reordering keeps every page paired with its ink.
func normalizeLegacyEntries(doc *models.HashDoc, docID string, pages []*pageObj) {
	for i, p := range pages {
		if findDocRMEntry(doc, docID, p.id) != nil {
			continue
		}
		alt := docID + "/" + strconv.Itoa(i) + storage.RmFileExt
		for _, f := range doc.Files {
			if f.EntryName == alt {
				f.EntryName = docID + "/" + p.id + storage.RmFileExt
				break
			}
		}
	}
}

type docEdit struct {
	ls        *LocalBlobStorage
	doc       *models.HashDoc
	docID     string
	cd        *contentDoc
	sizeDelta int64
}

func loadDocEdit(ls *LocalBlobStorage, tree *models.HashTree, docID string) (*docEdit, error) {
	doc, err := tree.FindDoc(docID)
	if err != nil {
		return nil, err
	}
	if doc.Deleted || doc.MetadataFile.CollectionType == common.CollectionType {
		return nil, errors.New("not a document")
	}
	ce := contentEntry(doc)
	if ce == nil {
		return nil, errors.New("content not found")
	}
	data, err := readBlobBytes(ls, ce.Hash)
	if err != nil {
		return nil, err
	}
	cd, err := parseContentDoc(data)
	if err != nil {
		return nil, err
	}
	return &docEdit{ls: ls, doc: doc, docID: docID, cd: cd}, nil
}

func (e *docEdit) normalize() {
	normalizeLegacyEntries(e.doc, e.docID, e.cd.pages)
}

func (e *docEdit) newBlankPage(template string) (*pageObj, error) {
	if strings.TrimSpace(template) == "" {
		template = "Blank"
	}
	id := uuid.NewString()
	rmBytes, err := blankRMPage()
	if err != nil {
		return nil, err
	}
	hash, size, err := writeBlobBytes(e.ls, rmBytes)
	if err != nil {
		return nil, err
	}
	e.doc.Files = append(e.doc.Files, models.NewHashEntry(hash, e.docID+"/"+id+storage.RmFileExt, size))
	e.sizeDelta += size
	obj := map[string]json.RawMessage{}
	setJSONField(obj, "id", id)
	setJSONField(obj, "idx", map[string]any{"timestamp": "1:2", "value": "baa"})
	setJSONField(obj, "template", map[string]any{"timestamp": "1:1", "value": template})
	return &pageObj{obj: obj, id: id, template: template}, nil
}

func (e *docEdit) newCopyPage(src *pageObj, hash string, size int64, hasRM bool) (*pageObj, error) {
	id := uuid.NewString()
	if !hasRM {
		rmBytes, err := blankRMPage()
		if err != nil {
			return nil, err
		}
		h, sz, err := writeBlobBytes(e.ls, rmBytes)
		if err != nil {
			return nil, err
		}
		hash, size, hasRM = h, sz, true
	}
	obj := cloneObj(src.obj)
	setJSONField(obj, "id", id)
	delete(obj, "deleted")
	delete(obj, "redir")
	setJSONField(obj, "idx", map[string]any{"timestamp": "1:2", "value": "baa"})
	e.doc.Files = append(e.doc.Files, models.NewHashEntry(hash, e.docID+"/"+id+storage.RmFileExt, size))
	e.sizeDelta += size
	template := jsonStringValue(obj["template"])
	if template == "" {
		template = "Blank"
	}
	return &pageObj{obj: obj, id: id, template: template}, nil
}

func pagePositionById(pages []*pageObj, id string) int {
	for i, p := range pages {
		if p.id == id {
			return i
		}
	}
	return -1
}

func pageInsertPos(pages []*pageObj, placement storage.PagePlacement) (int, error) {
	pos := len(pages)
	switch {
	case placement.BeforePageID != "":
		idx := pagePositionById(pages, placement.BeforePageID)
		if idx < 0 {
			return 0, errors.New("target page not found")
		}
		pos = idx
	case placement.AfterPageID != "":
		idx := pagePositionById(pages, placement.AfterPageID)
		if idx < 0 {
			return 0, errors.New("target page not found")
		}
		pos = idx + 1
	case placement.Index != nil:
		pos = *placement.Index
		if pos < 0 {
			pos = 0
		}
		if pos > len(pages) {
			pos = len(pages)
		}
	}
	return pos, nil
}

func insertIntoPages(pages, inserted []*pageObj, placement storage.PagePlacement) ([]*pageObj, error) {
	pos, err := pageInsertPos(pages, placement)
	if err != nil {
		return nil, err
	}
	out := make([]*pageObj, 0, len(pages)+len(inserted))
	out = append(out, pages[:pos]...)
	out = append(out, inserted...)
	out = append(out, pages[pos:]...)
	return out, nil
}

func validatePageIDs(pages []*pageObj, ids []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	valid := map[string]bool{}
	for _, p := range pages {
		valid[p.id] = true
	}
	for _, id := range ids {
		if id == "" {
			continue
		}
		if !valid[id] {
			return nil, fmt.Errorf("page %q not found", id)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil, errors.New("no pages selected")
	}
	return out, nil
}

func (e *docEdit) save() error {
	e.cd.adjustSize(e.sizeDelta)
	contentBytes, err := e.cd.serialize()
	if err != nil {
		return err
	}
	hash, size, err := writeBlobBytes(e.ls, contentBytes)
	if err != nil {
		return err
	}
	ce := contentEntry(e.doc)
	if ce == nil {
		return errors.New("content not found")
	}
	ce.Hash = hash
	ce.Size = size
	pageCount := len(e.cd.pages)
	lastPageIdx := -1
	if loRaw, ok := e.cd.cpages["lastOpened"]; ok {
		var lo map[string]json.RawMessage
		if json.Unmarshal(loRaw, &lo) == nil {
			lastPageIdx = pagePositionById(e.cd.pages, jsonStringValue(lo["value"]))
		}
	}
	err = mutateMetadata(e.ls, e.doc, func(obj map[string]json.RawMessage) {
		last := lastPageIdx
		if last < 0 {
			last, _ = rawJSONInt(obj, "lastOpenedPage")
		}
		if last >= pageCount {
			last = pageCount - 1
		}
		if last < 0 {
			last = 0
		}
		setJSONField(obj, "lastOpenedPage", last)
	})
	if err != nil {
		return err
	}
	documentSize(e.doc)
	if err := e.doc.Rehash(); err != nil {
		return err
	}
	indexReader, err := e.doc.IndexReader()
	if err != nil {
		return err
	}
	return e.ls.Write(e.doc.Hash, indexReader)
}

// AddBlobPages inserts one blank or copied page (blank by default).
func (fs *FileSystemStorage) AddBlobPages(uid, docID string, opts storage.AddPagesOptions) ([]string, error) {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return nil, err
	}
	ls := fs.BlobStorage(uid)
	var created []string
	err = updateTree(tree, ls, func(t *models.HashTree) error {
		created = created[:0]
		edit, err := loadDocEdit(ls, t, docID)
		if err != nil {
			return err
		}
		edit.normalize()
		var newPage *pageObj
		mode := strings.ToLower(strings.TrimSpace(opts.Mode))
		if mode == "copy" {
			srcID := opts.SourcePageID
			if srcID == "" {
				if opts.Placement.BeforePageID != "" {
					srcID = opts.Placement.BeforePageID
				} else if opts.Placement.AfterPageID != "" {
					srcID = opts.Placement.AfterPageID
				}
			}
			idx := pagePositionById(edit.cd.pages, srcID)
			if idx < 0 {
				return errors.New("source page not found")
			}
			src := edit.cd.pages[idx]
			entry := findDocRMEntry(edit.doc, docID, src.id)
			var hash string
			var size int64
			has := false
			if entry != nil {
				hash, size, has = entry.Hash, entry.Size, true
			}
			newPage, err = edit.newCopyPage(src, hash, size, has)
			if err != nil {
				return err
			}
			edit.cd.copyTags(src.id, newPage.id)
		} else {
			newPage, err = edit.newBlankPage(opts.Template)
			if err != nil {
				return err
			}
		}
		pages, err := insertIntoPages(edit.cd.pages, []*pageObj{newPage}, opts.Placement)
		if err != nil {
			return err
		}
		edit.cd.pages = pages
		if err := edit.save(); err != nil {
			return err
		}
		created = append(created, newPage.id)
		return t.Rehash()
	})
	return created, err
}

// MoveBlobPages reorders pages within one document.
func (fs *FileSystemStorage) MoveBlobPages(uid, docID string, pageIDs []string, placement storage.PagePlacement) error {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	ls := fs.BlobStorage(uid)
	return updateTree(tree, ls, func(t *models.HashTree) error {
		edit, err := loadDocEdit(ls, t, docID)
		if err != nil {
			return err
		}
		ids, err := validatePageIDs(edit.cd.pages, pageIDs)
		if err != nil {
			return err
		}
		selected := map[string]bool{}
		for _, id := range ids {
			selected[id] = true
		}
		moving := make([]*pageObj, 0, len(ids))
		remaining := make([]*pageObj, 0, len(edit.cd.pages)-len(ids))
		for _, p := range edit.cd.pages {
			if selected[p.id] {
				moving = append(moving, p)
			} else {
				remaining = append(remaining, p)
			}
		}
		if placement.BeforePageID != "" && selected[placement.BeforePageID] {
			return errors.New("target page is selected")
		}
		if placement.AfterPageID != "" && selected[placement.AfterPageID] {
			return errors.New("target page is selected")
		}
		out, err := insertIntoPages(remaining, moving, placement)
		if err != nil {
			return err
		}
		edit.cd.pages = out
		if err := edit.save(); err != nil {
			return err
		}
		return t.Rehash()
	})
}

// DuplicateBlobPages copies each selected page right after its original.
func (fs *FileSystemStorage) DuplicateBlobPages(uid, docID string, pageIDs []string) ([]string, error) {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return nil, err
	}
	ls := fs.BlobStorage(uid)
	var created []string
	err = updateTree(tree, ls, func(t *models.HashTree) error {
		created = created[:0]
		edit, err := loadDocEdit(ls, t, docID)
		if err != nil {
			return err
		}
		edit.normalize()
		ids, err := validatePageIDs(edit.cd.pages, pageIDs)
		if err != nil {
			return err
		}
		selected := map[string]bool{}
		for _, id := range ids {
			selected[id] = true
		}
		out := make([]*pageObj, 0, len(edit.cd.pages)*2)
		for _, p := range edit.cd.pages {
			out = append(out, p)
			if !selected[p.id] {
				continue
			}
			entry := findDocRMEntry(edit.doc, docID, p.id)
			var hash string
			var size int64
			has := false
			if entry != nil {
				hash, size, has = entry.Hash, entry.Size, true
			}
			copyPage, err := edit.newCopyPage(p, hash, size, has)
			if err != nil {
				return err
			}
			edit.cd.copyTags(p.id, copyPage.id)
			out = append(out, copyPage)
			created = append(created, copyPage.id)
		}
		edit.cd.pages = out
		if err := edit.save(); err != nil {
			return err
		}
		return t.Rehash()
	})
	return created, err
}

// DeleteBlobPages permanently removes pages from a document.
func (fs *FileSystemStorage) DeleteBlobPages(uid, docID string, pageIDs []string) error {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	ls := fs.BlobStorage(uid)
	return updateTree(tree, ls, func(t *models.HashTree) error {
		edit, err := loadDocEdit(ls, t, docID)
		if err != nil {
			return err
		}
		edit.normalize()
		ids, err := validatePageIDs(edit.cd.pages, pageIDs)
		if err != nil {
			return err
		}
		if len(ids) >= len(edit.cd.pages) {
			return errors.New("cannot delete all pages")
		}
		selected := map[string]bool{}
		for _, id := range ids {
			selected[id] = true
			if entry := findDocRMEntry(edit.doc, docID, id); entry != nil {
				edit.sizeDelta -= entry.Size
				removeDocRMEntry(edit.doc, entry)
			}
		}
		kept := make([]*pageObj, 0, len(edit.cd.pages)-len(ids))
		for _, p := range edit.cd.pages {
			if selected[p.id] {
				continue
			}
			kept = append(kept, p)
		}
		edit.cd.pages = kept
		edit.cd.removeTagsForPages(selected)
		if err := edit.save(); err != nil {
			return err
		}
		return t.Rehash()
	})
}

// UpdateBlobPageTags adds and/or removes tags on selected pages.
func (fs *FileSystemStorage) UpdateBlobPageTags(uid, docID string, pageIDs, add, remove []string) error {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return err
	}
	ls := fs.BlobStorage(uid)
	return updateTree(tree, ls, func(t *models.HashTree) error {
		edit, err := loadDocEdit(ls, t, docID)
		if err != nil {
			return err
		}
		ids, err := validatePageIDs(edit.cd.pages, pageIDs)
		if err != nil {
			return err
		}
		cleanRemove := cleanTags(remove)
		cleanAdd := cleanTags(add)
		for _, id := range ids {
			for _, name := range cleanRemove {
				edit.cd.removeTag(id, name)
			}
			for _, name := range cleanAdd {
				edit.cd.addTag(id, name)
			}
		}
		if err := edit.save(); err != nil {
			return err
		}
		return t.Rehash()
	})
}

// TransferBlobPages moves or copies pages from one document to another in a
// single root update.
func (fs *FileSystemStorage) TransferBlobPages(uid, sourceID, targetID string, pageIDs []string, opts storage.TransferPagesOptions) ([]string, error) {
	if sourceID == targetID {
		return nil, errors.New("source and target are the same document")
	}
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = "copy"
	}
	if mode != "move" && mode != "copy" {
		return nil, errors.New("invalid transfer mode")
	}
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return nil, err
	}
	ls := fs.BlobStorage(uid)
	var created []string
	err = updateTree(tree, ls, func(t *models.HashTree) error {
		created = created[:0]
		src, err := loadDocEdit(ls, t, sourceID)
		if err != nil {
			return err
		}
		dst, err := loadDocEdit(ls, t, targetID)
		if err != nil {
			return err
		}
		dst.normalize()
		if mode == "move" {
			src.normalize()
		}
		ids, err := validatePageIDs(src.cd.pages, pageIDs)
		if err != nil {
			return err
		}
		if mode == "move" && len(ids) >= len(src.cd.pages) {
			return errors.New("cannot move all pages out of a document")
		}
		selected := map[string]bool{}
		for _, id := range ids {
			selected[id] = true
		}
		srcPages := make([]*pageObj, 0, len(ids))
		for i, p := range src.cd.pages {
			if selected[p.id] {
				srcPages = append(srcPages, p)
				_ = i
			}
		}
		newPages := make([]*pageObj, 0, len(srcPages))
		usedEntries := make([]*models.HashEntry, 0, len(srcPages))
		for _, p := range srcPages {
			entry := findDocRMEntry(src.doc, sourceID, p.id)
			if entry == nil {
				if idx := pagePositionById(src.cd.pages, p.id); idx >= 0 {
					alt := sourceID + "/" + strconv.Itoa(idx) + storage.RmFileExt
					for _, f := range src.doc.Files {
						if f.EntryName == alt {
							entry = f
							break
						}
					}
				}
			}
			var hash string
			var size int64
			has := false
			if entry != nil {
				hash, size, has = entry.Hash, entry.Size, true
				usedEntries = append(usedEntries, entry)
			}
			var newPage *pageObj
			if has {
				id := uuid.NewString()
				obj := cloneObj(p.obj)
				setJSONField(obj, "id", id)
				delete(obj, "deleted")
				delete(obj, "redir")
				setJSONField(obj, "idx", map[string]any{"timestamp": "1:2", "value": "baa"})
				dst.doc.Files = append(dst.doc.Files, models.NewHashEntry(hash, targetID+"/"+id+storage.RmFileExt, size))
				dst.sizeDelta += size
				template := jsonStringValue(obj["template"])
				if template == "" {
					template = "Blank"
				}
				newPage = &pageObj{obj: obj, id: id, template: template}
				for _, tag := range src.cd.tagsForPage(p.id) {
					var tagObj map[string]json.RawMessage
					if json.Unmarshal(tag, &tagObj) != nil {
						continue
					}
					clone := cloneObj(tagObj)
					setJSONField(clone, "pageId", id)
					dst.cd.pageTags = append(dst.cd.pageTags, mustJSONRaw(clone))
				}
			} else {
				var err error
				newPage, err = dst.newBlankPage(p.template)
				if err != nil {
					return err
				}
			}
			newPages = append(newPages, newPage)
			created = append(created, newPage.id)
		}
		inserted, err := insertIntoPages(dst.cd.pages, newPages, opts.Placement)
		if err != nil {
			return err
		}
		dst.cd.pages = inserted
		if err := dst.save(); err != nil {
			return err
		}
		if mode == "move" {
			kept := make([]*pageObj, 0, len(src.cd.pages)-len(ids))
			for _, p := range src.cd.pages {
				if selected[p.id] {
					continue
				}
				kept = append(kept, p)
			}
			src.cd.pages = kept
			src.cd.removeTagsForPages(selected)
			for _, entry := range usedEntries {
				src.sizeDelta -= entry.Size
				removeDocRMEntry(src.doc, entry)
			}
			if err := src.save(); err != nil {
				return err
			}
		}
		return t.Rehash()
	})
	return created, err
}

// ExportBlobPagesRmDoc builds an rmdoc archive with only the selected pages.
func (fs *FileSystemStorage) ExportBlobPagesRmDoc(uid, docID string, pageIDs []string) (io.ReadCloser, error) {
	tree, err := fs.GetCachedTree(uid)
	if err != nil {
		return nil, err
	}
	doc, err := tree.FindDoc(docID)
	if err != nil {
		return nil, err
	}
	if doc.Deleted || doc.MetadataFile.CollectionType == common.CollectionType {
		return nil, errors.New("not a document")
	}
	ls := fs.BlobStorage(uid)
	ce := contentEntry(doc)
	if ce == nil {
		return nil, errors.New("content not found")
	}
	contentBytes, err := readBlobBytes(ls, ce.Hash)
	if err != nil {
		return nil, err
	}
	cd, err := parseContentDoc(contentBytes)
	if err != nil {
		return nil, err
	}
	selected := map[string]bool{}
	if len(pageIDs) == 0 {
		for _, p := range cd.pages {
			selected[p.id] = true
		}
	} else {
		for _, id := range pageIDs {
			if pagePositionById(cd.pages, id) >= 0 {
				selected[id] = true
			}
		}
		if len(selected) == 0 {
			return nil, errors.New("no pages selected")
		}
	}
	kept := make([]*pageObj, 0, len(selected))
	keptIDs := map[string]bool{}
	var selectedPagesSize int64
	for _, p := range cd.pages {
		if !selected[p.id] {
			continue
		}
		kept = append(kept, p)
		keptIDs[p.id] = true
		if entry := findDocRMEntry(doc, docID, p.id); entry != nil {
			selectedPagesSize += entry.Size
		}
	}
	cd.pages = kept
	// Remove tags that belonged to pages not selected.
	tagKept := cd.pageTags[:0]
	for _, raw := range cd.pageTags {
		if keptIDs[tagPageID(raw)] {
			tagKept = append(tagKept, raw)
		}
	}
	cd.pageTags = tagKept
	setJSONField(cd.root, "sizeInBytes", strconv.FormatInt(selectedPagesSize, 10))
	newContent, err := cd.serialize()
	if err != nil {
		return nil, err
	}

	metaEntry := metadataEntry(doc)
	if metaEntry == nil {
		return nil, errors.New("metadata not found")
	}
	metaBytes, err := readBlobBytes(ls, metaEntry.Hash)
	if err != nil {
		return nil, err
	}
	metaObj, err := decodeJSONObject(metaBytes)
	if err != nil {
		return nil, err
	}
	last, ok := rawJSONInt(metaObj, "lastOpenedPage")
	if !ok || last < 0 || last >= len(kept) {
		if len(kept) > 0 {
			last = 0
		} else {
			last = 0
		}
	}
	setJSONField(metaObj, "lastOpenedPage", last)
	setJSONField(metaObj, "version", 1)
	newMeta, err := json.Marshal(metaObj)
	if err != nil {
		return nil, err
	}

	newID := uuid.NewString()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeEntry := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := writeEntry(newID+storage.MetadataFileExt, newMeta); err != nil {
		return nil, err
	}
	if err := writeEntry(newID+storage.ContentFileExt, newContent); err != nil {
		return nil, err
	}
	for _, p := range kept {
		entry := findDocRMEntry(doc, docID, p.id)
		if entry == nil {
			continue
		}
		data, err := readBlobBytes(ls, entry.Hash)
		if err != nil {
			return nil, err
		}
		if err := writeEntry(newID+"/"+p.id+storage.RmFileExt, data); err != nil {
			return nil, err
		}
	}
	payload, kind := "", ""
	for _, f := range doc.Files {
		lower := strings.ToLower(f.EntryName)
		if strings.HasSuffix(lower, storage.PdfFileExt) {
			payload, kind = f.Hash, ".pdf"
			break
		}
		if strings.HasSuffix(lower, storage.EpubFileExt) {
			payload, kind = f.Hash, ".epub"
		}
	}
	if payload != "" {
		data, err := readBlobBytes(ls, payload)
		if err != nil {
			return nil, err
		}
		if err := writeEntry(newID+kind, data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(buf.Bytes())), nil
}
