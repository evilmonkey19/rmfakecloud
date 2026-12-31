package docview

import "testing"

func TestParseContentV2OrderDeletedTagsRedir(t *testing.T) {
	data := []byte(`{
		"fileType":"pdf","formatVersion":2,
		"tags":[{"name":"Important","timestamp":1}],
		"pageTags":[{"name":"Tag A","pageId":"p1","timestamp":1},{"name":"Tag B","pageId":"p2","timestamp":1}],
		"cPages":{"pages":[
			{"id":"p2","idx":{"timestamp":"1:2","value":"bac"},"template":{"timestamp":"1:1","value":"Lines"},"redir":{"timestamp":"1:2","value":5}},
			{"id":"del","idx":{"timestamp":"1:2","value":"bab"},"template":{"value":"Blank"},"deleted":{"timestamp":"1:2","value":1}},
			{"id":"p1","idx":{"timestamp":"1:2","value":"baa"},"template":{"value":"Blank"},"redir":{"value":2}}
		]}
	}`)
	c, err := ParseContent(data)
	if err != nil {
		t.Fatal(err)
	}
	if c.FormatVersion != 2 || c.FileType != "pdf" {
		t.Fatalf("bad content %+v", c)
	}
	if len(c.DocTags) != 1 || c.DocTags[0] != "Important" {
		t.Fatalf("doc tags %+v", c.DocTags)
	}
	if len(c.Pages) != 2 {
		t.Fatalf("pages %+v", c.Pages)
	}
	if c.Pages[0].ID != "p1" || c.Pages[0].Index != 0 || c.Pages[0].Template != "Blank" {
		t.Fatalf("page0 %+v", c.Pages[0])
	}
	if c.Pages[0].Redir == nil || *c.Pages[0].Redir != 2 {
		t.Fatalf("page0 redir %+v", c.Pages[0].Redir)
	}
	if len(c.Pages[0].Tags) != 1 || c.Pages[0].Tags[0] != "Tag A" {
		t.Fatalf("page0 tags %+v", c.Pages[0].Tags)
	}
	if c.Pages[1].ID != "p2" || c.Pages[1].Index != 1 || c.Pages[1].Template != "Lines" {
		t.Fatalf("page1 %+v", c.Pages[1])
	}
	if c.Pages[1].Redir == nil || *c.Pages[1].Redir != 5 {
		t.Fatalf("page1 redir %+v", c.Pages[1].Redir)
	}
}

func TestParseContentV1(t *testing.T) {
	data := []byte(`{"fileType":"notebook","formatVersion":1,"pages":["a","b","c"],"redirectionPageMap":[0,2,1]}`)
	c, err := ParseContent(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Pages) != 3 || c.Pages[0].ID != "a" || c.Pages[2].Index != 2 {
		t.Fatalf("pages %+v", c.Pages)
	}
	if c.Pages[1].Redir == nil || *c.Pages[1].Redir != 2 {
		t.Fatalf("redir %+v", c.Pages[1].Redir)
	}
	if c.Pages[0].Template != "Blank" {
		t.Fatalf("template %q", c.Pages[0].Template)
	}
}

func TestParseContentDeletedStringAndEmpty(t *testing.T) {
	data := []byte(`{"fileType":"notebook","formatVersion":2,"cPages":{"pages":[
		{"id":"x","idx":{"value":"a"},"deleted":{"value":true}},
		{"id":"y","idx":{"value":"b"}}
	]}}`)
	c, err := ParseContent(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Pages) != 1 || c.Pages[0].ID != "y" {
		t.Fatalf("pages %+v", c.Pages)
	}
}
