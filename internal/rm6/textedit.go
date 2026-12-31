package rm6

import (
	"fmt"
	"strings"
)

// EditRun is one inline-formatted span of a paragraph edited through the web UI.
type EditRun struct {
	Text   string `json:"text"`
	Bold   bool   `json:"bold,omitempty"`
	Italic bool   `json:"italic,omitempty"`
}

// EditParagraph is one paragraph of typed text sent by the web UI.
type EditParagraph struct {
	Style ParagraphStyle `json:"style"`
	Runs  []EditRun      `json:"runs"`
}

// webAuthorUUID identifies the web UI as a CRDT author. Keeping it stable means
// repeated edits reuse the same author part instead of adding a new author on
// every save, while still being distinct from the tablet's author.
var webAuthorUUID = [16]byte{'r', 'm', 'f', 'c', 'l', 'o', 'u', 'd', '-', 'w', 'e', 'b', '-', 'u', 'i', '1'}

// EditParagraphs converts the expanded text view into editable paragraphs.
// Empty pages still expose one empty paragraph so the UI always has a caret.
func (t *TextData) EditParagraphs() []EditParagraph {
	if t == nil {
		return []EditParagraph{{Style: ParagraphPlain}}
	}
	td := t.BuildTextDocument()
	if len(td.Paragraphs) == 0 {
		return []EditParagraph{{Style: t.Style(CrdtId{}), Runs: []EditRun{}}}
	}
	out := make([]EditParagraph, 0, len(td.Paragraphs))
	for _, p := range td.Paragraphs {
		ep := EditParagraph{Style: p.Style, Runs: []EditRun{}}
		for _, r := range p.Runs {
			if r.Text == "" {
				continue
			}
			ep.Runs = append(ep.Runs, EditRun{Text: r.Text, Bold: r.Bold, Italic: r.Italic})
		}
		out = append(out, ep)
	}
	return out
}

func normalizeEditParagraphs(in []EditParagraph) ([]EditParagraph, error) {
	if len(in) == 0 {
		in = []EditParagraph{{Style: ParagraphPlain}}
	}
	out := make([]EditParagraph, 0, len(in))
	for _, p := range in {
		if p.Style > ParagraphCheckboxChecked {
			return nil, fmt.Errorf("rm6: unknown paragraph style %d", p.Style)
		}
		np := EditParagraph{Style: p.Style, Runs: []EditRun{}}
		for _, r := range p.Runs {
			if strings.ContainsAny(r.Text, "\r\n") {
				return nil, fmt.Errorf("rm6: newline inside paragraph")
			}
			if r.Text == "" {
				continue
			}
			if n := len(np.Runs); n > 0 && np.Runs[n-1].Bold == r.Bold && np.Runs[n-1].Italic == r.Italic {
				np.Runs[n-1].Text += r.Text
				continue
			}
			np.Runs = append(np.Runs, r)
		}
		out = append(out, np)
	}
	return out, nil
}

func paragraphsEqual(a, b []EditParagraph) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Style != b[i].Style || len(a[i].Runs) != len(b[i].Runs) {
			return false
		}
		for j := range a[i].Runs {
			if a[i].Runs[j] != b[i].Runs[j] {
				return false
			}
		}
	}
	return true
}

type editAtomKind uint8

const (
	editAtomChar editAtomKind = iota
	editAtomTomb
	editAtomFormat
)

type editAtom struct {
	id     CrdtId
	kind   editAtomKind
	orig   editAtomKind
	r      rune
	code   int
	src    *TextItem
	srcOff int
	srcLen int
	isNew  bool
}

