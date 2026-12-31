package rm6

import (
	"bytes"
	"fmt"
	"math"
	"unicode/utf8"
)

// Parse parses a .rm v6 file. Unknown blocks and trailing bytes inside known
// blocks are preserved so that Write can reproduce the input byte for byte.
func Parse(data []byte) (*Document, error) {
	if len(data) < len(HeaderV6) || string(data[:len(HeaderV6)]) != HeaderV6 {
		return nil, ErrBadHeader
	}
	d := &decoder{data: data, pos: len(HeaderV6)}
	doc := &Document{}
	for d.rem() > 0 {
		if d.rem() < 4 {
			return nil, fmt.Errorf("rm6: trailing %d bytes after last block", d.rem())
		}
		n, err := d.u32()
		if err != nil {
			return nil, err
		}
		unk, err := d.u8()
		if err != nil {
			return nil, err
		}
		minv, err := d.u8()
		if err != nil {
			return nil, err
		}
		curv, err := d.u8()
		if err != nil {
			return nil, err
		}
		typ, err := d.u8()
		if err != nil {
			return nil, err
		}
		content, err := d.bytes(int(n))
		if err != nil {
			return nil, err
		}
		hdr := BlockHeader{BlockType: typ, Unknown: unk, MinVersion: minv, CurrentVersion: curv}
		block, err := parseBlock(hdr, content)
		if err != nil {
			// Preserve unreadable/unknown blocks verbatim.
			block = &RawBlock{Header: hdr, Data: append([]byte(nil), content...)}
		}
		doc.Blocks = append(doc.Blocks, block)
	}
	return doc, nil
}

func parseBlock(hdr BlockHeader, content []byte) (Block, error) {
	d := &decoder{data: content}
	var b Block
	var err error
	switch hdr.BlockType {
	case 0x00:
		b, err = parseMigrationInfo(hdr, d)
	case 0x01:
		b, err = parseSceneTree(hdr, d)
	case 0x02:
		b, err = parseTreeNode(hdr, d)
	case 0x03:
		b, err = parseSceneItem(hdr, d)
	case 0x04:
		b, err = parseSceneItem(hdr, d)
	case 0x05:
		b, err = parseSceneItem(hdr, d)
	case 0x06:
		b, err = parseSceneItem(hdr, d)
	case 0x07:
		b, err = parseRootText(hdr, d)
	case 0x08:
		b, err = parseSceneItem(hdr, d)
	case 0x09:
		b, err = parseAuthorIds(hdr, d)
	case 0x0a:
		b, err = parsePageInfo(hdr, d)
	case 0x0d:
		b, err = parseSceneInfo(hdr, d)
	default:
		return &RawBlock{Header: hdr, Data: append([]byte(nil), content...)}, nil
	}
	if err != nil {
		return nil, err
	}
	if d.rem() > 0 {
		hdr.Extra = append([]byte(nil), d.data[d.pos:]...)
		*b.HeaderPtr() = hdr
	}
	return b, nil
}

func parseAuthorIds(hdr BlockHeader, d *decoder) (Block, error) {
	n, err := d.varuint()
	if err != nil {
		return nil, err
	}
	b := &AuthorIdsBlock{Header: hdr}
	for i := uint64(0); i < n; i++ {
		sub, err := d.readSubblock(0)
		if err != nil {
			return nil, err
		}
		l, err := sub.varuint()
		if err != nil {
			return nil, err
		}
		if l != 16 {
			return nil, fmt.Errorf("rm6: author uuid length %d", l)
		}
		uuid, err := sub.bytes(16)
		if err != nil {
			return nil, err
		}
		id, err := sub.u16()
		if err != nil {
			return nil, err
		}
		var u [16]byte
		copy(u[:], uuid)
		b.Authors = append(b.Authors, AuthorID{ID: id, UUID: u})
	}
	return b, nil
}

func parseMigrationInfo(hdr BlockHeader, d *decoder) (Block, error) {
	id, err := d.readID(1)
	if err != nil {
		return nil, err
	}
	isDevice, err := d.readBool(2)
	if err != nil {
		return nil, err
	}
	b := &MigrationInfoBlock{Header: hdr, MigrationID: id, IsDevice: isDevice}
	if d.checkTag(3, tagByte1) {
		v, err := d.readBool(3)
		if err != nil {
			return nil, err
		}
		b.HasUnknown = true
		b.Unknown = v
	}
	return b, nil
}

