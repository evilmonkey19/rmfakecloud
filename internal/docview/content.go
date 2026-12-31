// Package docview parses .content files and resolves page order for the web UI.
package docview

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Page is one ordered, non-deleted page of a document.
type Page struct {
	ID       string   `json:"id"`
	Index    int      `json:"index"`
	Template string   `json:"template"`
	Tags     []string `json:"tags"`
	Redir    *int     `json:"redir,omitempty"`
}

// PageTag is one entry of the .content pageTags array.
type PageTag struct {
	Name   string
	PageID string
}

// Content is the parsed subset of a reMarkable .content file needed by the UI.
type Content struct {
	FileType      string
	FormatVersion int
	Pages         []Page
	DocTags       []string
	PageTags      []PageTag
}

func lwwValue(raw json.RawMessage) json.RawMessage {
	raw = trim(raw)
	if len(raw) == 0 {
		return nil
	}
	if raw[0] == '{' {
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw, &obj) == nil {
			if v, ok := obj["value"]; ok {
				return trim(v)
			}
		}
	}
	return raw
}

func trim(b json.RawMessage) json.RawMessage {
	return json.RawMessage(strings.TrimSpace(string(b)))
}

func rawString(raw json.RawMessage) string {
	raw = lwwValue(raw)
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

func rawInt(raw json.RawMessage) (int, bool) {
	raw = lwwValue(raw)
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

func rawTruthy(raw json.RawMessage) bool {
	raw = lwwValue(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b
	}
	if n, ok := rawInt(raw); ok {
		return n != 0
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		s = strings.ToLower(s)
		return s == "1" || s == "true"
	}
	return false
}

func parseTagList(raw json.RawMessage) []string {
	raw = trim(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil
	}
	var out []string
	for _, item := range arr {
		item = trim(item)
		if len(item) == 0 {
			continue
		}
		if item[0] == '"' {
			var s string
			if json.Unmarshal(item, &s) == nil && s != "" {
				out = append(out, s)
			}
			continue
		}
		var obj struct {
			Name json.RawMessage `json:"name"`
		}
		if json.Unmarshal(item, &obj) == nil {
			if name := rawString(obj.Name); name != "" {
				out = append(out, name)
			}
		}
	}
	return out
}

func parsePageTagList(raw json.RawMessage) (map[string][]string, []PageTag) {
	result := map[string][]string{}
	var list []PageTag
	raw = trim(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return result, list
	}
	var arr []struct {
		Name   json.RawMessage `json:"name"`
		PageID json.RawMessage `json:"pageId"`
	}
	if err := json.Unmarshal(raw, &arr); err != nil {
		return result, list
	}
	for _, t := range arr {
		name := rawString(t.Name)
		pageID := rawString(t.PageID)
		if name != "" && pageID != "" {
			result[pageID] = append(result[pageID], name)
			list = append(list, PageTag{Name: name, PageID: pageID})
		}
	}
	return result, list
}

func parseFormatVersion(raw json.RawMessage) int {
	if n, ok := rawInt(raw); ok {
		return n
	}
	return 0
}

// ParseContent parses formatVersion 1 (`pages`) and 2 (`cPages`) content.
func ParseContent(data []byte) (*Content, error) {
	var raw struct {
		FileType       string          `json:"fileType"`
		FormatVersion  json.RawMessage `json:"formatVersion"`
		Pages          json.RawMessage `json:"pages"`
		CPages         json.RawMessage `json:"cPages"`
		Tags           json.RawMessage `json:"tags"`
		PageTags       json.RawMessage `json:"pageTags"`
		RedirectionMap json.RawMessage `json:"redirectionPageMap"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	c := &Content{
		FileType:      raw.FileType,
		FormatVersion: parseFormatVersion(raw.FormatVersion),
		DocTags:       parseTagList(raw.Tags),
	}
	pageTags, pageTagList := parsePageTagList(raw.PageTags)
	c.PageTags = pageTagList
	cPages := trim(raw.CPages)
	pagesRaw := trim(raw.Pages)
	if c.FormatVersion == 0 {
		if len(cPages) > 0 && string(cPages) != "null" {
			c.FormatVersion = 2
		} else {
			c.FormatVersion = 1
		}
	}
	if c.FormatVersion >= 2 && len(cPages) > 0 && string(cPages) != "null" {
		var cp struct {
			Pages []map[string]json.RawMessage `json:"pages"`
		}
		if err := json.Unmarshal(cPages, &cp); err != nil {
			return nil, fmt.Errorf("invalid cPages: %w", err)
		}
		type ordered struct {
			page     Page
			order    int
			hasIdx   bool
			idxStr   string
			idxNum   float64
			idxIsNum bool
		}
		list := make([]ordered, 0, len(cp.Pages))
		for i, p := range cp.Pages {
			id := rawString(p["id"])
			if id == "" {
				continue
			}
			page := Page{ID: id, Template: rawString(p["template"])}
			if page.Template == "" {
				page.Template = "Blank"
			}
			if v, ok := rawInt(p["redir"]); ok {
				page.Redir = &v
			}
			if rawTruthy(p["deleted"]) {
				continue
			}
			page.Tags = append(page.Tags, pageTags[id]...)
			if rawTags, ok := p["tags"]; ok {
				page.Tags = append(page.Tags, parseTagList(rawTags)...)
			}
			o := ordered{page: page, order: i}
			if idxRaw, ok := p["idx"]; ok {
				idxVal := lwwValue(idxRaw)
				if len(idxVal) > 0 && string(idxVal) != "null" {
					var s string
					var n json.Number
					if json.Unmarshal(idxVal, &s) == nil {
						o.hasIdx = true
						o.idxStr = s
					} else if json.Unmarshal(idxVal, &n) == nil {
						if f, err := n.Float64(); err == nil {
							o.hasIdx = true
							o.idxIsNum = true
							o.idxNum = f
							o.idxStr = n.String()
						}
					}
				}
			}
			list = append(list, o)
		}
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i], list[j]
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
		for i, o := range list {
			o.page.Index = i
			c.Pages = append(c.Pages, o.page)
		}
		return c, nil
	}
	// formatVersion 1: pages is an array of page ids (sometimes objects).
	var pages []json.RawMessage
	if len(pagesRaw) > 0 && string(pagesRaw) != "null" {
		if err := json.Unmarshal(pagesRaw, &pages); err != nil {
			return nil, fmt.Errorf("invalid pages: %w", err)
		}
	}
	var redirMap []int
	if rm := trim(raw.RedirectionMap); len(rm) > 0 && string(rm) != "null" {
		_ = json.Unmarshal(rm, &redirMap)
	}
	idx := 0
	for i, p := range pages {
		p = trim(p)
		if len(p) == 0 || string(p) == "null" {
			continue
		}
		var page Page
		if p[0] == '"' {
			var id string
			if err := json.Unmarshal(p, &id); err != nil {
				continue
			}
			page = Page{ID: id, Template: "Blank"}
		} else {
			var obj map[string]json.RawMessage
			if err := json.Unmarshal(p, &obj); err != nil {
				continue
			}
			if rawTruthy(obj["deleted"]) {
				continue
			}
			page = Page{ID: rawString(obj["id"]), Template: rawString(obj["template"])}
			if page.Template == "" {
				page.Template = "Blank"
			}
			if v, ok := rawInt(obj["redir"]); ok {
				page.Redir = &v
			}
		}
		if page.ID == "" {
			continue
		}
		if page.Redir == nil && i < len(redirMap) {
			v := redirMap[i]
			page.Redir = &v
		}
		page.Index = idx
		idx++
		page.Tags = append(page.Tags, pageTags[page.ID]...)
		c.Pages = append(c.Pages, page)
	}
	return c, nil
}

// PageByID returns the ordered page with the given id.
func (c *Content) PageByID(id string) (Page, bool) {
	for _, p := range c.Pages {
		if p.ID == id {
			return p, true
		}
	}
	return Page{}, false
}
