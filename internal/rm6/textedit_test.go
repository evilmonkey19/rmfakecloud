package rm6

import (
	"strings"
	"testing"
)

func buildTypedDoc(t *testing.T) *Document {
	t.Helper()
	var authorUUID [16]byte
	authorUUID[15] = 1
	doc := &Document{Blocks: []Block{
		&AuthorIdsBlock{
			Header:  BlockHeader{BlockType: 0x09, MinVersion: 1, CurrentVersion: 1},
			Authors: []AuthorID{{ID: 1, UUID: authorUUID}},
		},
		&PageInfoBlock{Header: BlockHeader{BlockType: 0x0a, CurrentVersion: 1}},
		&LineItemBlock{
			Header: BlockHeader{BlockType: 0x05, MinVersion: 1, CurrentVersion: 2},
			Item: SceneItemBase{
				ParentID: CrdtId{0, 11}, ItemID: CrdtId{1, 900}, HasValue: true, ItemType: 3,
			},
			Line: &Line{
				Tool: ToolFineliner2, Color: ColorBlack, ThicknessScale: 2,
				Points:    []Point{{X: 100, Y: 200, Width: 8}, {X: 300, Y: 250, Width: 8}},
				Timestamp: CrdtId{1, 5},
			},
		},
		&RootTextBlock{
			Header:  BlockHeader{BlockType: 0x07, MinVersion: 1, CurrentVersion: 1},
			BlockID: CrdtId{},
			Value: TextData{
				PosX: -468, PosY: 234, Width: 936,
				Items: []TextItem{
					func() TextItem {
						it := TextItem{ItemID: CrdtId{1, 16}, LeftID: CrdtId{}, RightID: CrdtId{}}
						it.SetValue("Title\n")
						return it
					}(),
					func() TextItem {
						it := TextItem{ItemID: CrdtId{1, 22}, LeftID: CrdtId{1, 21}, RightID: CrdtId{}}
						it.SetValue("Body text")
						return it
					}(),
				},
				Styles: []TextStyle{
					{CharID: CrdtId{}, Timestamp: CrdtId{1, 15}, Style: ParagraphHeading, Marker: 17},
					{CharID: CrdtId{1, 21}, Timestamp: CrdtId{1, 15}, Style: ParagraphPlain, Marker: 17},
				},
			},
		},
	}}
	return doc
}

func paragraphChars(t *testing.T, td *TextData) []CrdtId {
	t.Helper()
	// Return char ids from the expanded sequence excluding tombstones and formats.
	var atoms []*editAtom
	atoms = expandEditAtoms(td.Items)
	var ids []CrdtId
	for _, a := range atoms {
		if a.kind == editAtomChar {
			ids = append(ids, a.id)
		}
	}
	return ids
}

func TestApplyTextEditKeepsIDsAndTombstones(t *testing.T) {
	doc := buildTypedDoc(t)
	before := doc.Blocks
	changed, err := doc.ApplyTextEdit([]EditParagraph{
		{Style: ParagraphHeading, Runs: []EditRun{{Text: "Title"}}},
		{Style: ParagraphPlain, Runs: []EditRun{{Text: "Body text changed"}}},
	})
	if err != nil || !changed {
		t.Fatalf("apply changed=%v err=%v", changed, err)
	}
	// Re-parse after writing to ensure the file stays valid.
	data, err := doc.Write()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	rt := parsed.Scene().RootText
	if rt == nil {
		t.Fatal("no root text")
	}
	td := rt.Value.BuildTextDocument()
	if len(td.Paragraphs) != 2 || td.Paragraphs[0].Text != "Title" || td.Paragraphs[1].Text != "Body text changed" {
		t.Fatalf("paragraphs = %+v", td.Paragraphs)
	}
	// Existing character ids must be kept (Title chars 1:16..1:20, Body text 1:22..1:26).
	ids := paragraphChars(t, &rt.Value)
	if len(ids) == 0 || ids[0] != (CrdtId{1, 16}) {
		t.Fatalf("first id = %v, want 1:16", ids[0])
	}
	foundBody := false
	for _, id := range ids {
		if id == (CrdtId{1, 22}) {
			foundBody = true
		}
	}
	if !foundBody {
		t.Fatalf("unchanged body id 1:22 lost: %v", ids)
	}
	// New chars must use a new author part registered in AuthorIdsBlock.
	var newAuthor uint8
	var authors []AuthorID
	for _, b := range parsed.Blocks {
		if ab, ok := b.(*AuthorIdsBlock); ok {
			authors = ab.Authors
		}
	}
	if len(authors) < 2 {
		t.Fatalf("authors = %+v", authors)
	}
	for _, a := range authors {
		if a.UUID == webAuthorUUID {
			newAuthor = uint8(a.ID)
		}
	}
	if newAuthor == 0 || newAuthor == 1 {
		t.Fatalf("new author = %d", newAuthor)
	}
	hasNew := false
	for _, id := range ids {
		if id.Part1 == newAuthor {
			hasNew = true
			if id.Part1 == 1 {
				t.Fatal("new id reused old author")
			}
		}
	}
	if !hasNew {
		t.Fatal("inserted chars did not get new author ids")
	}
	// Ink block must be untouched.
	if len(parsed.Blocks) != len(before) {
		t.Fatalf("block count changed: %d -> %d", len(before), len(parsed.Blocks))
	}
	lines := 0
	for _, b := range parsed.Blocks {
		if lb, ok := b.(*LineItemBlock); ok {
			lines++
			if len(lb.Line.Points) != 2 || lb.Line.Points[0].X != 100 {
				t.Fatalf("ink mutated: %+v", lb.Line)
			}
		}
	}
	if lines != 1 {
		t.Fatalf("lines = %d", lines)
	}
}