func parsePageInfo(hdr BlockHeader, d *decoder) (Block, error) {
	b := &PageInfoBlock{Header: hdr}
	var err error
	if b.LoadsCount, err = d.readInt(1); err != nil {
		return nil, err
	}
	if b.MergesCount, err = d.readInt(2); err != nil {
		return nil, err
	}
	if b.TextCharsCount, err = d.readInt(3); err != nil {
		return nil, err
	}
	if b.TextLinesCount, err = d.readInt(4); err != nil {
		return nil, err
	}
	if d.checkTag(5, tagByte4) {
		if b.TypeFolioUseCount, err = d.readInt(5); err != nil {
			return nil, err
		}
		b.HasTypeFolio = true
	}
	return b, nil
}

func parseSceneInfo(hdr BlockHeader, d *decoder) (Block, error) {
	b := &SceneInfoBlock{Header: hdr}
	var err error
	if b.CurrentLayer, err = d.readLwwID(1); err != nil {
		return nil, err
	}
	if d.rem() > 0 && d.checkTag(2, tagLen4) {
		v, err := d.readLwwBool(2)
		if err != nil {
			return nil, err
		}
		b.BackgroundVisible = &v
	}
	if d.rem() > 0 && d.checkTag(3, tagLen4) {
		v, err := d.readLwwBool(3)
		if err != nil {
			return nil, err
		}
		b.RootDocumentVisible = &v
	}
	if d.rem() > 0 && d.checkTag(5, tagLen4) {
		v, err := d.readIntPair(5)
		if err != nil {
			return nil, err
		}
		b.PaperSize = v
	}
	return b, nil
}

func parseSceneTree(hdr BlockHeader, d *decoder) (Block, error) {
	treeID, err := d.readID(1)
	if err != nil {
		return nil, err
	}
	nodeID, err := d.readID(2)
	if err != nil {
		return nil, err
	}
	isUpdate, err := d.readBool(3)
	if err != nil {
		return nil, err
	}
	sub, err := d.readSubblock(4)
	if err != nil {
		return nil, err
	}
	parentID, err := sub.readID(1)
	if err != nil {
		return nil, err
	}
	b := &SceneTreeBlock{Header: hdr, TreeID: treeID, NodeID: nodeID, IsUpdate: isUpdate, ParentID: parentID}
	if sub.rem() > 0 {
		b.ParentExtra = append([]byte(nil), sub.data[sub.pos:]...)
	}
	return b, nil
}

func parseTreeNode(hdr BlockHeader, d *decoder) (Block, error) {
	nodeID, err := d.readID(1)
	if err != nil {
		return nil, err
	}
	label, err := d.readLwwString(2)
	if err != nil {
		return nil, err
	}
	visible, err := d.readLwwBool(3)
	if err != nil {
		return nil, err
	}
	g := Group{NodeID: nodeID, Label: label, Visible: visible}
	if d.rem() > 0 && d.checkTag(7, tagLen4) {
		a, err := d.readLwwID(7)
		if err != nil {
			return nil, err
		}
		at, err := d.readLwwByte(8)
		if err != nil {
			return nil, err
		}
		th, err := d.readLwwFloat(9)
		if err != nil {
			return nil, err
		}
		ox, err := d.readLwwFloat(10)
		if err != nil {
			return nil, err
		}
		g.AnchorID = &a
		g.AnchorType = &at
		g.AnchorThreshold = &th
		g.AnchorOriginX = &ox
	}
	return &TreeNodeBlock{Header: hdr, Group: g}, nil
}

func parseSceneItem(hdr BlockHeader, d *decoder) (Block, error) {
	parentID, err := d.readID(1)
	if err != nil {
		return nil, err
	}
	itemID, err := d.readID(2)
	if err != nil {
		return nil, err
	}
	leftID, err := d.readID(3)
	if err != nil {
		return nil, err
	}
	rightID, err := d.readID(4)
	if err != nil {
		return nil, err
	}
	deleted, err := d.readInt(5)
	if err != nil {
		return nil, err
	}
	base := SceneItemBase{
		ParentID: parentID, ItemID: itemID, LeftID: leftID, RightID: rightID, DeletedLength: deleted,
	}
	if !d.hasSubblock(6) {
		switch hdr.BlockType {
		case 0x03:
			return &GlyphItemBlock{Header: hdr, Item: base}, nil
		case 0x04:
			return &GroupItemBlock{Header: hdr, Item: base}, nil
		case 0x05:
			return &LineItemBlock{Header: hdr, Item: base}, nil
		case 0x06:
			return &SceneTextItemBlock{Header: hdr, Item: base}, nil
		case 0x08:
			return &TombstoneItemBlock{Header: hdr, Item: base}, nil
		}
	}
	sub, err := d.readSubblock(6)
	if err != nil {
		return nil, err
	}
	itemType, err := sub.u8()
	if err != nil {
		return nil, err
	}
	base.HasValue = true
	base.ItemType = itemType
	switch hdr.BlockType {
	case 0x03:
		g, err := parseGlyphRange(sub)
		if err != nil {
			return nil, err
		}
		base.ExtraValue = append([]byte(nil), sub.data[sub.pos:]...)
		return &GlyphItemBlock{Header: hdr, Item: base, Glyph: g}, nil
	case 0x04:
		nodeID, err := sub.readID(2)
		if err != nil {
			return nil, err
		}
		base.ExtraValue = append([]byte(nil), sub.data[sub.pos:]...)
		return &GroupItemBlock{Header: hdr, Item: base, NodeID: nodeID}, nil
	case 0x05:
		line, err := parseLine(sub, int(hdr.CurrentVersion))
		if err != nil {
			return nil, err
		}
		base.ExtraValue = append([]byte(nil), sub.data[sub.pos:]...)
		return &LineItemBlock{Header: hdr, Item: base, Line: line}, nil
	case 0x06:
		base.ExtraValue = append([]byte(nil), sub.data[sub.pos:]...)
		return &SceneTextItemBlock{Header: hdr, Item: base}, nil
	case 0x08:
		base.ExtraValue = append([]byte(nil), sub.data[sub.pos:]...)
		return &TombstoneItemBlock{Header: hdr, Item: base}, nil
	}
	return nil, fmt.Errorf("rm6: unknown scene item block type %d", hdr.BlockType)
}

