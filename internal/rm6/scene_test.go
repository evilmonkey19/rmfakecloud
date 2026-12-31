package rm6

import (
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	dir := filepath.Join(os.Getenv("HOME"), "codes", "rmfakecloud-ref", "fixtures", "rmscene")
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Skipf("fixture %s not available: %v", name, err)
	}
	return b
}

func TestTextDocument(t *testing.T) {
	doc, err := Parse(fixture(t, "Bold_Heading_Bullet_Normal.rm"))
	if err != nil {
		t.Fatal(err)
	}
	scene := doc.Scene()
	if scene.RootText == nil {
		t.Fatal("no root text")
	}
	td := scene.RootText.Value.BuildTextDocument()
	if len(td.Paragraphs) == 0 {
		t.Fatal("no paragraphs")
	}
	if td.Paragraphs[0].Style != ParagraphHeading && td.Paragraphs[0].Style != ParagraphPlain && td.Paragraphs[0].Style != ParagraphBold {
		t.Logf("first style %d", td.Paragraphs[0].Style)
	}
}

func TestTextInlineFormattingAndOrdering(t *testing.T) {
	doc, err := Parse(fixture(t, "test-crdt-ordering.rm"))
	if err != nil {
		t.Fatal(err)
	}
	td := doc.Scene().RootText.Value.BuildTextDocument()
	if len(td.Paragraphs) == 0 {
		t.Fatal("no paragraphs")
	}
	if td.Paragraphs[0].Style != ParagraphHeading {
		t.Fatalf("style = %d, want heading", td.Paragraphs[0].Style)
	}
	got := td.Paragraphs[0].Text
	if got != "A12_Z" {
		t.Fatalf("ordered text = %q, want %q", got, "A12_Z")
	}
}

func TestTextInlineBoldItalic(t *testing.T) {
	td := &TextData{
		Items: []TextItem{
			{ItemID: CrdtId{1, 1}, LeftID: CrdtId{}, RightID: CrdtId{}, Value: "Hi "},
			{ItemID: CrdtId{1, 4}, LeftID: CrdtId{1, 1}, RightID: CrdtId{}, Value: ""},
			{ItemID: CrdtId{1, 5}, LeftID: CrdtId{1, 4}, RightID: CrdtId{}, Value: "there"},
		},
		Styles: []TextStyle{{CharID: CrdtId{}, Style: ParagraphPlain}},
	}
	td.Items[1].SetFormat(3)
	doc := td.BuildTextDocument()
	if len(doc.Paragraphs) != 1 {
		t.Fatalf("paragraphs = %d", len(doc.Paragraphs))
	}
	p := doc.Paragraphs[0]
	if p.Text != "Hi there" {
		t.Fatalf("text = %q", p.Text)
	}
	if len(p.Runs) != 2 || p.Runs[0].Italic || !p.Runs[1].Italic {
		t.Fatalf("runs = %+v", p.Runs)
	}
}

func TestSceneHiddenLayer(t *testing.T) {
	doc, err := Parse(fixture(t, "Normal_A_stroke_2_layers_v3.3.2.rm"))
	if err != nil {
		t.Fatal(err)
	}
	scene := doc.Scene()
	countAll := 0
	scene.WalkVisible(func(c *SceneChild) bool {
		if c.Line != nil {
			countAll++
		}
		return true
	})
	if countAll == 0 {
		t.Fatal("expected visible lines")
	}
	// Hide the layer holding some strokes and check walk skips them.
	for _, g := range scene.Groups {
		if g.NodeID == (CrdtId{Part1: 1, Part2: 68}) {
			g.Visible.Value = false
		}
	}
	countHidden := 0
	scene.WalkVisible(func(c *SceneChild) bool {
		if c.Line != nil {
			countHidden++
		}
		return true
	})
	if countHidden >= countAll {
		t.Fatalf("hidden layer still drawn: %d vs %d", countHidden, countAll)
	}
}
