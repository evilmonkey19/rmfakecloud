package rm6

// TextRun is a span of text with the same inline formatting.
type TextRun struct {
	Text   string
	Bold   bool
	Italic bool
	IDs    []CrdtId
}

// Paragraph is one line of typed text.
type Paragraph struct {
	StartID CrdtId
	Style   ParagraphStyle
	Runs    []TextRun
	Text    string
}

// TextDocument is the expanded, ordered view of a RootTextBlock.
type TextDocument struct {
	Paragraphs []Paragraph
}

type expandedTextItem struct {
	ID            CrdtId
	LeftID        CrdtId
	RightID       CrdtId
	DeletedLength uint32
	Text          string
	Format        *int
}

func expandTextItem(it TextItem) []expandedTextItem {
	if it.DeletedLength > 0 {
		chars := make([]string, it.DeletedLength)
		out := make([]expandedTextItem, 0, len(chars))
		id := it.ItemID
		left := it.LeftID
		for i, c := range chars {
			var right CrdtId
			if i == len(chars)-1 {
				right = it.RightID
			} else {
				right = CrdtId{Part1: id.Part1, Part2: id.Part2 + 1}
			}
			out = append(out, expandedTextItem{ID: id, LeftID: left, RightID: right, DeletedLength: 1, Text: c})
			left = id
			id = right
		}
		return out
	}
	if it.Format != nil {
		f := *it.Format
		return []expandedTextItem{{
			ID: it.ItemID, LeftID: it.LeftID, RightID: it.RightID, Format: &f,
		}}
	}
	runes := []rune(it.Value)
	if len(runes) == 0 {
		return nil
	}
	out := make([]expandedTextItem, 0, len(runes))
	id := it.ItemID
	left := it.LeftID
	for i, r := range runes {
		var right CrdtId
		if i == len(runes)-1 {
			right = it.RightID
		} else {
			right = CrdtId{Part1: id.Part1, Part2: id.Part2 + 1}
		}
		out = append(out, expandedTextItem{ID: id, LeftID: left, RightID: right, Text: string(r)})
		left = id
		id = right
	}
	return out
}

// BuildTextDocument expands the CRDT text sequence and returns paragraphs with
// inline bold/italic spans.
func (t *TextData) BuildTextDocument() *TextDocument {
	if t == nil {
		return &TextDocument{}
	}
	var expanded []expandedTextItem
	for _, it := range t.Items {
		expanded = append(expanded, expandTextItem(it)...)
	}
	// Match CrdtSequence dict semantics: last item with same id wins.
	byID := make(map[CrdtId]expandedTextItem, len(expanded))
	order := make([]CrdtId, 0, len(expanded))
	for _, it := range expanded {
		if _, ok := byID[it.ID]; !ok {
			order = append(order, it.ID)
		}
		byID[it.ID] = it
	}
	entries := make([]CRDTEntry, 0, len(order))
	for _, id := range order {
		it := byID[id]
		entries = append(entries, CRDTEntry{ID: it.ID, LeftID: it.LeftID, RightID: it.RightID})
	}
	indices, err := TopoSort(entries)
	if err != nil {
		indices = make([]int, len(order))
		for i := range indices {
			indices[i] = i
		}
	}
	keys := make([]CrdtId, 0, len(indices))
	for _, idx := range indices {
		keys = append(keys, order[idx])
	}
	styles := make(map[CrdtId]ParagraphStyle, len(t.Styles))
	for _, s := range t.Styles {
		styles[s.CharID] = s.Style
	}
	end := CrdtId{}
	if _, ok := styles[end]; !ok {
		styles[end] = ParagraphPlain
	}
	bold, italic := false, false
	doc := &TextDocument{}
	for len(keys) > 0 {
		startID := end
		if len(keys) > 0 {
			first := byID[keys[0]]
			if first.Format == nil && first.Text == "\n" {
				startID = keys[0]
				keys = keys[1:]
			}
		}
		var runs []TextRun
		for len(keys) > 0 {
			it := byID[keys[0]]
			if it.Format != nil {
				switch *it.Format {
				case 1:
					bold = true
				case 2:
					bold = false
				case 3:
					italic = true
				case 4:
					italic = false
				}
				keys = keys[1:]
				continue
			}
			if it.Text == "\n" {
				break
			}
			if len(runs) == 0 || runs[len(runs)-1].Bold != bold || runs[len(runs)-1].Italic != italic {
				runs = append(runs, TextRun{Bold: bold, Italic: italic})
			}
			r := &runs[len(runs)-1]
			r.Text += it.Text
			r.IDs = append(r.IDs, it.ID)
			keys = keys[1:]
		}
		p := Paragraph{StartID: startID, Style: styles[startID], Runs: runs}
		for _, r := range runs {
			p.Text += r.Text
		}
		doc.Paragraphs = append(doc.Paragraphs, p)
	}
	return doc
}