func parseLine(d *decoder, version int) (*Line, error) {
	tool, err := d.readInt(1)
	if err != nil {
		return nil, err
	}
	color, err := d.readInt(2)
	if err != nil {
		return nil, err
	}
	thickness, err := d.readDouble(3)
	if err != nil {
		return nil, err
	}
	starting, err := d.readFloat(4)
	if err != nil {
		return nil, err
	}
	pts, err := d.readSubblock(5)
	if err != nil {
		return nil, err
	}
	if version == 0 {
		version = 2
	}
	pointSize := 14
	if version == 1 {
		pointSize = 24
	} else if version != 2 {
		return nil, fmt.Errorf("rm6: unknown line version %d", version)
	}
	if pts.rem()%pointSize != 0 {
		return nil, fmt.Errorf("rm6: point data size %d not multiple of %d", pts.rem(), pointSize)
	}
	line := &Line{Tool: int(tool), Color: int(color), ThicknessScale: thickness, StartingLength: starting}
	for pts.rem() > 0 {
		var p Point
		if p.X, err = pts.f32(); err != nil {
			return nil, err
		}
		if p.Y, err = pts.f32(); err != nil {
			return nil, err
		}
		if version == 1 {
			rawSpeed, err := pts.f32()
			if err != nil {
				return nil, err
			}
			rawDir, err := pts.f32()
			if err != nil {
				return nil, err
			}
			rawWidth, err := pts.f32()
			if err != nil {
				return nil, err
			}
			rawPressure, err := pts.f32()
			if err != nil {
				return nil, err
			}
			p.v1 = &PointV1{SpeedRaw: rawSpeed, DirectionRaw: rawDir, WidthRaw: rawWidth, PressureRaw: rawPressure}
			p.Speed = int(float64(rawSpeed) * 4)
			p.Direction = int(float64(rawDir) * 255 / (2 * math.Pi))
			p.Width = int(math.Round(float64(rawWidth) * 4))
			p.Pressure = int(float64(rawPressure) * 255)
		} else {
			speed, err := pts.u16()
			if err != nil {
				return nil, err
			}
			width, err := pts.u16()
			if err != nil {
				return nil, err
			}
			dir, err := pts.u8()
			if err != nil {
				return nil, err
			}
			pressure, err := pts.u8()
			if err != nil {
				return nil, err
			}
			p.Speed, p.Width, p.Direction, p.Pressure = int(speed), int(width), int(dir), int(pressure)
		}
		line.Points = append(line.Points, p)
	}
	ts, err := d.readID(6)
	if err != nil {
		return nil, err
	}
	line.Timestamp = ts
	if d.checkTag(7, tagID) {
		move, err := d.readID(7)
		if err != nil {
			return nil, err
		}
		line.MoveID = &move
	}
	if d.checkTag(8, tagByte4) {
		rgba, err := d.readColorOptional(8)
		if err != nil {
			return nil, err
		}
		line.ColorRGBA = rgba
	}
	return line, nil
}

