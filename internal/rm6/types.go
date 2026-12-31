// Package rm6 implements a lossless reader and writer for reMarkable .rm v6
// files (firmware 3+, Paper Pro) together with a scene/text model.
package rm6

import "fmt"

// HeaderV6 is the fixed 43 byte header of a v6 .rm file.
const HeaderV6 = "reMarkable .lines file, version=6          "

// CrdtId identifies an item in a CRDT sequence or a timestamp.
type CrdtId struct {
	Part1 uint8
	Part2 uint64
}

func (c CrdtId) String() string { return fmt.Sprintf("%d:%d", c.Part1, c.Part2) }

// Lww is a last-write-wins value.
type Lww[T any] struct {
	Timestamp CrdtId
	Value     T
}

// RGBA is a straight (non-premultiplied) colour.
type RGBA struct {
	R, G, B, A uint8
}

// PenColor values as stored in the file.
const (
	ColorBlack       = 0
	ColorGray        = 1
	ColorWhite       = 2
	ColorYellow      = 3
	ColorGreen       = 4
	ColorPink        = 5
	ColorBlue        = 6
	ColorRed         = 7
	ColorGrayOverlap = 8
	ColorHighlight   = 9
	ColorGreen2      = 10
	ColorCyan        = 11
	ColorMagenta     = 12
	ColorYellow2     = 13
)

// Pen tool ids.
const (
	ToolPaintbrush1       = 0
	ToolPencil1           = 1
	ToolBallpoint1        = 2
	ToolMarker1           = 3
	ToolFineliner1        = 4
	ToolHighlighter1      = 5
	ToolEraser            = 6
	ToolMechanicalPencil1 = 7
	ToolEraserArea        = 8
	ToolPaintbrush2       = 12
	ToolMechanicalPencil2 = 13
	ToolPencil2           = 14
	ToolBallpoint2        = 15
	ToolMarker2           = 16
	ToolFineliner2        = 17
	ToolHighlighter2      = 18
	ToolCalligraphy       = 21
	ToolShader            = 23
)

// ParagraphStyle values as stored in the file.
type ParagraphStyle uint8

const (
	ParagraphBasic ParagraphStyle = iota
	ParagraphPlain
	ParagraphHeading
	ParagraphBold
	ParagraphBullet
	ParagraphBullet2
	ParagraphCheckbox
	ParagraphCheckboxChecked
)

// BlockHeader keeps the original framing of a top level block. Extra holds
// bytes at the end of the block which the parser did not understand; they are
// written back verbatim.
type BlockHeader struct {
	BlockType      byte
	Unknown        byte
	MinVersion     byte
	CurrentVersion byte
	Extra          []byte
}

// Block is a top-level .rm v6 block.
type Block interface {
	HeaderPtr() *BlockHeader
	writeContent(*encoder) error
}

// AuthorID maps an author number to a 16 byte UUID.
type AuthorID struct {
	ID   uint16
	UUID [16]byte
}

type AuthorIdsBlock struct {
	Header  BlockHeader
	Authors []AuthorID
}

func (b *AuthorIdsBlock) HeaderPtr() *BlockHeader { return &b.Header }

type MigrationInfoBlock struct {
	Header      BlockHeader
	MigrationID CrdtId
	IsDevice    bool
	HasUnknown  bool
	Unknown     bool
}

func (b *MigrationInfoBlock) HeaderPtr() *BlockHeader { return &b.Header }

type PageInfoBlock struct {
	Header            BlockHeader
	LoadsCount        uint32
	MergesCount       uint32
	TextCharsCount    uint32
	TextLinesCount    uint32
	TypeFolioUseCount uint32
	HasTypeFolio      bool
}

func (b *PageInfoBlock) HeaderPtr() *BlockHeader { return &b.Header }

type SceneInfoBlock struct {
	Header              BlockHeader
	CurrentLayer        Lww[CrdtId]
	BackgroundVisible   *Lww[bool]
	RootDocumentVisible *Lww[bool]
	PaperSize           *[2]uint32
}

func (b *SceneInfoBlock) HeaderPtr() *BlockHeader { return &b.Header }

type SceneTreeBlock struct {
	Header      BlockHeader
	TreeID      CrdtId
	NodeID      CrdtId
	IsUpdate    bool
	ParentID    CrdtId
	ParentExtra []byte
}

func (b *SceneTreeBlock) HeaderPtr() *BlockHeader { return &b.Header }