func expandEditAtoms(items []TextItem) []*editAtom {
	var expanded []*editAtom
	for i := range items {
		it := &items[i]
		id := it.ItemID
		if it.DeletedLength > 0 {
			for k := uint32(0); k < it.DeletedLength; k++ {
				expanded = append(expanded, &editAtom{
					id: id, kind: editAtomTomb, orig: editAtomTomb,
					src: it, srcOff: int(k), srcLen: int(it.DeletedLength),
				})
				id.Part2++
			}
			continue
		}
		if it.Format != nil {
			expanded = append(expanded, &editAtom{
				id: it.ItemID, kind: editAtomFormat, orig: editAtomFormat,
				code: *it.Format, src: it, srcOff: 0, srcLen: 1,
			})
			continue
		}
		runes := []rune(it.Value)
		for k, r := range runes {
			expanded = append(expanded, &editAtom{
				id: id, kind: editAtomChar, orig: editAtomChar, r: r,
				src: it, srcOff: k, srcLen: len(runes),
			})
			id.Part2++
		}
	}
	if len(expanded) == 0 {
		return nil
	}
	byID := make(map[CrdtId]*editAtom, len(expanded))
	order := make([]CrdtId, 0, len(expanded))
	for _, a := range expanded {
		if _, ok := byID[a.id]; !ok {
			order = append(order, a.id)
		}
		byID[a.id] = a
	}
	entries := make([]CRDTEntry, 0, len(order))
	for _, id := range order {
		a := byID[id]
		// Reconstruct the per-character links the same way expandTextItem does.
		var left, right CrdtId
		if a.srcOff == 0 {
			left = a.src.LeftID
		} else {
			left = CrdtId{Part1: a.id.Part1, Part2: a.id.Part2 - 1}
		}
		if a.srcOff == a.srcLen-1 {
			right = a.src.RightID
		} else {
			right = CrdtId{Part1: a.id.Part1, Part2: a.id.Part2 + 1}
		}
		entries = append(entries, CRDTEntry{ID: a.id, LeftID: left, RightID: right})
	}
	indices, err := TopoSort(entries)
	if err != nil {
		indices = make([]int, len(order))
		for i := range indices {
			indices[i] = i
		}
	}
	out := make([]*editAtom, 0, len(indices))
	for _, idx := range indices {
		out = append(out, byID[order[idx]])
	}
	return out
}

// lcsMatches computes a longest common subsequence alignment using Myers' O(ND)
// algorithm. It returns old->new and new->old index maps (-1 when unmatched).
// Common prefix/suffix runs are trimmed first, so single edits on a long page
// stay cheap and a complete page rewrite cannot allocate a huge trace.
func lcsMatches(a, b []rune) ([]int, []int) {
	n, m := len(a), len(b)
	oldToNew := make([]int, n)
	newToOld := make([]int, m)
	for i := range oldToNew {
		oldToNew[i] = -1
	}
	for i := range newToOld {
		newToOld[i] = -1
	}
	prefix := 0
	for prefix < n && prefix < m && a[prefix] == b[prefix] {
		oldToNew[prefix] = prefix
		newToOld[prefix] = prefix
		prefix++
	}
	suffix := 0
	for suffix < n-prefix && suffix < m-prefix && a[n-1-suffix] == b[m-1-suffix] {
		oldToNew[n-1-suffix] = m - 1 - suffix
		newToOld[m-1-suffix] = n - 1 - suffix
		suffix++
	}
	am := a[prefix : n-suffix]
	bm := b[prefix : m-suffix]
	if len(am) == 0 || len(bm) == 0 {
		return oldToNew, newToOld
	}
	// Extremely large replacements fall back to delete-all/insert-all; the
	// CRDT stays valid (tombstones + new ids) without huge memory use.
	if int64(len(am))*int64(len(bm)) > 8_000_000 {
		return oldToNew, newToOld
	}
	om, nm := myersMatches(am, bm)
	for i, j := range om {
		if j >= 0 {
			oldToNew[prefix+i] = prefix + j
		}
	}
	for j, i := range nm {
		if i >= 0 {
			newToOld[prefix+j] = prefix + i
		}
	}
	return oldToNew, newToOld
}

