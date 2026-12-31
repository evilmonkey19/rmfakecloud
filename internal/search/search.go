// Package search builds bounded, cached text indexes for documents and finds
// matches with case and accent insensitive snippets.
package search

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	// DefaultMaxTextBytes bounds the text kept for one document.
	DefaultMaxTextBytes = 256 << 10
	// DefaultTimeLimit bounds index build time for one document.
	DefaultTimeLimit = 4 * time.Second
	// DefaultMaxHits bounds matches returned from a single document.
	DefaultMaxHits = 50
)

// Limits configures bounds for a single index build.
type Limits struct {
	MaxTextBytes int
	TimeLimit    time.Duration
}

func (l Limits) maxBytes() int {
	if l.MaxTextBytes <= 0 {
		return DefaultMaxTextBytes
	}
	return l.MaxTextBytes
}

// PageSource describes one reader page and where its text comes from.
type PageSource struct {
	// Number is the 1-based reader page number (the page navigated to).
	Number int
	// Hash is the .rm blob hash for notebook pages.
	Hash string
	// SourcePage is the 1-based page in the PDF payload or EPUB spine.
	SourcePage int
	// Tags are tags assigned to the page.
	Tags []string
}

// Source describes a document to index.
type Source struct {
	Kind        string // notebook, pdf or epub
	Pages       []PageSource
	PayloadHash string
	Tags        []string
	Load        func(hash string) ([]byte, error)
	Limits      Limits
}

// Page is the indexed text of one reader page.
type Page struct {
	Number  int
	Text    string
	Fold    string
	Offsets []int32
}

// Index is the text index of one document.
type Index struct {
	Pages     []Page
	Tags      []string
	Truncated bool
	bytes     int
}

// Hit is a single content match with a readable snippet.
type Hit struct {
	Page    int    `json:"page"`
	Before  string `json:"before"`
	Match   string `json:"match"`
	After   string `json:"after"`
	Snippet string `json:"snippet"`
}

