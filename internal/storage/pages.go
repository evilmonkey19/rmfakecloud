package storage

// PagePlacement describes where pages are inserted or moved in a document.
// BeforePageID/AfterPageID refer to pages that are not part of a move; Index is
// a zero-based final position in the page list.
type PagePlacement struct {
	BeforePageID string
	AfterPageID  string
	Index        *int
}

// AddPagesOptions controls adding a page to a document.
type AddPagesOptions struct {
	Placement    PagePlacement
	Mode         string // "blank" (default) or "copy"
	SourcePageID string
	Template     string
}

// TransferPagesOptions controls moving or copying pages to another document.
type TransferPagesOptions struct {
	Placement PagePlacement
	Mode      string // "move" or "copy"
}