func parseGlyphRange(d *decoder) (*GlyphRange, error) {
	g := &GlyphRange{}
	var err error
	if g.Start, err = d.readIntOptional(2); err != nil {
		return nil, err
	}
	if d.checkTag(3, tagByte4) {
		v, err := d.readInt(3)
		if err != nil {
			return nil, err
		}
		g.Length = v
		g.HasLength = true
	}
	color, err := d.readInt(4)
	if err != nil {
		return nil, err
	}
	g.Color = int(color)
	if g.Text, err = d.readString(5); err != nil {
		return nil, err
	}
	if !g.HasLength {
		g.Length = uint32(utf8.RuneCountInString(g.Text))
	}
	rects, err := d.readSubblock(6)
	if err != nil {
		return nil, err
	}
	n, err := rects.varuint()
	if err != nil {
		return nil, err
	}
	for i := uint64(0); i < n; i++ {
		var r Rectangle
		if r.X, err = rects.f64(); err != nil {
			return nil, err
		}
		if r.Y, err = rects.f64(); err != nil {
			return nil, err
		}
		if r.W, err = rects.f64(); err != nil {
			return nil, err
		}
		if r.H, err = rects.f64(); err != nil {
			return nil, err
		}
		g.Rectangles = append(g.Rectangles, r)
	}
	if d.checkTag(10, tagByte4) {
		rgba, err := d.readColorOptional(10)
		if err != nil {
			return nil, err
		}
		g.ColorRGBA = rgba
	}
	return g, nil
}

func parseTextItem(d *decoder) (TextItem, error) {
	sub, err := d.readSubblock(0)
	if err != nil {
		return TextItem{}, err
	}
	var it TextItem
	if it.ItemID, err = sub.readID(2); err != nil {
		return it, err
	}
	if it.LeftID, err = sub.readID(3); err != nil {
		return it, err
	}
	if it.RightID, err = sub.readID(4); err != nil {
		return it, err
	}
	if it.DeletedLength, err = sub.readInt(5); err != nil {
		return it, err
	}
	if sub.hasSubblock(6) {
		text, fmtPtr, err := sub.readStringWithFormat(6)
		if err != nil {
			return it, err
		}
		it.hasValueBlock = true
		it.rawText = text
		if fmtPtr != nil {
			it.Format = fmtPtr
		} else {
			it.Value = text
		}
	}
	return it, nil
}

func parseRootText(hdr BlockHeader, d *decoder) (Block, error) {
	blockID, err := d.readID(1)
	if err != nil {
		return nil, err
	}
	body, err := d.readSubblock(2)
	if err != nil {
		return nil, err
	}
	itemsWrap, err := body.readSubblock(1)
	if err != nil {
		return nil, err
	}
	itemsSub, err := itemsWrap.readSubblock(1)
	if err != nil {
		return nil, err
	}
	nItems, err := itemsSub.varuint()
	if err != nil {
		return nil, err
	}
	value := TextData{}
	for i := uint64(0); i < nItems; i++ {
		it, err := parseTextItem(itemsSub)
		if err != nil {
			return nil, err
		}
		value.Items = append(value.Items, it)
	}
	stylesWrap, err := body.readSubblock(2)
	if err != nil {
		return nil, err
	}
	stylesSub, err := stylesWrap.readSubblock(1)
	if err != nil {
		return nil, err
	}
	nStyles, err := stylesSub.varuint()
	if err != nil {
		return nil, err
	}
	for i := uint64(0); i < nStyles; i++ {
		charID, err := stylesSub.crdtID()
		if err != nil {
			return nil, err
		}
		ts, err := stylesSub.readID(1)
		if err != nil {
			return nil, err
		}
		fmtSub, err := stylesSub.readSubblock(2)
		if err != nil {
			return nil, err
		}
		marker, err := fmtSub.u8()
		if err != nil {
			return nil, err
		}
		style, err := fmtSub.u8()
		if err != nil {
			return nil, err
		}
		value.Styles = append(value.Styles, TextStyle{CharID: charID, Timestamp: ts, Style: ParagraphStyle(style), Marker: marker})
	}
	posSub, err := d.readSubblock(3)
	if err != nil {
		return nil, err
	}
	if value.PosX, err = posSub.f64(); err != nil {
		return nil, err
	}
	if value.PosY, err = posSub.f64(); err != nil {
		return nil, err
	}
	if value.Width, err = d.readFloat(4); err != nil {
		return nil, err
	}
	return &RootTextBlock{Header: hdr, BlockID: blockID, Value: value}, nil
}

// ParseHeaderVersion returns the .rm format version from a file header.
func ParseHeaderVersion(data []byte) (int, error) {
	if len(data) < len(HeaderV6) {
		return 0, ErrBadHeader
	}
	if string(data[:len(HeaderV6)]) == HeaderV6 {
		return 6, nil
	}
	if bytes.HasPrefix(data, []byte("reMarkable .lines file, version=3          ")) {
		return 3, nil
	}
	if bytes.HasPrefix(data, []byte("reMarkable .lines file, version=5          ")) {
		return 5, nil
	}
	return 0, ErrBadHeader
}