// Rect is a normalized highlight rectangle (0..1 of the page).
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Key identifies an index by its blob content so it is reused until a blob
// changes.
func Key(src Source) string {
	h := sha256.New()
	h.Write([]byte(src.Kind))
	h.Write([]byte{0})
	h.Write([]byte(src.PayloadHash))
	h.Write([]byte{0})
	for _, tag := range src.Tags {
		h.Write([]byte(tag))
		h.Write([]byte{0})
	}
	for _, p := range src.Pages {
		h.Write([]byte(p.Hash))
		h.Write([]byte{0})
		h.Write([]byte(p.TagsText()))
		h.Write([]byte{0})
		h.Write([]byte(strconv.Itoa(p.Number)))
		h.Write([]byte(":"))
		h.Write([]byte(strconv.Itoa(p.SourcePage)))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TagsText returns the page tags joined for hashing/display.
func (p PageSource) TagsText() string { return strings.Join(p.Tags, "\x1f") }

// Fold lowercases and strips accents/diacritics.
func Fold(s string) string {
	folded, _ := foldWithMap(s)
	return folded
}

func foldRune(r rune) string {
	if r < utf8.RuneSelf {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		return string(r)
	}
	decomposed := norm.NFD.String(string(r))
	var b strings.Builder
	for _, c := range decomposed {
		if unicode.Is(unicode.Mn, c) {
			continue
		}
		b.WriteRune(unicode.ToLower(c))
	}
	return b.String()
}

// foldWithMap returns the folded string and, for each folded byte, the byte
// offset in the original string that produced it (plus a final sentinel).
func foldWithMap(s string) (string, []int32) {
	var b strings.Builder
	b.Grow(len(s))
	offsets := make([]int32, 0, len(s)+1)
	for i, r := range s {
		if r < utf8.RuneSelf {
			if r >= 'A' && r <= 'Z' {
				r += 'a' - 'A'
			}
			b.WriteByte(byte(r))
			offsets = append(offsets, int32(i))
			continue
		}
		f := foldRune(r)
		start := b.Len()
		b.WriteString(f)
		for j := start; j < b.Len(); j++ {
			offsets = append(offsets, int32(i))
		}
	}
	offsets = append(offsets, int32(len(s)))
	return b.String(), offsets
}

// Span is an original-string byte range for a match.
type Span struct {
	Start int
	End   int
}

// FindSpans locates all case/accent insensitive occurrences of query in text.
func FindSpans(text, query string) []Span {
	fq := Fold(query)
	if fq == "" || text == "" {
		return nil
	}
	folded, offsets := foldWithMap(text)
	var spans []Span
	from := 0
	for from <= len(folded) {
		idx := strings.Index(folded[from:], fq)
		if idx < 0 {
			break
		}
		start := from + idx
		end := start + len(fq)
		origStart := int(offsets[start])
		origEnd := len(text)
		if end < len(offsets) {
			origEnd = int(offsets[end])
		}
		if origEnd < origStart {
			origEnd = origStart
		}
		spans = append(spans, Span{Start: origStart, End: origEnd})
		from = end
		if from <= start {
			from = start + 1
		}
	}
	return spans
}

func collapseSpace(s string) string {
	var b strings.Builder
	lastSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return b.String()
}

func snippet(text string, start, end int) (before, match, after, full string) {
	const radius = 70
	s := start - radius
	if s < 0 {
		s = 0
	}
	for s > 0 && !utf8.RuneStart(text[s]) {
		s--
	}
	e := end + radius
	if e > len(text) {
		e = len(text)
	}
	for e < len(text) && !utf8.RuneStart(text[e]) {
		e++
	}
	before = strings.TrimLeft(collapseSpace(text[s:start]), " ")
	if s > 0 {
		before = "…" + before
	}
	match = strings.TrimSpace(collapseSpace(text[start:end]))
	after = strings.TrimRight(collapseSpace(text[end:e]), " ")
	if e < len(text) {
		after += "…"
	}
	full = before + match + after
	return
}

func (idx *Index) addPage(number int, text string, tags []string, limit int) {
	if len(tags) > 0 {
		text = strings.Join(tags, "\n") + "\n" + text
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	used := 0
	for _, p := range idx.Pages {
		used += len(p.Text)
	}
	remaining := limit - used
	if remaining <= 0 {
		idx.Truncated = true
		return
	}
	if len(text) > remaining {
		cut := remaining
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut]
		idx.Truncated = true
	}
	folded, offsets := foldWithMap(text)
	idx.Pages = append(idx.Pages, Page{
		Number:  number,
		Text:    text,
		Fold:    folded,
		Offsets: offsets,
	})
	idx.bytes += len(text)*2 + len(offsets)*4
}

// Search returns matches in this index, capped at limit.
func (idx *Index) Search(query string, limit int) []Hit {
	fq := Fold(query)
	if idx == nil || fq == "" {
		return nil
	}
	if limit <= 0 {
		limit = DefaultMaxHits
	}
	hits := make([]Hit, 0, 8)
	for _, p := range idx.Pages {
		from := 0
		for from <= len(p.Fold) && len(hits) < limit {
			rel := strings.Index(p.Fold[from:], fq)
			if rel < 0 {
				break
			}
			start := from + rel
			end := start + len(fq)
			origStart := len(p.Text)
			if start < len(p.Offsets) {
				origStart = int(p.Offsets[start])
			}
			origEnd := len(p.Text)
			if end < len(p.Offsets) {
				origEnd = int(p.Offsets[end])
			}
			if origEnd > len(p.Text) {
				origEnd = len(p.Text)
			}
			if origStart < 0 || origStart > len(p.Text) {
				origStart = 0
			}
			if origEnd < origStart {
				origEnd = origStart
			}
			before, match, after, full := snippet(p.Text, origStart, origEnd)
			hits = append(hits, Hit{
				Page:    p.Number,
				Before:  before,
				Match:   match,
				After:   after,
				Snippet: full,
			})
			from = end
			if from <= start {
				from = start + 1
			}
		}
		if len(hits) >= limit {
			break
		}
	}
	return hits
}

// Build creates the text index for src within the configured time limit.
func Build(parent context.Context, src Source) (*Index, error) {
	limits := src.Limits
	if limits.TimeLimit <= 0 {
		limits.TimeLimit = DefaultTimeLimit
	}
	ctx, cancel := context.WithTimeout(parent, limits.TimeLimit)
	defer cancel()
	idx := &Index{Tags: append([]string(nil), src.Tags...)}
	if src.Load == nil {
		return idx, nil
	}
	var err error
	switch src.Kind {
	case "notebook":
		err = buildNotebook(ctx, idx, src, limits)
	case "pdf":
		err = buildPDF(ctx, idx, src, limits)
	case "epub":
		err = buildEPUB(ctx, idx, src, limits)
	}
	if ctx.Err() != nil {
		idx.Truncated = true
	}
	return idx, err
}

// Bytes reports the memory weight of the index.
func (idx *Index) Bytes() int {
	if idx == nil {
		return 0
	}
	return idx.bytes
}

// SearchText is a helper for a one-off text search without an index.
func SearchText(text, query string) []Hit {
	idx := &Index{}
	idx.addPage(1, text, nil, DefaultMaxTextBytes)
	return idx.Search(query, DefaultMaxHits)
}
