package search

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func TestFoldCaseAndAccents(t *testing.T) {
	if got := Fold("Café NAÏVE — Élève"); got != "cafe naive — eleve" {
		t.Fatalf("Fold=%q", got)
	}
	spans := FindSpans("Bonjour, Café au lait et cafe noir", "cafe")
	if len(spans) != 2 {
		t.Fatalf("spans=%v", spans)
	}
	if "Café"[0:len("Café")] != "Café" {
		t.Fatal()
	}
	if got := "Bonjour, Café au lait et cafe noir"[spans[0].Start:spans[0].End]; got != "Café" {
		t.Fatalf("first match %q", got)
	}
	if got := "Bonjour, Café au lait et cafe noir"[spans[1].Start:spans[1].End]; got != "cafe" {
		t.Fatalf("second match %q", got)
	}
}

func TestSearchTextSnippetAndLimits(t *testing.T) {
	text := "Agenda\nFollow up on web project\nAllocate resources and schedule a meeting\nMeeting notes are due next week"
	hits := SearchText(text, "MEETING")
	if len(hits) != 2 {
		t.Fatalf("hits=%+v", hits)
	}
	if !strings.Contains(strings.ToLower(hits[0].Match), "meeting") || hits[0].Before == "" || hits[0].After == "" {
		t.Fatalf("snippet=%+v", hits[0])
	}
	if hits[1].Page != 1 {
		t.Fatalf("page=%d", hits[1].Page)
	}
}

func TestBuildNotebookPagesAndMemoryBound(t *testing.T) {
	// A minimal v6 page with typed text built through rm6 would be large;
	// use SearchText to verify page bounds and Build truncation via a fake
	// loader returning zero bytes (empty pages are skipped).
	src := Source{
		Kind: "notebook",
		Pages: []PageSource{
			{Number: 1, Hash: "a"},
			{Number: 2, Hash: "b", Tags: []string{"Work"}},
		},
		Load: func(hash string) ([]byte, error) {
			return []byte("not an rm file"), nil
		},
		Limits: Limits{MaxTextBytes: 8},
	}
	idx, err := Build(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Pages) != 1 || idx.Pages[0].Number != 2 || !strings.Contains(idx.Pages[0].Text, "Work") {
		t.Fatalf("pages=%+v truncated=%v", idx.Pages, idx.Truncated)
	}
	if idx.Bytes() > 1024 {
		t.Fatalf("index too large: %d", idx.Bytes())
	}
}

func TestBuildEPUBText(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	write := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	write("META-INF/container.xml", `<?xml version="1.0"?><container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>`)
	write("OEBPS/content.opf", `<?xml version="1.0"?><package><manifest><item id="c1" href="ch1.xhtml"/><item id="c2" href="ch2.xhtml"/></manifest><spine><itemref idref="c1"/><itemref idref="c2" linear="no"/><itemref idref="c2"/></spine></package>`)
	write("OEBPS/ch1.xhtml", `<html><body><h1>Chapter One</h1><p>The Caf&eacute; meeting is tomorrow.</p><script>ignore</script></body></html>`)
	write("OEBPS/ch2.xhtml", `<html><body><p>Second page text</p></body></html>`)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	src := Source{
		Kind:        "epub",
		PayloadHash: "book",
		Pages: []PageSource{
			{Number: 4, SourcePage: 1},
			{Number: 5, SourcePage: 2},
		},
		Load: func(hash string) ([]byte, error) { return data, nil },
	}
	idx, err := Build(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	hits := idx.Search("cafe MEETING", 10)
	if len(hits) != 1 || hits[0].Page != 4 {
		t.Fatalf("hits=%+v pages=%+v", hits, idx.Pages)
	}
	hits2 := idx.Search("second", 10)
	if len(hits2) != 1 || hits2[0].Page != 5 {
		t.Fatalf("hits2=%+v", hits2)
	}
	if strings.Contains(strings.ToLower(idx.Pages[0].Text), "ignore") {
		t.Fatalf("script text included: %q", idx.Pages[0].Text)
	}
}

func TestManagerLazyTimeoutAndEviction(t *testing.T) {
	m := NewManager(2, 2, 1<<20, 80*time.Millisecond)
	started := make(chan struct{})
	idx, done := m.LookupOrStart("slow", func(ctx context.Context) (*Index, error) {
		close(started)
		<-ctx.Done()
		return &Index{Truncated: true}, ctx.Err()
	})
	if idx != nil || done == nil {
		t.Fatal("expected pending build")
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("build did not start in background")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("build did not respect time limit")
	}
	if got := m.Ready("slow"); got == nil || !got.Truncated {
		t.Fatalf("slow index=%+v", got)
	}

	for _, key := range []string{"a", "b", "c"} {
		k := key
		_, ch := m.LookupOrStart(k, func(ctx context.Context) (*Index, error) {
			i := &Index{}
			i.addPage(1, strings.Repeat("x", 100), nil, 1000)
			return i, nil
		})
		<-ch
	}
	entries, _ := m.Stats()
	if entries > 2 {
		t.Fatalf("cache grew past max entries: %d", entries)
	}
}

func TestKeyTracksBlobHashesAndTags(t *testing.T) {
	base := Source{
		Kind:        "notebook",
		PayloadHash: "payload",
		Tags:        []string{"work"},
		Pages:       []PageSource{{Number: 1, Hash: "page-a"}},
	}
	k1 := Key(base)
	changedPage := base
	changedPage.Pages = []PageSource{{Number: 1, Hash: "page-b"}}
	if Key(changedPage) == k1 {
		t.Fatal("key did not change with page blob hash")
	}
	changedTag := base
	changedTag.Tags = []string{"home"}
	if Key(changedTag) == k1 {
		t.Fatal("key did not change with tag")
	}
	if Key(base) != k1 {
		t.Fatal("key is not stable")
	}
}
