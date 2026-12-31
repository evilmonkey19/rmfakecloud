package rm6

// SceneChild is one item in a group's CRDT sequence.
type SceneChild struct {
	ID            CrdtId
	LeftID        CrdtId
	RightID       CrdtId
	DeletedLength uint32
	Group         *SceneGroup
	Line          *LineItemBlock
	Glyph         *GlyphItemBlock
}

// SceneGroup is a layer or a nested group. Items are in CRDT order.
type SceneGroup struct {
	NodeID  CrdtId
	Label   Lww[string]
	Visible Lww[bool]
	Items   []SceneChild
}

// Scene is the higher level view of a parsed .rm v6 page.
type Scene struct {
	Info     *SceneInfoBlock
	RootText *RootTextBlock
	Root     *SceneGroup
	Groups   map[CrdtId]*SceneGroup
	Blocks   []Block
}

// Scene builds the layer/group tree from the document blocks.
func (doc *Document) Scene() *Scene {
	s := &Scene{Groups: make(map[CrdtId]*SceneGroup), Blocks: doc.Blocks}
	rootID := CrdtId{Part1: 0, Part2: 1}
	getGroup := func(id CrdtId) *SceneGroup {
		if g, ok := s.Groups[id]; ok {
			return g
		}
		g := &SceneGroup{
			NodeID:  id,
			Label:   Lww[string]{},
			Visible: Lww[bool]{Value: true},
		}
		s.Groups[id] = g
		return g
	}
	s.Root = getGroup(rootID)
	type pending struct {
		parent CrdtId
		child  SceneChild
	}
	var pendingChildren []pending
	for _, b := range doc.Blocks {
		switch x := b.(type) {
		case *SceneInfoBlock:
			s.Info = x
		case *RootTextBlock:
			if s.RootText == nil {
				s.RootText = x
			}
		case *SceneTreeBlock:
			g := getGroup(x.TreeID)
			_ = g
		case *TreeNodeBlock:
			g := getGroup(x.Group.NodeID)
			g.Label = x.Group.Label
			g.Visible = x.Group.Visible
		case *GroupItemBlock:
			if !x.Item.HasValue || x.Item.DeletedLength > 0 {
				continue
			}
			pendingChildren = append(pendingChildren, pending{
				parent: x.Item.ParentID,
				child: SceneChild{
					ID: x.Item.ItemID, LeftID: x.Item.LeftID, RightID: x.Item.RightID,
					DeletedLength: x.Item.DeletedLength,
					Group:         getGroup(x.NodeID),
				},
			})
		case *LineItemBlock:
			if !x.Item.HasValue || x.Item.DeletedLength > 0 || x.Line == nil {
				continue
			}
			pendingChildren = append(pendingChildren, pending{
				parent: x.Item.ParentID,
				child: SceneChild{
					ID: x.Item.ItemID, LeftID: x.Item.LeftID, RightID: x.Item.RightID,
					DeletedLength: x.Item.DeletedLength, Line: x,
				},
			})
		case *GlyphItemBlock:
			if !x.Item.HasValue || x.Item.DeletedLength > 0 || x.Glyph == nil {
				continue
			}
			pendingChildren = append(pendingChildren, pending{
				parent: x.Item.ParentID,
				child: SceneChild{
					ID: x.Item.ItemID, LeftID: x.Item.LeftID, RightID: x.Item.RightID,
					DeletedLength: x.Item.DeletedLength, Glyph: x,
				},
			})
		}
	}
	byParent := make(map[CrdtId][]SceneChild)
	for _, p := range pendingChildren {
		byParent[p.parent] = append(byParent[p.parent], p.child)
	}
	for parentID, children := range byParent {
		g := getGroup(parentID)
		entries := make([]CRDTEntry, len(children))
		for i, c := range children {
			entries[i] = CRDTEntry{ID: c.ID, LeftID: c.LeftID, RightID: c.RightID}
		}
		order, err := TopoSort(entries)
		if err != nil {
			order = make([]int, len(children))
			for i := range order {
				order[i] = i
			}
		}
		for _, idx := range order {
			g.Items = append(g.Items, children[idx])
		}
	}
	return s
}

// Visible reports whether a group and all its ancestors are visible.
func (s *Scene) rootVisible() bool {
	if s.Info != nil && s.Info.RootDocumentVisible != nil && !s.Info.RootDocumentVisible.Value {
		return false
	}
	return true
}

// WalkVisible visits visible scene items in layer/CRDT order.
func (s *Scene) WalkVisible(fn func(child *SceneChild) bool) {
	if s == nil || s.Root == nil || !s.rootVisible() {
		return
	}
	var walk func(g *SceneGroup)
	walk = func(g *SceneGroup) {
		if g == nil {
			return
		}
		for i := range g.Items {
			child := &g.Items[i]
			if child.DeletedLength > 0 {
				continue
			}
			if child.Group != nil {
				if child.Group.Visible.Value {
					walk(child.Group)
				}
				continue
			}
			if !fn(child) {
				return
			}
		}
	}
	walk(s.Root)
}