func myersMatches(a, b []rune) ([]int, []int) {
	n, m := len(a), len(b)
	oldToNew := make([]int, n)
	newToOld := make([]int, m)
	for i := range oldToNew {
		oldToNew[i] = -1
	}
	for i := range newToOld {
		newToOld[i] = -1
	}
	if n == 0 || m == 0 {
		return oldToNew, newToOld
	}
	max := n + m
	offset := max
	v := make([]int, 2*max+1)
	trace := make([][]int, 0, max+1)
	found := false
	for d := 0; d <= max && !found; d++ {
		snap := make([]int, len(v))
		copy(snap, v)
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			idx := k + offset
			var x int
			if k == -d || (k != d && v[idx-1] < v[idx+1]) {
				x = v[idx+1]
			} else {
				x = v[idx-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[idx] = x
			if x >= n && y >= m {
				found = true
				break
			}
		}
	}
	x, y := n, m
	for d := len(trace) - 1; d > 0; d-- {
		prev := trace[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && prev[k-1+offset] < prev[k+1+offset]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := prev[prevK+offset]
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
			oldToNew[x] = y
			newToOld[y] = x
		}
		x, y = prevX, prevY
	}
	for x > 0 && y > 0 {
		x--
		y--
		oldToNew[x] = y
		newToOld[y] = x
	}
	return oldToNew, newToOld
}

func ensureTextAuthor(doc *Document, items []TextItem, styles []TextStyle) (uint16, *AuthorIdsBlock, error) {
	var block *AuthorIdsBlock
	maxAuthor := 0
	for _, b := range doc.Blocks {
		if ab, ok := b.(*AuthorIdsBlock); ok {
			if block == nil {
				block = ab
			}
			for _, a := range ab.Authors {
				if int(a.ID) > maxAuthor {
					maxAuthor = int(a.ID)
				}
				if a.UUID == webAuthorUUID {
					return a.ID, block, nil
				}
			}
		}
	}
	for _, it := range items {
		if int(it.ItemID.Part1) > maxAuthor {
			maxAuthor = int(it.ItemID.Part1)
		}
	}
	for _, st := range styles {
		if int(st.Timestamp.Part1) > maxAuthor {
			maxAuthor = int(st.Timestamp.Part1)
		}
	}
	next := maxAuthor + 1
	if next > 255 {
		return 0, nil, fmt.Errorf("rm6: too many text authors")
	}
	if block == nil {
		block = &AuthorIdsBlock{Header: BlockHeader{BlockType: 0x09, MinVersion: 1, CurrentVersion: 1}}
		doc.Blocks = append([]Block{block}, doc.Blocks...)
	}
	block.Authors = append(block.Authors, AuthorID{ID: uint16(next), UUID: webAuthorUUID})
	return uint16(next), block, nil
}

func nextSequence(items []TextItem, styles []TextStyle) uint64 {
	var max uint64
	note := func(id CrdtId, span uint64) {
		end := id.Part2 + span
		if end > max {
			max = end
		}
	}
	for _, it := range items {
		span := uint64(1)
		if it.DeletedLength > 0 {
			span = uint64(it.DeletedLength)
		} else if it.Format == nil {
			if n := uint64(len([]rune(it.Value))); n > 0 {
				span = n
			}
		}
		note(it.ItemID, span)
		if it.RightID.Part2 > max {
			max = it.RightID.Part2
		}
		if it.LeftID.Part2 > max {
			max = it.LeftID.Part2
		}
	}
	for _, st := range styles {
		if st.Timestamp.Part2 > max {
			max = st.Timestamp.Part2
		}
	}
	return max + 1
}

// ApplyTextEdit rewrites the RootTextBlock CRDT from edited paragraphs while
// preserving the ids of unchanged characters, keeping deleted characters as
// tombstones, and assigning new characters/format markers to a web author.
// It returns true when the document changed.
func (doc *Document) ApplyTextEdit(in []EditParagraph) (bool, error) {
	paras, err := normalizeEditParagraphs(in)
	if err != nil {
		return false, err
	}
	var rt *RootTextBlock
	for _, b := range doc.Blocks {
		if x, ok := b.(*RootTextBlock); ok {
			rt = x
			break
		}
	}
	if rt == nil {
		rt = &RootTextBlock{
			Header:  BlockHeader{BlockType: 0x07, MinVersion: 1, CurrentVersion: 1},
			BlockID: CrdtId{},
			Value: TextData{
				PosX:  -468,
				PosY:  234,
				Width: 936,
			},
		}
	}
	oldParas := rt.Value.EditParagraphs()
	if paragraphsEqual(oldParas, paras) {
		return false, nil
	}

	// Build the desired character stream and per-character inline flags.
	var newRunes []rune
	var newBold, newItalic []bool
	var paraSepIndex []int // newline index ending paragraph i (for style of i+1)
	for pi, p := range paras {
		if pi > 0 {
			paraSepIndex = append(paraSepIndex, len(newRunes))
			newRunes = append(newRunes, '\n')
			newBold = append(newBold, false)
			newItalic = append(newItalic, false)
		}
		for _, r := range p.Runs {
			for _, ch := range []rune(r.Text) {
				newRunes = append(newRunes, ch)
				newBold = append(newBold, r.Bold)
				newItalic = append(newItalic, r.Italic)
			}
		}
	}

	atoms := expandEditAtoms(rt.Value.Items)
	var oldRunes []rune
	var oldLive []*editAtom
	for _, a := range atoms {
		if a.orig == editAtomChar && a.kind == editAtomChar {
			oldRunes = append(oldRunes, a.r)
			oldLive = append(oldLive, a)
		}
	}
	oldToNew, _ := lcsMatches(oldRunes, newRunes)

	atomNewIdx := make(map[*editAtom]int, len(oldLive))
	charByNew := make([]*editAtom, len(newRunes))
	for li, a := range oldLive {
		if ni := oldToNew[li]; ni >= 0 {
			a.kind = editAtomChar
			a.r = newRunes[ni]
			atomNewIdx[a] = ni
			charByNew[ni] = a
		} else {
			a.kind = editAtomTomb
			a.r = 0
		}
	}
	for _, a := range atoms {
		if a.orig == editAtomFormat && a.kind == editAtomFormat {
			a.kind = editAtomTomb
			a.code = 0
		}
	}
	for ni := range newRunes {
		if charByNew[ni] == nil {
			a := &editAtom{id: CrdtId{}, kind: editAtomChar, orig: editAtomChar, r: newRunes[ni], isNew: true}
			charByNew[ni] = a
		}
	}

	// Interleave inserted characters and formatting markers with the old atoms.
	finalAtoms := make([]*editAtom, 0, len(atoms)+len(newRunes))
	curBold, curItalic := false, false
	emitFormat := func(bold, italic bool) {
		if bold != curBold {
			code := 2
			if bold {
				code = 1
			}
			finalAtoms = append(finalAtoms, &editAtom{kind: editAtomFormat, orig: editAtomFormat, code: code, isNew: true})
			curBold = bold
		}
		if italic != curItalic {
			code := 4
			if italic {
				code = 3
			}
			finalAtoms = append(finalAtoms, &editAtom{kind: editAtomFormat, orig: editAtomFormat, code: code, isNew: true})
			curItalic = italic
		}
	}
	emittedNew := 0
	for _, a := range atoms {
		if a.orig == editAtomChar && a.kind == editAtomChar {
			ni := atomNewIdx[a]
			for emittedNew < ni {
				emitFormat(newBold[emittedNew], newItalic[emittedNew])
				finalAtoms = append(finalAtoms, charByNew[emittedNew])
				emittedNew++
			}
			emitFormat(newBold[ni], newItalic[ni])
			finalAtoms = append(finalAtoms, a)
			emittedNew = ni + 1
			continue
		}
		finalAtoms = append(finalAtoms, a)
	}
	for emittedNew < len(newRunes) {
		emitFormat(newBold[emittedNew], newItalic[emittedNew])
		finalAtoms = append(finalAtoms, charByNew[emittedNew])
		emittedNew++
	}

	authorID, _, err := ensureTextAuthor(doc, rt.Value.Items, rt.Value.Styles)
	if err != nil {
		return false, err
	}
	nextSeq := nextSequence(rt.Value.Items, rt.Value.Styles)
	for _, a := range finalAtoms {
		if a.isNew {
			a.id = CrdtId{Part1: uint8(authorID), Part2: nextSeq}
			nextSeq++
		}
	}

	// Emit TextItems, keeping unchanged original items byte-for-byte compatible.
	newItems := make([]TextItem, 0, len(finalAtoms))
	prevID := func(i int) CrdtId {
		if i <= 0 {
			return CrdtId{}
		}
		return finalAtoms[i-1].id
	}
	nextID := func(i int) CrdtId {
		if i+1 >= len(finalAtoms) {
			return CrdtId{}
		}
		return finalAtoms[i+1].id
	}
	for i := 0; i < len(finalAtoms); {
		a := finalAtoms[i]
		if a.isNew {
			if a.kind == editAtomFormat {
				it := TextItem{ItemID: a.id, LeftID: prevID(i), RightID: nextID(i)}
				it.SetFormat(a.code)
				newItems = append(newItems, it)
				i++
				continue
			}
			// Group consecutive new characters into one string item.
			var sb strings.Builder
			sb.WriteRune(a.r)
			j := i + 1
			lastID := a.id
			for j < len(finalAtoms) {
				b := finalAtoms[j]
				if !b.isNew || b.kind != editAtomChar || b.id.Part1 != lastID.Part1 || b.id.Part2 != lastID.Part2+1 {
					break
				}
				sb.WriteRune(b.r)
				lastID = b.id
				j++
			}
			it := TextItem{ItemID: a.id, LeftID: prevID(i), RightID: nextID(j - 1)}
			it.SetValue(sb.String())
			newItems = append(newItems, it)
			i = j
			continue
		}
		// Old atoms: group a contiguous segment of the same original item.
		kind := a.kind
		j := i + 1
		for j < len(finalAtoms) {
			b := finalAtoms[j]
			if b.isNew || b.src != a.src || b.kind != kind || b.srcOff != finalAtoms[j-1].srcOff+1 {
				break
			}
			j++
		}
		last := finalAtoms[j-1]
		firstOff := a.srcOff
		endOff := last.srcOff + 1
		full := firstOff == 0 && endOff == a.srcLen
		unchanged := full && ((a.orig == editAtomChar && kind == editAtomChar) ||
			(a.orig == editAtomTomb && kind == editAtomTomb))
		if unchanged {
			newItems = append(newItems, *a.src)
		} else {
			it := TextItem{ItemID: a.id, LeftID: prevID(i), RightID: nextID(j - 1)}
			if kind == editAtomChar {
				var sb strings.Builder
				for k := i; k < j; k++ {
					sb.WriteRune(finalAtoms[k].r)
				}
				it.SetValue(sb.String())
			} else {
				it.DeletedLength = uint32(j - i)
			}
			newItems = append(newItems, it)
		}
		i = j
	}

	// Update paragraph styles, preserving existing LWW entries/timestamps when
	// the paragraph keeps its style and writing a newer timestamp otherwise.
	styles := append([]TextStyle(nil), rt.Value.Styles...)
	styleIndex := make(map[CrdtId]int, len(styles))
	for i, s := range styles {
		styleIndex[s.CharID] = i
	}
	for pi, p := range paras {
		key := CrdtId{}
		if pi > 0 {
			sepIdx := paraSepIndex[pi-1]
			key = charByNew[sepIdx].id
		}
		if idx, ok := styleIndex[key]; ok {
			if styles[idx].Style == p.Style {
				continue
			}
			marker := styles[idx].Marker
			if marker == 0 {
				marker = 17
			}
			styles[idx] = TextStyle{
				CharID: key, Timestamp: CrdtId{Part1: uint8(authorID), Part2: nextSeq},
				Style: p.Style, Marker: marker,
			}
			nextSeq++
			continue
		}
		styleIndex[key] = len(styles)
		styles = append(styles, TextStyle{
			CharID: key, Timestamp: CrdtId{Part1: uint8(authorID), Part2: nextSeq},
			Style: p.Style, Marker: 17,
		})
		nextSeq++
	}
	rt.Value.Items = newItems
	rt.Value.Styles = styles

	// Keep page text statistics in sync.
	chars := len(newRunes) + 1
	if len(newRunes) == 0 {
		chars = 1
	}
	lines := len(paras)
	for _, b := range doc.Blocks {
		if pi, ok := b.(*PageInfoBlock); ok {
			pi.TextCharsCount = uint32(chars)
			pi.TextLinesCount = uint32(lines)
		}
	}
	if !containsBlock(doc, rt) {
		doc.Blocks = append(doc.Blocks, rt)
	}
	return true, nil
}

func containsBlock(doc *Document, target Block) bool {
	for _, b := range doc.Blocks {
		if b == target {
			return true
		}
	}
	return false
}
