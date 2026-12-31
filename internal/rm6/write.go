package rm6

import (
	"fmt"
)

// Write serializes the document back to .rm v6 bytes.
func (doc *Document) Write() ([]byte, error) {
	out := newEncoder()
	if _, err := out.w.WriteString(HeaderV6); err != nil {
		return nil, err
	}
	for _, b := range doc.Blocks {
		hdr := b.HeaderPtr()
		child := newEncoder()
		if raw, ok := b.(*RawBlock); ok {
			if _, err := child.w.Write(raw.Data); err != nil {
				return nil, err
			}
			if len(hdr.Extra) > 0 {
				if _, err := child.w.Write(hdr.Extra); err != nil {
					return nil, err
				}
			}
		} else {
			if err := b.writeContent(child); err != nil {
				return nil, err
			}
			if len(hdr.Extra) > 0 {
				if _, err := child.w.Write(hdr.Extra); err != nil {
					return nil, err
				}
			}
		}
		if err := out.u32(uint32(child.w.Len())); err != nil {
			return nil, err
		}
		if err := out.u8(hdr.Unknown); err != nil {
			return nil, err
		}
		if err := out.u8(hdr.MinVersion); err != nil {
			return nil, err
		}
		if err := out.u8(hdr.CurrentVersion); err != nil {
			return nil, err
		}
		if err := out.u8(hdr.BlockType); err != nil {
			return nil, err
		}
		if _, err := out.w.Write(child.w.Bytes()); err != nil {
			return nil, err
		}
	}
	return out.w.Bytes(), nil
}