func TestApplyTextEditDeletionTombstoneAndFormatting(t *testing.T) {
	doc := buildTypedDoc(t)
	changed, err := doc.ApplyTextEdit([]EditParagraph{
		{Style: ParagraphHeading, Runs: []EditRun{{Text: "Title"}}},
		{Style: ParagraphBullet, Runs: []EditRun{{Text: "Body"}}},
	})
	if err != nil || !changed {
		t.Fatalf("apply changed=%v err=%v", changed, err)
	}
	rt := doc.Blocks[3].(*RootTextBlock)
	// Deleting " text" from item 1:22 must leave a tombstone starting at 1:26.
	tombs := 0
	for _, it := range rt.Value.Items {
		if it.ItemID == (CrdtId{1, 26}) && it.DeletedLength == 5 {
			tombs++
		}
	}
	if tombs != 1 {
		t.Fatalf("missing tombstone at 1:26 len 5: %+v", rt.Value.Items)
	}
	td := rt.Value.BuildTextDocument()
	if td.Paragraphs[1].Style != ParagraphBullet || td.Paragraphs[1].Text != "Body" {
		t.Fatalf("paragraph = %+v", td.Paragraphs[1])
	}

	// Formatting only: same text with bold and italic runs must stay valid.
	changed, err = doc.ApplyTextEdit([]EditParagraph{
		{Style: ParagraphHeading, Runs: []EditRun{{Text: "Title"}}},
		{Style: ParagraphBullet, Runs: []EditRun{{Text: "Bo", Bold: true}, {Text: "dy", Italic: true}}},
	})
	if err != nil || !changed {
		t.Fatalf("format changed=%v err=%v", changed, err)
	}
	td = rt.Value.BuildTextDocument()
	if td.Paragraphs[1].Text != "Body" || td.Paragraphs[1].Style != ParagraphBullet {
		t.Fatalf("formatted paragraph = %+v", td.Paragraphs[1])
	}
	runs := td.Paragraphs[1].Runs
	if len(runs) != 2 || !runs[0].Bold || runs[0].Italic || !runs[1].Italic || runs[1].Bold {
		t.Fatalf("runs = %+v", runs)
	}
	// Applying the same paragraphs again must be a no-op.
	changed, err = doc.ApplyTextEdit([]EditParagraph{
		{Style: ParagraphHeading, Runs: []EditRun{{Text: "Title"}}},
		{Style: ParagraphBullet, Runs: []EditRun{{Text: "Bo", Bold: true}, {Text: "dy", Italic: true}}},
	})
	if err != nil || changed {
		t.Fatalf("idempotent changed=%v err=%v", changed, err)
	}
}

func TestApplyTextEditCreatesRootTextOnBlankDoc(t *testing.T) {
	doc := &Document{Blocks: []Block{
		&AuthorIdsBlock{Header: BlockHeader{BlockType: 0x09, MinVersion: 1, CurrentVersion: 1}},
	}}
	changed, err := doc.ApplyTextEdit([]EditParagraph{
		{Style: ParagraphHeading, Runs: []EditRun{{Text: "Hello"}}},
		{Style: ParagraphBullet, Runs: []EditRun{{Text: "One"}}},
		{Style: ParagraphCheckboxChecked, Runs: []EditRun{{Text: "Done"}}},
	})
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	data, err := doc.Write()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	td := parsed.Scene().RootText.Value.BuildTextDocument()
	if len(td.Paragraphs) != 3 {
		t.Fatalf("paragraphs = %+v", td.Paragraphs)
	}
	if td.Paragraphs[0].Style != ParagraphHeading || td.Paragraphs[1].Style != ParagraphBullet || td.Paragraphs[2].Style != ParagraphCheckboxChecked {
		t.Fatalf("styles = %+v", td.Paragraphs)
	}
	if !strings.Contains(td.Paragraphs[2].Text, "Done") {
		t.Fatal("missing last text")
	}
}

func TestLCSMatchesBasic(t *testing.T) {
	oldT := []rune("Action Items\nNext meeting")
	newT := []rune("Action Items\nNext week meeting")
	oldToNew, newToOld := lcsMatches(oldT, newT)
	for ni, oi := range newToOld {
		if oi >= 0 && oldT[oi] != newT[ni] {
			t.Fatalf("bad match %d->%d", oi, ni)
		}
		if oi >= 0 && oldToNew[oi] != ni {
			t.Fatalf("inconsistent match")
		}
	}
	if newToOld[len(newT)-1] < 0 {
		t.Fatal("last char should match")
	}
}
