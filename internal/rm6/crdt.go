package rm6

import (
	"container/heap"
	"fmt"
)

// CRDTEntry describes one item in a CRDT sequence for ordering.
type CRDTEntry struct {
	ID      CrdtId
	LeftID  CrdtId
	RightID CrdtId
}

type crdtNode struct {
	kind int // 0 start, 1 item, 2 end
	id   CrdtId
	idx  int
}

func crdtNodeLess(a, b crdtNode) bool {
	if a.kind != b.kind {
		return a.kind < b.kind
	}
	if a.kind == 1 {
		if a.id.Part1 != b.id.Part1 {
			return a.id.Part1 > b.id.Part1
		}
		return a.id.Part2 < b.id.Part2
	}
	return false
}

type indexedNode struct {
	node  crdtNode
	index int
}

type indexedHeap []indexedNode

func (h indexedHeap) Len() int           { return len(h) }
func (h indexedHeap) Less(i, j int) bool { return crdtNodeLess(h[i].node, h[j].node) }
func (h indexedHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *indexedHeap) Push(x any)        { *h = append(*h, x.(indexedNode)) }
func (h *indexedHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// TopoSort orders CRDT entries following left/right links. The returned slice
// contains indices into entries. Ties are broken like rmscene: higher author
// (Part1) first, then lower sequence number.
func TopoSort(entries []CRDTEntry) ([]int, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	byID := make(map[CrdtId]int, len(entries))
	order := make([]CrdtId, 0, len(entries))
	for i, e := range entries {
		if _, ok := byID[e.ID]; !ok {
			order = append(order, e.ID)
		}
		byID[e.ID] = i
	}
	nodes := make([]crdtNode, 0, len(byID)+2)
	nodes = append(nodes, crdtNode{kind: 0, idx: -1})
	nodeIndex := make(map[CrdtId]int, len(byID))
	for _, id := range order {
		idx := byID[id]
		nodeIndex[id] = len(nodes)
		nodes = append(nodes, crdtNode{kind: 1, id: id, idx: idx})
	}
	endNode := len(nodes)
	nodes = append(nodes, crdtNode{kind: 2, idx: -2})

	sideNode := func(id CrdtId, left bool) int {
		if id == (CrdtId{}) {
			if left {
				return 0
			}
			return endNode
		}
		if idx, ok := nodeIndex[id]; ok {
			return idx
		}
		if left {
			return 0
		}
		return endNode
	}

	inDegree := make([]int, len(nodes))
	dependents := make([][]int, len(nodes))
	for _, id := range order {
		idx := byID[id]
		ni := nodeIndex[id]
		e := entries[idx]
		ln := sideNode(e.LeftID, true)
		rn := sideNode(e.RightID, false)
		inDegree[ni]++
		dependents[ln] = append(dependents[ln], ni)
		inDegree[rn]++
		dependents[ni] = append(dependents[ni], rn)
	}

	ready := &indexedHeap{}
	heap.Init(ready)
	for i := range nodes {
		if inDegree[i] == 0 {
			heap.Push(ready, indexedNode{nodes[i], i})
		}
	}
	result := make([]int, 0, len(order))
	for ready.Len() > 0 {
		cur := heap.Pop(ready).(indexedNode)
		n := cur.node
		if n.kind == 1 {
			result = append(result, n.idx)
		}
		if n.kind == 2 {
			break
		}
		for _, dep := range dependents[cur.index] {
			inDegree[dep]--
			if inDegree[dep] == 0 {
				heap.Push(ready, indexedNode{nodes[dep], dep})
			}
		}
	}
	if len(result) != len(order) {
		return nil, fmt.Errorf("rm6: cyclic CRDT sequence")
	}
	return result, nil
}