func (b *AuthorIdsBlock) writeContent(e *encoder) error {
	if err := e.varuint(uint64(len(b.Authors))); err != nil {
		return err
	}
	for _, a := range b.Authors {
		if err := e.subblock(0, func(c *encoder) error {
			if err := c.varuint(16); err != nil {
				return err
			}
			if _, err := c.w.Write(a.UUID[:]); err != nil {
				return err
			}
			return c.u16(a.ID)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (b *MigrationInfoBlock) writeContent(e *encoder) error {
	if err := e.writeID(1, b.MigrationID); err != nil {
		return err
	}
	if err := e.writeBool(2, b.IsDevice); err != nil {
		return err
	}
	if b.HasUnknown {
		if err := e.writeBool(3, b.Unknown); err != nil {
			return err
		}
	}
	return nil
}

func (b *PageInfoBlock) writeContent(e *encoder) error {
	if err := e.writeInt(1, b.LoadsCount); err != nil {
		return err
	}
	if err := e.writeInt(2, b.MergesCount); err != nil {
		return err
	}
	if err := e.writeInt(3, b.TextCharsCount); err != nil {
		return err
	}
	if err := e.writeInt(4, b.TextLinesCount); err != nil {
		return err
	}
	if b.HasTypeFolio {
		if err := e.writeInt(5, b.TypeFolioUseCount); err != nil {
			return err
		}
	}
	return nil
}

func (b *SceneInfoBlock) writeContent(e *encoder) error {
	if err := e.writeLwwID(1, b.CurrentLayer); err != nil {
		return err
	}
	if b.BackgroundVisible != nil {
		if err := e.writeLwwBool(2, *b.BackgroundVisible); err != nil {
			return err
		}
	}
	if b.RootDocumentVisible != nil {
		if err := e.writeLwwBool(3, *b.RootDocumentVisible); err != nil {
			return err
		}
	}
	if b.PaperSize != nil {
		if err := e.writeIntPair(5, *b.PaperSize); err != nil {
			return err
		}
	}
	return nil
}

func (b *SceneTreeBlock) writeContent(e *encoder) error {
	if err := e.writeID(1, b.TreeID); err != nil {
		return err
	}
	if err := e.writeID(2, b.NodeID); err != nil {
		return err
	}
	if err := e.writeBool(3, b.IsUpdate); err != nil {
		return err
	}
	return e.subblock(4, func(c *encoder) error {
		if err := c.writeID(1, b.ParentID); err != nil {
			return err
		}
		if len(b.ParentExtra) > 0 {
			if _, err := c.w.Write(b.ParentExtra); err != nil {
				return err
			}
		}
		return nil
	})
}

func (b *TreeNodeBlock) writeContent(e *encoder) error {
	g := b.Group
	if err := e.writeID(1, g.NodeID); err != nil {
		return err
	}
	if err := e.writeLwwString(2, g.Label); err != nil {
		return err
	}
	if err := e.writeLwwBool(3, g.Visible); err != nil {
		return err
	}
	if g.AnchorID != nil {
		if g.AnchorType == nil || g.AnchorThreshold == nil || g.AnchorOriginX == nil {
			return fmt.Errorf("rm6: incomplete group anchor")
		}
		if err := e.writeLwwID(7, *g.AnchorID); err != nil {
			return err
		}
		if err := e.writeLwwByte(8, *g.AnchorType); err != nil {
			return err
		}
		if err := e.writeLwwFloat(9, *g.AnchorThreshold); err != nil {
			return err
		}
		if err := e.writeLwwFloat(10, *g.AnchorOriginX); err != nil {
			return err
		}
	}
	return nil
}

func writeSceneItemBase(e *encoder, item SceneItemBase) error {
	if err := e.writeID(1, item.ParentID); err != nil {
		return err
	}
	if err := e.writeID(2, item.ItemID); err != nil {
		return err
	}
	if err := e.writeID(3, item.LeftID); err != nil {
		return err
	}
	if err := e.writeID(4, item.RightID); err != nil {
		return err
	}
	return e.writeInt(5, item.DeletedLength)
}

func (b *LineItemBlock) writeContent(e *encoder) error {
	if err := writeSceneItemBase(e, b.Item); err != nil {
		return err
	}
	if !b.Item.HasValue {
		return nil
	}
	itemType := b.Item.ItemType
	if itemType == 0 {
		itemType = 3
	}
	return e.subblock(6, func(c *encoder) error {
		if err := c.u8(itemType); err != nil {
			return err
		}
		if b.Line == nil {
			return nil
		}
		if err := writeLine(c, b.Line, int(b.Header.CurrentVersion)); err != nil {
			return err
		}
		if len(b.Item.ExtraValue) > 0 {
			if _, err := c.w.Write(b.Item.ExtraValue); err != nil {
				return err
			}
		}
		return nil
	})
}

func writeLine(e *encoder, l *Line, version int) error {
	if err := e.writeInt(1, uint32(l.Tool)); err != nil {
		return err
	}
	if err := e.writeInt(2, uint32(l.Color)); err != nil {
		return err
	}
	if err := e.writeDouble(3, l.ThicknessScale); err != nil {
		return err
	}
	if err := e.writeFloat(4, l.StartingLength); err != nil {
		return err
	}
	if version == 0 {
		version = 2
	}
	if err := e.subblock(5, func(c *encoder) error {
		for i := range l.Points {
			p := &l.Points[i]
			if err := c.f32(p.X); err != nil {
				return err
			}
			if err := c.f32(p.Y); err != nil {
				return err
			}
			if version == 1 {
				var v1 PointV1
				if p.v1 != nil {
					v1 = *p.v1
				} else {
					v1.SpeedRaw = float32(p.Speed) / 4
					v1.DirectionRaw = float32(float64(p.Direction) * (2 * 3.141592653589793) / 255)
					v1.WidthRaw = float32(p.Width) / 4
					v1.PressureRaw = float32(p.Pressure) / 255
				}
				if err := c.f32(v1.SpeedRaw); err != nil {
					return err
				}
				if err := c.f32(v1.DirectionRaw); err != nil {
					return err
				}
				if err := c.f32(v1.WidthRaw); err != nil {
					return err
				}
				if err := c.f32(v1.PressureRaw); err != nil {
					return err
				}
			} else {
				if err := c.u16(uint16(p.Speed)); err != nil {
					return err
				}
				if err := c.u16(uint16(p.Width)); err != nil {
					return err
				}
				if err := c.u8(byte(p.Direction)); err != nil {
					return err
				}
				if err := c.u8(byte(p.Pressure)); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if err := e.writeID(6, l.Timestamp); err != nil {
		return err
	}
	if l.MoveID != nil {
		if err := e.writeID(7, *l.MoveID); err != nil {
			return err
		}
	}
	if l.ColorRGBA != nil {
		if err := e.writeColor(8, *l.ColorRGBA); err != nil {
			return err
		}
	}
	return nil
}

func (b *GlyphItemBlock) writeContent(e *encoder) error {
	if err := writeSceneItemBase(e, b.Item); err != nil {
		return err
	}
	if !b.Item.HasValue {
		return nil
	}
	itemType := b.Item.ItemType
	if itemType == 0 {
		itemType = 1
	}
	return e.subblock(6, func(c *encoder) error {
		if err := c.u8(itemType); err != nil {
			return err
		}
		if b.Glyph != nil {
			if err := writeGlyphRange(c, b.Glyph); err != nil {
				return err
			}
		}
		if len(b.Item.ExtraValue) > 0 {
			if _, err := c.w.Write(b.Item.ExtraValue); err != nil {
				return err
			}
		}
		return nil
	})
}

func writeGlyphRange(e *encoder, g *GlyphRange) error {
	if g.Start != nil {
		if err := e.writeInt(2, *g.Start); err != nil {
			return err
		}
		if err := e.writeInt(3, g.Length); err != nil {
			return err
		}
	} else if g.HasLength {
		if err := e.writeInt(3, g.Length); err != nil {
			return err
		}
	}
	if err := e.writeInt(4, uint32(g.Color)); err != nil {
		return err
	}
	if err := e.writeString(5, g.Text); err != nil {
		return err
	}
	if err := e.subblock(6, func(c *encoder) error {
		if err := c.varuint(uint64(len(g.Rectangles))); err != nil {
			return err
		}
		for _, r := range g.Rectangles {
			if err := c.f64(r.X); err != nil {
				return err
			}
			if err := c.f64(r.Y); err != nil {
				return err
			}
			if err := c.f64(r.W); err != nil {
				return err
			}
			if err := c.f64(r.H); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if g.ColorRGBA != nil {
		if err := e.writeColor(10, *g.ColorRGBA); err != nil {
			return err
		}
	}
	return nil
}

func (b *GroupItemBlock) writeContent(e *encoder) error {
	if err := writeSceneItemBase(e, b.Item); err != nil {
		return err
	}
	if !b.Item.HasValue {
		return nil
	}
	itemType := b.Item.ItemType
	if itemType == 0 {
		itemType = 2
	}
	return e.subblock(6, func(c *encoder) error {
		if err := c.u8(itemType); err != nil {
			return err
		}
		if err := c.writeID(2, b.NodeID); err != nil {
			return err
		}
		if len(b.Item.ExtraValue) > 0 {
			if _, err := c.w.Write(b.Item.ExtraValue); err != nil {
				return err
			}
		}
		return nil
	})
}

func (b *SceneTextItemBlock) writeContent(e *encoder) error {
	if err := writeSceneItemBase(e, b.Item); err != nil {
		return err
	}
	if !b.Item.HasValue {
		return nil
	}
	itemType := b.Item.ItemType
	if itemType == 0 {
		itemType = 5
	}
	return e.subblock(6, func(c *encoder) error {
		if err := c.u8(itemType); err != nil {
			return err
		}
		if len(b.Item.ExtraValue) > 0 {
			if _, err := c.w.Write(b.Item.ExtraValue); err != nil {
				return err
			}
		}
		return nil
	})
}

func (b *TombstoneItemBlock) writeContent(e *encoder) error {
	if err := writeSceneItemBase(e, b.Item); err != nil {
		return err
	}
	if !b.Item.HasValue {
		return nil
	}
	return e.subblock(6, func(c *encoder) error {
		if err := c.u8(b.Item.ItemType); err != nil {
			return err
		}
		if len(b.Item.ExtraValue) > 0 {
			if _, err := c.w.Write(b.Item.ExtraValue); err != nil {
				return err
			}
		}
		return nil
	})
}

func writeTextItem(e *encoder, it TextItem) error {
	return e.subblock(0, func(c *encoder) error {
		if err := c.writeID(2, it.ItemID); err != nil {
			return err
		}
		if err := c.writeID(3, it.LeftID); err != nil {
			return err
		}
		if err := c.writeID(4, it.RightID); err != nil {
			return err
		}
		if err := c.writeInt(5, it.DeletedLength); err != nil {
			return err
		}
		if it.Format != nil {
			return c.writeStringWithFormat(6, it.rawText, *it.Format)
		}
		if it.hasValueBlock || it.Value != "" {
			return c.writeString(6, it.Value)
		}
		return nil
	})
}

func (b *RootTextBlock) writeContent(e *encoder) error {
	if err := e.writeID(1, b.BlockID); err != nil {
		return err
	}
	if err := e.subblock(2, func(body *encoder) error {
		if err := body.subblock(1, func(itemsWrap *encoder) error {
			return itemsWrap.subblock(1, func(items *encoder) error {
				if err := items.varuint(uint64(len(b.Value.Items))); err != nil {
					return err
				}
				for _, it := range b.Value.Items {
					if err := writeTextItem(items, it); err != nil {
						return err
					}
				}
				return nil
			})
		}); err != nil {
			return err
		}
		if err := body.subblock(2, func(stylesWrap *encoder) error {
			return stylesWrap.subblock(1, func(styles *encoder) error {
				if err := styles.varuint(uint64(len(b.Value.Styles))); err != nil {
					return err
				}
				for _, s := range b.Value.Styles {
					if err := styles.crdtID(s.CharID); err != nil {
						return err
					}
					if err := styles.writeID(1, s.Timestamp); err != nil {
						return err
					}
					if err := styles.subblock(2, func(f *encoder) error {
						marker := s.Marker
						if marker == 0 {
							marker = 17
						}
						if err := f.u8(marker); err != nil {
							return err
						}
						return f.u8(byte(s.Style))
					}); err != nil {
						return err
					}
				}
				return nil
			})
		}); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	if err := e.subblock(3, func(pos *encoder) error {
		if err := pos.f64(b.Value.PosX); err != nil {
			return err
		}
		return pos.f64(b.Value.PosY)
	}); err != nil {
		return err
	}
	return e.writeFloat(4, b.Value.Width)
}