type Group struct {
	NodeID          CrdtId
	Label           Lww[string]
	Visible         Lww[bool]
	AnchorID        *Lww[CrdtId]
	AnchorType      *Lww[uint8]
	AnchorThreshold *Lww[float32]
	AnchorOriginX   *Lww[float32]
}

type TreeNodeBlock struct {
	Header BlockHeader
	Group  Group
}

func (b *TreeNodeBlock) HeaderPtr() *BlockHeader { return &b.Header }

// TextItem is one CRDT item of a RootTextBlock. Value is a string unless
// Format is non-nil, in which case Format is an inline formatting code
// (1 bold on, 2 bold off, 3 italic on, 4 italic off).
type TextItem struct {
	ItemID        CrdtId
	LeftID        CrdtId
	RightID       CrdtId
	DeletedLength uint32
	Value         string
	Format        *int

	hasValueBlock bool
	rawText       string
}

// SetFormat makes this item an inline formatting marker.
func (t *TextItem) SetFormat(code int) {
	t.Value = ""
	t.Format = &code
	t.hasValueBlock = true
	t.rawText = ""
}

// SetValue makes this item a string item.
func (t *TextItem) SetValue(s string) {
	t.Value = s
	t.Format = nil
	t.hasValueBlock = s != ""
	t.rawText = s
}

type TextStyle struct {
	CharID    CrdtId
	Timestamp CrdtId
	Style     ParagraphStyle
	Marker    uint8
}

type TextData struct {
	Items  []TextItem
	Styles []TextStyle
	PosX   float64
	PosY   float64
	Width  float32
}

// Style returns the paragraph style for the given paragraph start id.
func (t *TextData) Style(id CrdtId) ParagraphStyle {
	for _, s := range t.Styles {
		if s.CharID == id {
			return s.Style
		}
	}
	return ParagraphPlain
}

type RootTextBlock struct {
	Header  BlockHeader
	BlockID CrdtId
	Value   TextData
}

func (b *RootTextBlock) HeaderPtr() *BlockHeader { return &b.Header }

type PointV1 struct {
	SpeedRaw     float32
	DirectionRaw float32
	WidthRaw     float32
	PressureRaw  float32
}

type Point struct {
	X, Y      float32
	Speed     int
	Direction int
	Width     int
	Pressure  int
	v1        *PointV1
}

type Line struct {
	Tool           int
	Color          int
	ThicknessScale float64
	StartingLength float32
	Points         []Point
	Timestamp      CrdtId
	MoveID         *CrdtId
	ColorRGBA      *RGBA
}

type Rectangle struct {
	X, Y, W, H float64
}

type GlyphRange struct {
	Start      *uint32
	Length     uint32
	HasLength  bool
	Color      int
	Text       string
	Rectangles []Rectangle
	ColorRGBA  *RGBA
}

type SceneItemBase struct {
	ParentID      CrdtId
	ItemID        CrdtId
	LeftID        CrdtId
	RightID       CrdtId
	DeletedLength uint32
	HasValue      bool
	ItemType      byte
	ExtraValue    []byte
}

type LineItemBlock struct {
	Header BlockHeader
	Item   SceneItemBase
	Line   *Line
}

func (b *LineItemBlock) HeaderPtr() *BlockHeader { return &b.Header }

type GlyphItemBlock struct {
	Header BlockHeader
	Item   SceneItemBase
	Glyph  *GlyphRange
}

func (b *GlyphItemBlock) HeaderPtr() *BlockHeader { return &b.Header }

type GroupItemBlock struct {
	Header BlockHeader
	Item   SceneItemBase
	NodeID CrdtId
}

func (b *GroupItemBlock) HeaderPtr() *BlockHeader { return &b.Header }

type SceneTextItemBlock struct {
	Header BlockHeader
	Item   SceneItemBase
}

func (b *SceneTextItemBlock) HeaderPtr() *BlockHeader { return &b.Header }

type TombstoneItemBlock struct {
	Header BlockHeader
	Item   SceneItemBase
}

func (b *TombstoneItemBlock) HeaderPtr() *BlockHeader { return &b.Header }

// RawBlock is an unknown block or a known block which could not be parsed. Its
// payload is written back byte for byte.
type RawBlock struct {
	Header BlockHeader
	Data   []byte
}

func (b *RawBlock) HeaderPtr() *BlockHeader { return &b.Header }
func (b *RawBlock) writeContent(e *encoder) error {
	_, err := e.w.Write(b.Data)
	return err
}

// Document is a complete .rm v6 file.
type Document struct {
	Blocks []Block
}
